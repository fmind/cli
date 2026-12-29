//go:build smoke

package smoke_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fmind/cli/v9/internal/api"
)

func buildSmokeBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fmind")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../../cmd/fmind")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fmind: %v\n%s", err, out)
	}
	return bin
}

func TestLiveSmoke(t *testing.T) {
	t.Parallel()
	bin := buildSmokeBinary(t)

	run := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		var out, errBuf bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("fmind %v failed: %v\nstderr: %s", args, err, errBuf.String())
		}
		if errBuf.Len() != 0 {
			t.Fatalf("fmind %v wrote stderr: %s", args, errBuf.String())
		}
		if strings.TrimSpace(out.String()) == "" {
			t.Fatalf("fmind %v produced empty stdout", args)
		}
		return out.String()
	}

	latestRaw := run("articles", "--limit", "1", "--json")
	var latest struct {
		Articles []struct {
			Slug string `json:"slug"`
		} `json:"articles"`
	}
	if err := json.Unmarshal([]byte(latestRaw), &latest); err != nil || len(latest.Articles) == 0 {
		t.Fatalf("decode latest article: %v (%s)", err, latestRaw)
	}
	slug := latest.Articles[0].Slug

	latestNewsRaw := run("news", "--limit", "1", "--json")
	var latestNews struct {
		Editions []struct {
			Slug string `json:"slug"`
		} `json:"editions"`
	}
	if err := json.Unmarshal([]byte(latestNewsRaw), &latestNews); err != nil || len(latestNews.Editions) == 0 {
		t.Fatalf("decode latest news edition: %v (%s)", err, latestNewsRaw)
	}
	newsSlug := latestNews.Editions[0].Slug

	sections := [][]string{
		{"whoami"},
		{"profile"},
		{"about"},
		{"skills"},
		{"experiences"},
		{"certifications"},
		{"community"},
		{"papers"},
		{"projects"},
		{"sites"},
		{"articles"},
		{"articles", "list"},
		{"articles", "tags"},
		{"news"},
		{"news", "list"},
		{"news", "categories"},
		{"news", "mediums"},
		{"hire"},
	}
	variants := make([][]string, 0, 2+2*len(sections)+12)
	variants = append(variants, []string{}, []string{"--json"})
	for _, s := range sections {
		variants = append(variants, s, append(append([]string{}, s...), "--json"))
	}
	variants = append(variants,
		[]string{"articles", "-q", slug},
		[]string{"articles", "-q", slug, "--json"},
		[]string{"read", slug},
		[]string{"read", slug, "--raw"},
		[]string{"read", slug, "--json"},
		[]string{"articles", "read", slug},
		[]string{"news", "--category", "agents"},
		[]string{"news", "--medium", "article"},
		[]string{"news", "read", newsSlug},
		[]string{"news", "read", newsSlug, "--raw"},
		[]string{"news", "read", newsSlug, "--json"},
	)

	for _, v := range variants {
		args := append([]string{"--no-color"}, v...)
		out := run(args...)
		for _, a := range v {
			if a == "--json" {
				var probe map[string]any
				if err := json.Unmarshal([]byte(out), &probe); err != nil {
					t.Fatalf("fmind %v invalid JSON object: %v", args, err)
				}
			}
		}
		t.Logf("ok    fmind %s", strings.Join(v, " "))
	}

	// Verify live MCP bridge over stdio.
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp")
	cmd.Env = os.Environ()
	var mcpErr bytes.Buffer
	cmd.Stderr = &mcpErr
	client := mcp.NewClient(&mcp.Implementation{Name: "smoke", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect fmind mcp: %v (stderr=%s)", err, mcpErr.String())
	}
	defer func() { _ = session.Close() }()

	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) == 0 {
		t.Fatalf("ListTools: (%+v, %v)", tools, err)
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("MCP tool %s is not advertised as read-only", tool.Name)
		}
	}
	resources, err := session.ListResources(ctx, nil)
	if err != nil || len(resources.Resources) == 0 {
		t.Fatalf("ListResources: (%+v, %v)", resources, err)
	}
	prompts, err := session.ListPrompts(ctx, nil)
	if err != nil || len(prompts.Prompts) == 0 {
		t.Fatalf("ListPrompts: (%+v, %v)", prompts, err)
	}
	checkedProfile := false
	for _, r := range resources.Resources {
		read, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: r.URI})
		if err != nil || len(read.Contents) == 0 {
			t.Fatalf("ReadResource %s: (%+v, %v)", r.Name, read, err)
		}
		if r.Name == "profile" {
			if _, err := api.ParseProfile([]byte(read.Contents[0].Text)); err != nil {
				t.Fatalf("ParseProfile on live MCP profile resource: %v", err)
			}
			checkedProfile = true
		}
	}
	if !checkedProfile {
		t.Fatal("MCP discovery omitted profile resource")
	}
	t.Logf("ok    MCP (%d tools, %d resources, %d prompts)", len(tools.Tools), len(resources.Resources), len(prompts.Prompts))
}
