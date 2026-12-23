package mcpbridge_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fmind/cli/v5/internal/mcpbridge"
)

type echoArgs struct {
	Value string `json:"value" jsonschema:"Value to echo"`
}

type bigIntArgs struct {
	ID int64 `json:"id" jsonschema:"64-bit integer ID"`
}

func newSyntheticUpstream(listCount *atomic.Int32) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "Example", Version: "1.0.0"}, &mcp.ServerOptions{
		Instructions: "Use the published example data.",
		SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
			c.TTLMs = 60000
			c.CacheScope = "public"
		},
	})
	if listCount != nil {
		srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				if method == "tools/list" {
					listCount.Add(1)
				}
				return next(ctx, method, req)
			}
		})
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "echo",
		Description: "Return the supplied example text.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, args echoArgs) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: args.Value}},
		}, nil, nil
	})
	srv.AddResource(&mcp.Resource{
		URI:      "example://profile",
		Name:     "profile",
		MIMEType: "text/plain",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: req.Params.URI, Text: "Synthetic profile"}},
		}, nil
	})
	srv.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "example://articles/{slug}",
		Name:        "article",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: req.Params.URI, Text: "Article hello"}},
		}, nil
	})
	srv.AddPrompt(&mcp.Prompt{
		Name:        "brief",
		Description: "Briefing prompt",
		Arguments:   []*mcp.PromptArgument{{Name: "audience", Required: true}},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: "Brief for " + req.Params.Arguments["audience"]},
			}},
		}, nil
	})
	return srv
}

func TestInMemoryForwardingAndNoCaching(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	var listCount atomic.Int32
	upstream := newSyntheticUpstream(&listCount)

	uCT, uST := mcp.NewInMemoryTransports()
	uSS, err := upstream.Connect(ctx, uST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = uSS.Close() })

	bridgeClient := mcpbridge.NewClient("5.0.0")
	remote, err := bridgeClient.Connect(ctx, uCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = remote.Close() })

	bCT, bST := mcp.NewInMemoryTransports()
	bridge := mcpbridge.NewBridgeServer(remote, "5.0.0")
	bSS, err := bridge.Connect(ctx, bST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bSS.Close() })

	host := mcp.NewClient(&mcp.Implementation{Name: "host", Version: "1.0.0"}, nil)
	hs, err := host.Connect(ctx, bCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hs.Close() })

	if got := hs.InitializeResult().Instructions; got != "Use the published example data." {
		t.Fatalf("instructions = %q", got)
	}
	tools1, err := hs.ListTools(ctx, nil)
	if err != nil || len(tools1.Tools) != 1 || tools1.Tools[0].Name != "echo" {
		t.Fatalf("ListTools 1 = (%+v, %v)", tools1, err)
	}
	if tools1.TTLMs != 0 || tools1.CacheScope != "private" {
		t.Fatalf("cache hints leaked: ttl=%d scope=%q", tools1.TTLMs, tools1.CacheScope)
	}
	if _, err := hs.ListTools(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if listCount.Load() != 2 {
		t.Fatalf("expected 2 uncached upstream tools/list calls, got %d", listCount.Load())
	}

	callRes, err := hs.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"value": "ok"}})
	if err != nil || callRes.IsError {
		t.Fatalf("CallTool failed: (%+v, %v)", callRes, err)
	}
	txt, ok := callRes.Content[0].(*mcp.TextContent)
	if !ok || txt.Text != "ok" {
		t.Fatalf("unexpected tool content: %#v", callRes.Content[0])
	}
	resList, err := hs.ListResources(ctx, nil)
	if err != nil || len(resList.Resources) != 1 {
		t.Fatalf("ListResources = (%+v, %v)", resList, err)
	}
	resRead, err := hs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "example://profile"})
	if err != nil || resRead.Contents[0].Text != "Synthetic profile" {
		t.Fatalf("ReadResource = (%+v, %v)", resRead, err)
	}
	promptRes, err := hs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "brief", Arguments: map[string]string{"audience": "engineers"}})
	if err != nil {
		t.Fatal(err)
	}
	ptxt, ok := promptRes.Messages[0].Content.(*mcp.TextContent)
	if !ok || ptxt.Text != "Brief for engineers" {
		t.Fatalf("unexpected prompt text: %#v", promptRes.Messages[0].Content)
	}
}

func TestHTTPClientHardening(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gzip":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write([]byte("compressed"))
		case "/sse":
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			_, _ = w.Write([]byte("data: hi\n\n"))
		case "/session":
			w.Header().Set("Mcp-Session-Id", "rogue-session")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(srv.Close)

	client := mcpbridge.NewHTTPClient("5.0.0")

	getReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/session", nil)
	if err != nil {
		t.Fatal(err)
	}
	getResp, err := client.Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", getResp.StatusCode)
	}

	for _, path := range []string{"/gzip", "/sse"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("%s status = %d, want 502", path, resp.StatusCode)
		}
	}

	sessReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/session", nil)
	if err != nil {
		t.Fatal(err)
	}
	sessResp, err := client.Do(sessReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = sessResp.Body.Close()
	if got := sessResp.Header.Get("Mcp-Session-Id"); got != "" {
		t.Fatalf("Mcp-Session-Id leaked: %q", got)
	}
}

func TestHTTPClientPreservesCallerCancellation(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := mcpbridge.NewHTTPClient("5.0.0").Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("canceled request got (status=%d, err=%v), want context.Canceled", status, err)
	}
}

func TestCallToolPreservesInt64Precision(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	upstream := mcp.NewServer(&mcp.Implementation{Name: "Example", Version: "1.0.0"}, nil)
	mcp.AddTool(upstream, &mcp.Tool{
		Name:        "big_int",
		Description: "Echo a 64-bit integer ID verbatim.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, args bigIntArgs) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: strconv.FormatInt(args.ID, 10)}},
		}, nil, nil
	})

	uCT, uST := mcp.NewInMemoryTransports()
	uSS, err := upstream.Connect(ctx, uST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = uSS.Close() })

	remote, err := mcpbridge.NewClient("5.0.0").Connect(ctx, uCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = remote.Close() })

	bCT, bST := mcp.NewInMemoryTransports()
	bSS, err := mcpbridge.NewBridgeServer(remote, "5.0.0").Connect(ctx, bST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bSS.Close() })

	hs, err := mcp.NewClient(&mcp.Implementation{Name: "host", Version: "1.0.0"}, nil).Connect(ctx, bCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hs.Close() })

	const wantID int64 = 9007199254740993 // 2^53 + 1; loses precision if coerced through float64
	res, err := hs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "big_int",
		Arguments: map[string]any{"id": wantID},
	})
	if err != nil || res.IsError {
		t.Fatalf("CallTool failed: (%+v, %v)", res, err)
	}
	txt, ok := res.Content[0].(*mcp.TextContent)
	if !ok || txt.Text != strconv.FormatInt(wantID, 10) {
		t.Fatalf("forwarded int64 = %#v, want %d", res.Content[0], wantID)
	}
}
