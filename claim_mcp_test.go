package fmind_test

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/fmind/go-claims"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var modMCP = claims.Module{
	Slug:        "mcp",
	Title:       "MCP Bridge",
	Description: "Stateless stdio forwarding to Streamable HTTP MCP upstreams and strict CLI boundaries.",
}

func startMCPClient(c *claims.C, profileURL string) (*mcp.ClientSession, *bytes.Buffer) {
	c.Helper()
	bin := fmindBinary(c)
	cmd := exec.CommandContext(c.Context(), bin, "mcp")
	cmd.Env = baseCLIEnv(c, profileURL, nil)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "claims-host", Version: "1.0.0"}, nil)
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		c.Fatalf("connect fmind mcp: %v (stderr=%q)", err, stderr.String())
	}
	c.Cleanup(func() { _ = session.Close() })
	return session, &stderr
}

func TestClaimMCPBridge(t *testing.T) {
	t.Parallel()
	modMCP.Test(t, claims.Spec{
		ID:          "MCP-BRIDGE",
		Title:       "MCP stdio bridge forwards remote tools, resources, and prompts",
		Description: "Spawning fmind mcp forwards the upstream surface over protocol-only stdio with zero stderr output across auto and legacy MCP protocol modes.",
		Requires:    []string{"SAFE-REDIRECT"},
		Tags:        []string{"mcp"},
	}, func(c *claims.C) {
		for _, mode := range []string{"auto", "legacy"} {
			var versions []string
			if mode == "legacy" {
				versions = []string{"2025-11-25"}
			}
			c.Case(claims.Case{Name: mode, Params: claims.Params{"mode": mode}}, func(sub *claims.C) {
				var seq *claims.Sequence
				if mode == "auto" {
					seq = sub.Sequence(claims.SequenceSpec{Group: "mcp", Title: "MCP stdio bridge call"})
				}
				profileURL := newMCPUpstreamServerWithSequence(sub, versions, seq)
				var session *mcp.ClientSession
				var stderr *bytes.Buffer
				if seq != nil {
					done := seq.Call("Agent", "fmind", "spawn fmind mcp (stdio initialize)")
					session, stderr = startMCPClient(sub, profileURL)
					done("MCP session ready", nil)
				} else {
					session, stderr = startMCPClient(sub, profileURL)
				}
				ctx, cancel := context.WithTimeout(sub.Context(), 15*time.Second)
				defer cancel()

				var toolCount, resCount, tmplCount, promptCount int
				verifyBridge := func() {
					sub.Step("Verify forwarded instructions plus list and call remote tools", func() {
						if got := session.InitializeResult().Instructions; got != "Use the published example data." {
							sub.Fatalf("instructions = %q", got)
						}
						var tools *mcp.ListToolsResult
						var err error
						if seq != nil {
							done := seq.Call("Agent", "fmind", "tools/list")
							tools, err = session.ListTools(ctx, nil)
							done("1 tool (echo)", err)
						} else {
							tools, err = session.ListTools(ctx, nil)
						}
						if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != "echo" {
							sub.Fatalf("ListTools got (%+v, %v)", tools, err)
						}
						toolCount = len(tools.Tools)
						var call *mcp.CallToolResult
						if seq != nil {
							done := seq.Call("Agent", "fmind", "tools/call echo")
							call, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"value": "acceptance"}})
							done("JSON-RPC result (0 stderr)", err)
							seq.Stop()
						} else {
							call, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"value": "acceptance"}})
						}
						if err != nil || call.IsError {
							sub.Fatalf("CallTool got (%+v, %v)", call, err)
						}
						txt, ok := call.Content[0].(*mcp.TextContent)
						if !ok || txt.Text != "acceptance" {
							sub.Fatalf("unexpected tool content: %#v", call.Content[0])
						}
					})

					sub.Step("List and read remote resources and templates", func() {
						res, err := session.ListResources(ctx, nil)
						if err != nil || len(res.Resources) != 1 || res.Resources[0].URI != "example://profile" {
							sub.Fatalf("ListResources got (%+v, %v)", res, err)
						}
						resCount = len(res.Resources)
						tmpls, err := session.ListResourceTemplates(ctx, nil)
						if err != nil || len(tmpls.ResourceTemplates) != 1 || tmpls.ResourceTemplates[0].URITemplate != "example://articles/{slug}" {
							sub.Fatalf("ListResourceTemplates got (%+v, %v)", tmpls, err)
						}
						tmplCount = len(tmpls.ResourceTemplates)
						prof, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "example://profile"})
						if err != nil || prof.Contents[0].Text != "Synthetic profile" {
							sub.Fatalf("ReadResource profile got (%+v, %v)", prof, err)
						}
						art, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "example://articles/hello"})
						if err != nil || art.Contents[0].Text != "Article hello" {
							sub.Fatalf("ReadResource article got (%+v, %v)", art, err)
						}
					})

					sub.Step("List and render remote prompts", func() {
						prompts, err := session.ListPrompts(ctx, nil)
						if err != nil || len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != "brief" {
							sub.Fatalf("ListPrompts got (%+v, %v)", prompts, err)
						}
						promptCount = len(prompts.Prompts)
						got, err := session.GetPrompt(ctx, &mcp.GetPromptParams{Name: "brief", Arguments: map[string]string{"audience": "engineers"}})
						if err != nil {
							sub.Fatalf("GetPrompt error: %v", err)
						}
						ptxt, ok := got.Messages[0].Content.(*mcp.TextContent)
						if !ok || ptxt.Text != "Brief for engineers" {
							sub.Fatalf("unexpected prompt content: %#v", got.Messages[0].Content)
						}
					})

					sub.Step("Verify zero stderr output after bridge shutdown", func() {
						_ = session.Close()
						if stderr.Len() != 0 {
							sub.Fatalf("expected empty stderr, got %q", stderr.String())
						}
					})
				}

				if mode == "auto" {
					bndMCPStdio.Verify(sub,
						claims.Accept("forwards tools, resources, templates, and prompts over stdio", verifyBridge),
					)
				} else {
					verifyBridge()
				}

				sub.Record("forwarded_tools_count", toolCount)
				sub.Record("forwarded_resources_count", resCount)
				sub.Record("forwarded_templates_count", tmplCount)
				sub.Record("forwarded_prompts_count", promptCount)
				sub.Record("stderr_bytes", stderr.Len())
			})
		}
	})
}

func TestClaimMCPIsolation(t *testing.T) {
	t.Parallel()
	modMCP.Test(t, claims.Spec{
		ID:          "MCP-ISOLATION",
		Title:       "Upstream MCP errors stay isolated without closing the bridge",
		Description: "Failing tool or resource calls return protocol errors to the client without crashing the stdio session or polluting stderr.",
		Requires:    []string{"MCP-BRIDGE"},
		Tags:        []string{"mcp", "security"},
	}, func(c *claims.C) {
		profileURL := newMCPUpstreamServer(c, nil)
		session, stderr := startMCPClient(c, profileURL)
		ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
		defer cancel()

		c.Step("Trigger failing tool and resource requests against the upstream", func() {
			missingTool, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "missing", Arguments: map[string]any{}})
			if err == nil && (missingTool == nil || !missingTool.IsError) {
				c.Fatalf("expected error for missing tool, got %+v", missingTool)
			}
			if _, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "example://missing"}); err == nil {
				c.Fatal("expected error for missing resource")
			}
		})

		c.Step("Confirm subsequent calls still succeed on the same bridge session", func() {
			okRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"value": "still-alive"}})
			if err != nil || okRes.IsError {
				c.Fatalf("subsequent CallTool failed: (%+v, %v)", okRes, err)
			}
			txt, ok := okRes.Content[0].(*mcp.TextContent)
			if !ok || txt.Text != "still-alive" {
				c.Fatalf("unexpected tool content: %#v", okRes.Content[0])
			}
		})

		_ = session.Close()
		if stderr.Len() != 0 {
			c.Fatalf("expected empty stderr, got %q", stderr.String())
		}
		c.Record("stderr_bytes", stderr.Len())
	})
}

func TestClaimMCPNoJSON(t *testing.T) {
	t.Parallel()
	modMCP.Test(t, claims.Spec{
		ID:          "MCP-NO-JSON",
		Title:       "MCP command rejects JSON mode offline",
		Description: "Because fmind mcp owns stdout for JSON-RPC, passing --json before or after mcp exits with code 2, empty stdout, and zero tracebacks without touching the origin.",
		Requires:    []string{"CLI-JSON"},
		Tags:        []string{"cli", "mcp"},
	}, func(c *claims.C) {
		for _, inv := range []string{"--json mcp", "mcp --json"} {
			c.Case(claims.Case{Name: inv, Params: claims.Params{"invocation": inv}}, func(sub *claims.C) {
				bndMCPStdio.Verify(sub,
					claims.Reject("rejects --json on protocol-only stdio bridge", func() {
						res := runCLI(sub, closedProfileURL(sub), nil, strings.Fields(inv)...)
						if res.code != 2 || res.stdout != "" || !strings.Contains(res.stderr, "json") {
							sub.Fatalf("%s got %+v", inv, res)
						}
					}),
				)
			})
		}
	})
}

func TestClaimMCPError(t *testing.T) {
	t.Parallel()
	modMCP.Test(t, claims.Spec{
		ID:          "MCP-ERROR",
		Title:       "MCP startup failures report clean errors without leaking credentials",
		Description: "Invalid and credentialed origin URLs fail offline with exit code 2, and unreachable MCP servers exit with code 1, always emitting empty stdout and one fmind: stderr line without tracebacks or userinfo.",
		Requires:    []string{"SAFE-PROFILE-URL"},
		Tags:        []string{"mcp", "security"},
	}, func(c *claims.C) {
		cases := []struct {
			name     string
			url      string
			wantCode int
			expect   string
		}{
			{"invalid-url", "invalid", 2, "valid http(s) URL"},
			{"credentialed-url", "http://user:synth-pass@127.0.0.1/api/profile", 2, "valid http(s) URL"}, // betterleaks:allow (synthetic credential)
			{"unreachable", closedProfileURL(c), 1, "could not connect"},
		}
		for _, tc := range cases {
			c.Case(claims.Case{Name: tc.name, Params: claims.Params{"case": tc.name}}, func(sub *claims.C) {
				res := runCLI(sub, tc.url, nil, "mcp")
				if res.code != tc.wantCode || res.stdout != "" || !strings.HasPrefix(res.stderr, "fmind: ") || !strings.Contains(res.stderr, tc.expect) || strings.Contains(res.stderr, "synth-pass") || len(strings.Split(strings.TrimSuffix(res.stderr, "\n"), "\n")) != 1 {
					sub.Fatalf("%s got %+v (want code %d)", tc.name, res, tc.wantCode)
				}
			})
		}
	})
}
