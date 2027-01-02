package fmind_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fmind/go-claims"
	"github.com/fmind/go-claims/httpseq"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	sysCLI      = claims.System{Group: "system", Name: "fmind"}
	bndCLI      = sysCLI.Inbound("CLI", "User / Shell", "CLI")
	bndMCPStdio = sysCLI.Inbound("MCP Stdio", "Coding Agent", "MCP stdio")
	bndOrigin   = sysCLI.Outbound("Origin API & MCP", "www.fmind.dev", "HTTPS / Streamable HTTP")
)

var (
	builtBinPath string
	errBuildBin  error
	buildBinOnce sync.Once
	buildTmpDir  string
)

func TestMain(m *testing.M) {
	defer func() {
		if buildTmpDir != "" {
			_ = os.RemoveAll(buildTmpDir)
		}
	}()
	m.Run()
}

func fmindBinary(c *claims.C) string {
	c.Helper()
	buildBinOnce.Do(func() {
		dir, err := os.MkdirTemp("", "fmind-claims-bin-*")
		if err != nil {
			errBuildBin = err
			return
		}
		buildTmpDir = dir
		bin := filepath.Join(dir, "fmind")
		if runtime.GOOS == "windows" {
			bin += ".exe"
		}
		cmd := exec.CommandContext(context.Background(), "go", "build", "-o", bin, "./cmd/fmind")
		if out, err := cmd.CombinedOutput(); err != nil {
			errBuildBin = fmt.Errorf("go build ./cmd/fmind: %w\n%s", err, out)
			return
		}
		builtBinPath = bin
	})
	if errBuildBin != nil {
		c.Fatalf("build fmind binary: %v", errBuildBin)
	}
	return builtBinPath
}

type cliResult struct {
	code   int
	stdout string
	stderr string
}

func baseCLIEnv(c *claims.C, profileURL string, envOverrides map[string]string) []string {
	c.Helper()
	env := []string{
		"TZ=UTC",
		"PATH=" + os.Getenv("PATH"),
	}
	if runtime.GOOS == "windows" {
		for _, k := range []string{"SYSTEMROOT", "TEMP", "TMP", "USERPROFILE"} {
			if v := os.Getenv(k); v != "" {
				env = append(env, k+"="+v)
			}
		}
	}
	if profileURL != "" {
		env = append(env, "FMIND_PROFILE_URL="+profileURL)
	}
	for k, v := range envOverrides {
		env = append(env, k+"="+v)
	}
	return env
}

func runCLI(c *claims.C, profileURL string, envOverrides map[string]string, args ...string) cliResult {
	c.Helper()
	bin := fmindBinary(c)
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = baseCLIEnv(c, profileURL, envOverrides)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			code = exitErr.ExitCode()
		} else {
			c.Fatalf("exec fmind %v: %v", args, err)
		}
	}
	return cliResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func closedProfileURL(c *claims.C) string {
	c.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(c.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		c.Fatalf("listen ephemeral port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return "http://" + addr + "/api/profile"
}

type siteFixture struct {
	mu                     sync.Mutex
	server                 *httptest.Server
	baseURL                string
	profile                map[string]any
	news                   map[string]any
	articles               map[string]string
	statusOverrides        map[string]int
	rawOverrides           map[string][]byte
	contentLengthOverrides map[string]int64
	redirects              map[string]string
	newsArticles           map[string]string
}

func (s *siteFixture) profileURL() string {
	return s.baseURL + "/api/profile"
}

func (s *siteFixture) lock() func() {
	s.mu.Lock()
	return s.mu.Unlock
}

func newSiteFixture(c *claims.C) *siteFixture {
	c.Helper()
	return newSiteFixtureWithSequence(c, nil)
}

func newSiteFixtureWithSequence(c *claims.C, seq *claims.Sequence) *siteFixture {
	c.Helper()
	s := &siteFixture{
		profile:                defaultProfile(),
		news:                   defaultNews(),
		articles:               map[string]string{"newer": "# Newer\n\n> A summary.\n\nThe body of the article.\n"},
		newsArticles:           map[string]string{"2024-08-16": "# News: August 16, 2024\n\nDigest body for August 16.\n"},
		statusOverrides:        make(map[string]int),
		rawOverrides:           make(map[string][]byte),
		contentLengthOverrides: make(map[string]int64),
		redirects:              make(map[string]string),
	}
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if loc, ok := s.redirects[r.URL.Path]; ok {
			w.Header().Set("Location", loc)
			w.WriteHeader(http.StatusFound)
			return
		}
		if code, ok := s.statusOverrides[r.URL.Path]; ok {
			w.WriteHeader(code)
			return
		}
		if cl, ok := s.contentLengthOverrides[r.URL.Path]; ok {
			w.Header().Set("Content-Length", strconv.FormatInt(cl, 10))
			w.WriteHeader(http.StatusOK)
			return
		}
		if raw, ok := s.rawOverrides[r.URL.Path]; ok {
			_, _ = w.Write(raw)
			return
		}
		switch {
		case r.URL.Path == "/api/profile":
			b, err := json.Marshal(s.profile)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(b)
		case r.URL.Path == "/api/news":
			b, err := json.Marshal(s.news)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(b)
		case strings.HasPrefix(r.URL.Path, "/articles/") && strings.HasSuffix(r.URL.Path, ".md"):
			slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/articles/"), ".md")
			body, ok := s.articles[slug]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/markdown")
			_, _ = w.Write([]byte(body))
		case strings.HasPrefix(r.URL.Path, "/news/") && strings.HasSuffix(r.URL.Path, ".md"):
			slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/news/"), ".md")
			body, ok := s.newsArticles[slug]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/markdown")
			_, _ = w.Write([]byte(body))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	if seq != nil {
		handler = httpseq.WrapHandler(seq, "fmind", "www.fmind.dev", handler)
	}
	s.server = httptest.NewUnstartedServer(handler)
	s.baseURL = "http://" + s.server.Listener.Addr().String()
	if eds, ok := s.news["editions"].([]any); ok {
		for _, entry := range eds {
			if ed, ok := entry.(map[string]any); ok {
				if slug, ok := ed["slug"].(string); ok {
					ed["markdown_url"] = s.baseURL + "/news/" + slug + ".md"
				}
			}
		}
	}
	s.server.Start()
	c.Cleanup(s.server.Close)
	return s
}

func defaultProfile() map[string]any {
	return map[string]any{
		"metadata": map[string]any{
			"name":               "Alex Example",
			"alternate_name":     "Example",
			"job_title":          "Software Architect",
			"headline_primary":   "Example expertise",
			"headline_secondary": "Example credentials",
			"work_location":      "Example City",
			"email":              "alex@example.test",
			"site_url":           "https://example.test",
			"socials":            []any{map[string]any{"name": "Code Host", "url": "https://code.example.test/alex", "icon": "code"}},
		},
		"biography": []any{"First paragraph.", "Second paragraph."},
		"leadership": []any{
			map[string]any{"role": "Ambassador", "organization": "Example Foundation", "description": "d", "url": "u"},
		},
		"expertise": []any{
			map[string]any{"title": "Automation", "emoji": "🤖", "description": "agents"},
			map[string]any{"title": "Unlisted Skill", "emoji": "🔧", "description": "other"},
		},
		"experience": []any{
			map[string]any{"company": "Current Company", "title": "Architect", "description": "current", "tags": []any{"AI/ML"}},
			map[string]any{"company": "Past Company", "title": "Research Partner", "description": "past", "tags": []any{"Security"}},
		},
		"certifications": []any{
			map[string]any{"url": "u", "title": "Cloud Architect", "issuer": "Cloud Provider", "active": true},
			map[string]any{"url": "u", "title": "ML Engineer", "issuer": "Cloud Provider", "active": false},
		},
		"specializations": []any{
			map[string]any{"url": "u", "title": "Containers", "issuer_details": "Past Company"},
		},
		"thesis": map[string]any{
			"title":               "Ground truth",
			"url":                 "u",
			"institution_details": "Example University",
			"description":         "d",
			"links":               []any{map[string]any{"label": "Code", "url": "https://example.test/thesis-code"}},
		},
		"papers": []any{
			map[string]any{
				"title":      "Example Paper",
				"url":        "https://orbilu.example/example-paper",
				"venue":      "Example Conference",
				"code":       "https://example.test/paper-code",
				"code_label": "Example Paper",
			},
		},
		"tags": []any{
			map[string]any{"name": "Agent", "description": "d"},
			map[string]any{"name": "LLM", "description": "d"},
		},
		"articles": []any{
			map[string]any{
				"date":            "2024-08-16T00:00:00Z",
				"title":           "Newer",
				"description":     "d",
				"slug":            "newer",
				"tags":            []any{"Agent"},
				"reading_minutes": 9,
			},
			map[string]any{
				"date":            "2024-01-01T00:00:00Z",
				"title":           "Older",
				"description":     "d",
				"slug":            "older",
				"tags":            []any{"LLM"},
				"reading_minutes": 4,
			},
		},
		"site_pages": []any{
			map[string]any{"title": "Calculator", "description": "d", "audience": "leaders", "url": "https://example.test/sites/calc/"},
		},
		"open_source": []any{
			map[string]any{"title": "repo", "href": "https://example.test/repo", "description": "d"},
		},
		"youtube_series": []any{
			map[string]any{"title": "series", "url": "https://example.test/series", "description": "d"},
		},
		"services": []any{
			map[string]any{"title": "Advisory", "description": "d", "badge": "closed", "cta_url": "mailto:alex@example.test"},
			map[string]any{"title": "Mentoring", "description": "d", "badge": "open", "cta_url": "https://cal.example/x"},
		},
	}
}

func defaultNews() map[string]any {
	item := func(title, domain, desc, medium string, cats ...string) map[string]any {
		rawCats := make([]any, len(cats))
		for i, c := range cats {
			rawCats[i] = c
		}
		return map[string]any{
			"title":       title,
			"url":         "https://" + domain + "/" + strings.ToLower(title),
			"domain":      domain,
			"description": desc,
			"medium":      medium,
			"categories":  rawCats,
		}
	}
	edition := func(slug, title, topic, desc string, items []any) map[string]any {
		return map[string]any{
			"slug":        slug,
			"date":        slug[:10],
			"title":       title,
			"topic":       topic,
			"description": desc,
			"url":         "https://example.test/news/" + slug + "/",
			"items":       items,
		}
	}
	return map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			edition("2024-08-16", "August 16, 2024", "", "Daily briefing.", []any{
				item("Agents", "agents.example", "Agent sandboxing release.", "article", "agents", "security"),
				item("Python", "python.example", "Interpreter release.", "code", "python"),
			}),
			edition("2024-08-15-summit", "Summit: August 15, 2024", "Summit", "Summit briefing.", []any{
				item("Keynote", "summit.example", "Agent platform keynote.", "video", "agents"),
			}),
			edition("2024-07-01", "July 1, 2024", "", "Security briefing.", []any{
				item("Security", "security.example", "Supply chain advisory.", "article", "security"),
			}),
		},
	}
}

type echoToolArgs struct {
	Value string `json:"value" jsonschema:"Value to echo"`
}

func newMCPUpstreamServer(c *claims.C, supportedVersions []string) string {
	c.Helper()
	return newMCPUpstreamServerWithSequence(c, supportedVersions, nil)
}

func newMCPUpstreamServerWithSequence(c *claims.C, supportedVersions []string, seq *claims.Sequence) string {
	c.Helper()
	opts := &mcp.ServerOptions{
		Instructions: "Use the published example data.",
	}
	if len(supportedVersions) > 0 {
		opts.SupportedProtocolVersions = supportedVersions
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "Example", Version: "1.0.0"}, opts)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "echo",
		Description: "Return the supplied example text.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, args echoToolArgs) (*mcp.CallToolResult, any, error) {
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
		slug := strings.TrimPrefix(req.Params.URI, "example://articles/")
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: req.Params.URI, Text: "Article " + slug}},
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
	handler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	var rootHandler http.Handler = mux
	if seq != nil {
		rootHandler = httpseq.WrapHandler(seq, "fmind", "www.fmind.dev", mux)
	}
	httpSrv := httptest.NewServer(rootHandler)
	c.Cleanup(httpSrv.Close)
	return httpSrv.URL + "/api/profile"
}
