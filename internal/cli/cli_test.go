package cli_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fmind/cli/v7/internal/cli"
)

func syntheticSite(t *testing.T) *httptest.Server {
	t.Helper()
	profile := map[string]any{
		"metadata": map[string]any{
			"name":               "Alex Example",
			"alternate_name":     "Example",
			"job_title":          "Software Architect",
			"headline_primary":   "Example expertise",
			"headline_secondary": "Example credentials",
			"work_location":      "Example City",
			"email":              "alex@example.test",
			"site_url":           "https://example.test",
			"future_field":       "extra-v2",
			"socials":            []any{map[string]any{"name": "Code Host", "url": "https://code.example.test/alex"}},
		},
		"biography": []any{"First paragraph."},
		"expertise": []any{map[string]any{"title": "Automation", "description": "agents"}},
		"experience": []any{
			map[string]any{"company": "Current Company", "title": "Architect", "description": "current", "tags": []any{"AI/ML"}},
			map[string]any{"company": "Past Company", "title": "Partner", "description": "past", "tags": []any{"Security"}},
		},
		"leadership":      []any{map[string]any{"role": "Ambassador", "organization": "Example Foundation", "description": "d", "url": "https://example.test/lead"}},
		"certifications":  []any{map[string]any{"url": "https://example.test/c", "title": "Cloud Architect", "issuer": "Cloud Provider", "active": true}},
		"specializations": []any{map[string]any{"url": "https://example.test/s", "title": "Containers", "issuer_details": "Past"}},
		"thesis":          map[string]any{"title": "Ground truth", "url": "https://example.test/t", "institution_details": "Example U", "description": "d"},
		"papers":          []any{map[string]any{"title": "Example Paper", "url": "https://example.test/p", "venue": "Conf", "code": "", "code_label": ""}},
		"tags":            []any{map[string]any{"name": "Agent", "description": "d"}, map[string]any{"name": "LLM", "description": "d"}},
		"articles": []any{
			map[string]any{"date": "2024-08-16T00:00:00Z", "title": "Newer", "description": "d", "slug": "newer", "tags": []any{"Agent"}, "reading_minutes": 9},
			map[string]any{"date": "2024-01-01T00:00:00Z", "title": "Older", "description": "d", "slug": "older", "tags": []any{"LLM"}, "reading_minutes": 4},
		},
		"site_pages":     []any{map[string]any{"title": "Calc", "description": "d", "audience": "leaders", "url": "https://example.test/calc"}},
		"open_source":    []any{map[string]any{"title": "repo", "href": "https://example.test/repo", "description": "d"}},
		"youtube_series": []any{map[string]any{"title": "series", "url": "https://example.test/yt", "description": "d"}},
		"services":       []any{map[string]any{"title": "Mentoring", "description": "d", "badge": "open", "cta_url": "https://cal.example/x"}},
	}
	news := map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			map[string]any{
				"slug": "2024-08-16", "date": "2024-08-16", "title": "August 16, 2024", "url": "https://example.test/news/2024-08-16/",
				"items": []any{map[string]any{"title": "Agents", "url": "https://agents.example/a", "domain": "agents.example", "description": "Agent release."}},
			},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/profile":
			b, err := json.Marshal(profile)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
		case "/api/news":
			b, err := json.Marshal(news)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
		case "/articles/newer.md":
			_, _ = w.Write([]byte("# Newer\n\nThe body of the article.\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code = cli.Run(t.Context(), append([]string{"fmind"}, args...), &out, &errBuf, "7.0.0")
	return code, out.String(), errBuf.String()
}

func TestVersionAndHelpContracts(t *testing.T) {
	t.Setenv("FMIND_PROFILE_URL", "http://127.0.0.1:1/api/profile")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("COLUMNS", "80")

	code, out, errOut := runCLI(t, "--version")
	if code != 0 || strings.TrimSpace(out) != "fmind 7.0.0" || errOut != "" {
		t.Fatalf("version got (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "--help")
	if code != 0 || !strings.Contains(out, "whoami") || !strings.Contains(out, "mcp") || !strings.Contains(out, "--timeout") || errOut != "" {
		t.Fatalf("help got (%d, %q, %q)", code, out, errOut)
	}
	for _, sec := range []string{
		"whoami", "about", "skills", "experiences", "certifications",
		"community", "papers", "projects", "sites", "articles", "read", "tags", "news", "hire", "mcp",
	} {
		code, out, errOut = runCLI(t, sec, "-h")
		if code != 0 || errOut != "" || !strings.Contains(out, "Examples:") {
			t.Fatalf("%s -h missing Examples: (%d, %q, %q)", sec, code, out, errOut)
		}
		if strings.Contains(out, "--version") {
			t.Fatalf("%s -h must not advertise root --version:\n%s", sec, out)
		}
	}
	_, mcpHelp, _ := runCLI(t, "mcp", "--help")
	_, mcpOpts, _ := strings.Cut(mcpHelp, "OPTIONS:")
	if strings.Contains(mcpOpts, "--json") || strings.Contains(mcpOpts, "--color") {
		t.Fatalf("mcp --help must not advertise --json or --color flags:\n%s", mcpHelp)
	}
	for _, listHelpCmd := range []string{"articles", "news"} {
		_, listHelp, _ := runCLI(t, listHelpCmd, "--help")
		if strings.Contains(listHelp, "(default: 0)") {
			t.Fatalf("%s --help must not show (default: 0):\n%s", listHelpCmd, listHelp)
		}
	}
	for _, args := range [][]string{{"--version", "whoami"}, {"--version", "--json"}} {
		code, out, errOut = runCLI(t, args...)
		if code != 2 || out != "" || !strings.HasPrefix(errOut, "fmind: ") {
			t.Fatalf("%v got (%d, %q, %q), want plain exit 2", args, code, out, errOut)
		}
	}
}

func TestSectionsJSONEnvelopesAndLimits(t *testing.T) {
	srv := syntheticSite(t)
	t.Setenv("FMIND_PROFILE_URL", srv.URL+"/api/profile")
	t.Setenv("TERM", "dumb")

	sections := []struct {
		cmd string
		key string
	}{
		{"whoami", "metadata"},
		{"about", "biography"},
		{"skills", "expertise"},
		{"experiences", "experience"},
		{"certifications", "certifications"},
		{"community", "leadership"},
		{"papers", "papers"},
		{"projects", "open_source"},
		{"sites", "site_pages"},
		{"articles", "articles"},
		{"tags", "tags"},
		{"news", "editions"},
		{"hire", "services"},
	}
	for _, sec := range sections {
		code, out, errOut := runCLI(t, "--no-color", sec.cmd)
		if code != 0 || strings.TrimSpace(out) == "" || errOut != "" {
			t.Errorf("section %s text got (%d, %q, %q)", sec.cmd, code, out, errOut)
		}
		code, jOut, errOut := runCLI(t, sec.cmd, "--json")
		if code != 0 || errOut != "" {
			t.Errorf("section %s --json got (%d, %q, %q)", sec.cmd, code, jOut, errOut)
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(jOut), &obj); err != nil {
			t.Errorf("section %s --json not top-level object: %v (%q)", sec.cmd, err, jOut)
			continue
		}
		if _, ok := obj[sec.key]; !ok {
			t.Errorf("section %s --json missing key %q: %+v", sec.cmd, sec.key, obj)
		}
	}

	// Out-of-range --limit rejected with exit 2 on all list commands.
	for _, listCmd := range []string{"projects", "articles", "news"} {
		for _, bad := range []string{"0", "201"} {
			code, out, errOut := runCLI(t, listCmd, "--limit", bad, "--json")
			if code != 2 || out != "" {
				t.Errorf("%s --limit %s got (%d, %q, %q), want exit 2", listCmd, bad, code, out, errOut)
			}
			var env struct {
				ErrorCode string `json:"error_code"`
			}
			if err := json.Unmarshal([]byte(errOut), &env); err != nil || env.ErrorCode != "usage_error" {
				t.Errorf("%s --limit %s bad error envelope: %v (%q)", listCmd, bad, err, errOut)
			}
		}
	}

	// Value flag --tag taking literal "--json" must not flip error envelope mode.
	code, out, errOut := runCLI(t, "articles", "--tag", "--json")
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "fmind: ") {
		t.Fatalf("articles --tag --json got (%d, %q, %q), want plain-text exit 1", code, out, errOut)
	}

	// Typed not_found JSON error envelope cleanly separates message and hint.
	code, out, errOut = runCLI(t, "articles", "--tag", "Missing", "--json")
	var notFoundEnv struct {
		ErrorCode string `json:"error_code"`
		Message   string `json:"message"`
		Hint      string `json:"hint"`
	}
	if code != 1 || out != "" || json.Unmarshal([]byte(errOut), &notFoundEnv) != nil || notFoundEnv.ErrorCode != "not_found" || strings.Contains(notFoundEnv.Message, "Choose one of:") || !strings.Contains(notFoundEnv.Hint, "Choose one of: Agent, LLM") {
		t.Fatalf("articles unknown tag --json got (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "read", "missing-slug", "--json")
	if code != 1 || out != "" || json.Unmarshal([]byte(errOut), &notFoundEnv) != nil || notFoundEnv.ErrorCode != "not_found" || strings.Contains(notFoundEnv.Message, "Try:") || !strings.Contains(notFoundEnv.Hint, "fmind articles") {
		t.Fatalf("read missing --json got (%d, %q, %q)", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "--no-color", "articles", "llm", "--tag", "LLM", "older")
	if code != 0 || !strings.Contains(out, "Older") || strings.Contains(out, "Newer") || errOut != "" {
		t.Fatalf("interspersed articles filter got (%d, %q, %q)", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "--no-color", "articles", "--", "--tag", "NonExistentTag")
	if code != 0 || strings.TrimSpace(out) != "no article matches" || errOut != "" {
		t.Fatalf("articles after -- got (%d, %q, %q)", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "--color=always", "read", "newer", "--raw", "--json")
	if code != 0 || errOut != "" || strings.Contains(out, "\x1b") {
		t.Fatalf("read --raw --json got (%d, %q, %q)", code, out, errOut)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if payload["slug"] != "newer" {
		t.Fatalf("unexpected slug: %+v", payload)
	}

	code, out, errOut = runCLI(t, "read", "bad\x1b]52;c;x\x07\u202e")
	if code != 1 || out != "" || strings.Contains(errOut, "\x1b") || strings.Contains(errOut, "\u202e") {
		t.Fatalf("escaped stderr error got (%d, %q, %q)", code, out, errOut)
	}

	// Root --timeout propagates cleanly.
	code, out, errOut = runCLI(t, "--timeout", "10s", "whoami", "--json")
	if code != 0 || errOut != "" || !strings.Contains(out, "Alex Example") {
		t.Fatalf("--timeout 10s whoami got (%d, %q, %q)", code, out, errOut)
	}

	// Projects text mode displays an explicit summary footer.
	code, out, errOut = runCLI(t, "--no-color", "projects")
	if code != 0 || errOut != "" || !strings.HasSuffix(strings.TrimSpace(out), "1/1 open source · 1/1 video series") {
		t.Fatalf("projects text footer missing: (%d, %q, %q)", code, out, errOut)
	}

	// Prescan regression checks matching urfave/cli/v3 flag parsing.
	for _, tc := range []struct {
		name     string
		args     []string
		wantJSON bool
		wantSub  string
	}{
		{"single-dash -json error", []string{"articles", "-json", "--color=bogus"}, true, "usage_error"},
		{"single-dash -tag consumes --json", []string{"articles", "-tag", "--json", "--unknown-flag"}, false, "fmind: "},
		{"--version=true suppresses JSON", []string{"--json", "--version=true", "--unknown-flag"}, false, "fmind: "},
		{"unknown arg before completion keeps JSON", []string{"--json", "bogus", "completion", "--unknown"}, true, "usage_error"},
		{"unknown arg before mcp keeps JSON", []string{"--json", "bogus", "mcp"}, true, "usage_error"},
		{"unknown arg before --json uses JSON", []string{"bogus", "--json"}, true, "usage_error"},
		{"unknown arg before --json and bad flag uses JSON", []string{"bogus", "--json", "--unknown"}, true, "usage_error"},
		{"root --no-color rejected on mcp", []string{"--no-color", "mcp"}, false, "fmind: "},
		{"root --color rejected on mcp", []string{"--color=always", "mcp"}, false, "fmind: "},
		{"root --json rejected on completion", []string{"--json", "completion", "bash"}, false, "fmind: "},
		{"root --no-color rejected on completion", []string{"--no-color", "completion", "bash"}, false, "fmind: "},
		{"root --color rejected on completion", []string{"--color=always", "completion", "bash"}, false, "fmind: "},
		{"root --json rejected on completion without shell", []string{"--json", "completion"}, false, "fmind: "},
	} {
		code, out, errOut = runCLI(t, tc.args...)
		if code != 2 || out != "" {
			t.Errorf("%s got (%d, %q, %q), want exit 2 with empty stdout", tc.name, code, out, errOut)
			continue
		}
		if tc.wantJSON {
			var env struct {
				ErrorCode string `json:"error_code"`
			}
			if err := json.Unmarshal([]byte(errOut), &env); err != nil || env.ErrorCode != tc.wantSub {
				t.Errorf("%s bad JSON envelope: err=%v out=%q", tc.name, err, errOut)
			}
		} else if !strings.Contains(errOut, tc.wantSub) {
			t.Errorf("%s stderr = %q, want substring %q", tc.name, errOut, tc.wantSub)
		}
	}
}

func TestSignalExitCodes(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cli.ErrSIGINT)
	var out, errBuf bytes.Buffer
	if code := cli.Run(ctx, []string{"fmind", "whoami"}, &out, &errBuf, "7.0.0"); code != 130 {
		t.Fatalf("SIGINT exit = %d, want 130", code)
	}
	ctx2, cancel2 := context.WithCancelCause(t.Context())
	cancel2(cli.ErrSIGTERM)
	if code := cli.Run(ctx2, []string{"fmind", "whoami"}, &out, &errBuf, "7.0.0"); code != 143 {
		t.Fatalf("SIGTERM exit = %d, want 143", code)
	}
}
