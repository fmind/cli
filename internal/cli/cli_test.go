package cli_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fmind/cli/v5/internal/cli"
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
	code = cli.Run(t.Context(), append([]string{"fmind"}, args...), &out, &errBuf, "5.0.0")
	return code, out.String(), errBuf.String()
}

func TestVersionAndHelpOffline(t *testing.T) {
	t.Setenv("FMIND_PROFILE_URL", "http://127.0.0.1:1/api/profile")
	code, out, errOut := runCLI(t, "--version")
	if code != 0 || strings.TrimSpace(out) != "fmind 5.0.0" || errOut != "" {
		t.Fatalf("version got (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "--help")
	if code != 0 || !strings.Contains(out, "whoami") || !strings.Contains(out, "mcp") || errOut != "" {
		t.Fatalf("help got (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "articles", "-h")
	if code != 0 || !strings.Contains(out, "--limit") || errOut != "" {
		t.Fatalf("subcommand -h got (%d, %q, %q)", code, out, errOut)
	}
	for _, args := range [][]string{{"--version", "whoami"}, {"--version", "extra"}} {
		code, out, errOut = runCLI(t, args...)
		if code != 2 || out != "" || !strings.HasPrefix(errOut, "fmind: ") {
			t.Fatalf("%v got (%d, %q, %q), want exit 2 with fmind: stderr", args, code, out, errOut)
		}
	}
}

func TestSectionsAndInterspersedSearchAndRead(t *testing.T) {
	srv := syntheticSite(t)
	t.Setenv("FMIND_PROFILE_URL", srv.URL+"/api/profile")

	sections := []string{
		"whoami", "about", "skills", "experiences", "certifications",
		"community", "papers", "projects", "sites", "articles", "tags", "news", "hire",
	}
	for _, sec := range sections {
		code, out, errOut := runCLI(t, "--no-color", sec)
		if code != 0 || strings.TrimSpace(out) == "" || errOut != "" {
			t.Errorf("section %s got (%d, %q, %q)", sec, code, out, errOut)
		}
	}

	code, out, errOut := runCLI(t, "--no-color", "search", "llm", "--tag", "LLM", "older")
	if code != 0 || !strings.Contains(out, "Older") || strings.Contains(out, "Newer") || errOut != "" {
		t.Fatalf("interspersed search got (%d, %q, %q)", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "--no-color", "search", "--", "--tag", "NonExistentTag")
	if code != 0 || strings.TrimSpace(out) != "no article matches" || errOut != "" {
		t.Fatalf("search after -- got (%d, %q, %q)", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "--color", "read", "newer", "--raw", "--json")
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
}

func TestSignalExitCodes(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cli.ErrSIGINT)
	var out, errBuf bytes.Buffer
	if code := cli.Run(ctx, []string{"fmind", "whoami"}, &out, &errBuf, "5.0.0"); code != 130 {
		t.Fatalf("SIGINT exit = %d, want 130", code)
	}
	ctx2, cancel2 := context.WithCancelCause(t.Context())
	cancel2(cli.ErrSIGTERM)
	if code := cli.Run(ctx2, []string{"fmind", "whoami"}, &out, &errBuf, "5.0.0"); code != 143 {
		t.Fatalf("SIGTERM exit = %d, want 143", code)
	}
}
