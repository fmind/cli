package cli_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/fmind/cli/v9/internal/cli"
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
				"slug": "2024-08-16", "date": "2024-08-16", "title": "August 16, 2024", "topic": "", "description": "Daily briefing.",
				"url":   "https://example.test/news/2024-08-16/",
				"items": []any{map[string]any{"title": "Agents", "url": "https://agents.example/a", "domain": "agents.example", "description": "Agent release.", "medium": "article", "categories": []any{"agents", "security"}}},
			},
			map[string]any{
				"slug": "2024-08-15", "date": "2024-08-15", "title": "August 15, 2024", "topic": "Tools", "description": "Tooling briefing.",
				"url":   "https://example.test/news/2024-08-15/",
				"items": []any{map[string]any{"title": "CLI Tools", "url": "https://tools.example/b", "domain": "tools.example", "description": "Terminal update.", "medium": "code", "categories": []any{"engineering"}}},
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
		case "/news/2024-08-16.md":
			_, _ = w.Write([]byte("# News: August 16, 2024\n\nDaily digest body.\n"))
		case "/news/2024-08-15.md":
			_, _ = w.Write([]byte("# News: August 15, 2024\n\nTooling digest body.\n"))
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
	code = cli.Run(t.Context(), append([]string{"fmind"}, args...), &out, &errBuf, "9.0.0")
	return code, out.String(), errBuf.String()
}

func TestVersionAndHelpContracts(t *testing.T) {
	t.Setenv("FMIND_PROFILE_URL", "http://127.0.0.1:1/api/profile")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("COLUMNS", "80")

	for _, flag := range []string{"--version", "-V"} {
		code, out, errOut := runCLI(t, flag)
		if code != 0 || strings.TrimSpace(out) != "fmind 9.0.0" || errOut != "" {
			t.Fatalf("%s got (%d, %q, %q)", flag, code, out, errOut)
		}
	}
	envHint := "[$FMIND_PROFILE_URL]"
	if runtime.GOOS == "windows" {
		envHint = "[%FMIND_PROFILE_URL%]"
	}
	code, out, errOut := runCLI(t, "--help")
	for _, want := range []string{"Reading & News:", "Portfolio:", "Agents:", "whoami", "profile", "mcp", "--timeout", "--profile-url", "--version, -V", envHint} {
		if code != 0 || errOut != "" || !strings.Contains(out, want) {
			t.Fatalf("help missing %q: (%d, %q, %q)", want, code, out, errOut)
		}
	}
	for _, sec := range [][]string{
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
		{"articles", "read"},
		{"articles", "tags"},
		{"read"},
		{"news"},
		{"news", "list"},
		{"news", "read"},
		{"news", "categories"},
		{"news", "mediums"},
		{"hire"},
		{"mcp"},
	} {
		code, out, errOut = runCLI(t, append(sec, "-h")...)
		if code != 0 || errOut != "" || strings.TrimSpace(out) == "" {
			t.Fatalf("%v -h failed: (%d, %q, %q)", sec, code, out, errOut)
		}
		if strings.Contains(out, "--version") {
			t.Fatalf("%v -h must not advertise root --version:\n%s", sec, out)
		}
	}
	for _, withExamples := range [][]string{
		{"articles"},
		{"articles", "list"},
		{"articles", "read"},
		{"read"},
		{"news"},
		{"news", "list"},
		{"news", "read"},
		{"mcp"},
	} {
		code, out, errOut = runCLI(t, append(withExamples, "-h")...)
		if code != 0 || errOut != "" || !strings.Contains(out, "Examples:") {
			t.Fatalf("%v -h missing Examples: (%d, %q, %q)", withExamples, code, out, errOut)
		}
	}
	_, mcpHelp, _ := runCLI(t, "mcp", "--help")
	_, mcpOpts, _ := strings.Cut(mcpHelp, "OPTIONS:")
	if strings.Contains(mcpOpts, "--json") || strings.Contains(mcpOpts, "--color") {
		t.Fatalf("mcp --help must not advertise --json or --color flags:\n%s", mcpHelp)
	}
	if !strings.Contains(mcpOpts, "--profile-url") || !strings.Contains(mcpOpts, envHint) {
		t.Fatalf("mcp --help missing --profile-url / %s:\n%s", envHint, mcpHelp)
	}
	_, compHelp, _ := runCLI(t, "completion", "--help")
	if strings.Contains(compHelp, "--profile-url") || strings.Contains(compHelp, "--timeout") || strings.Contains(compHelp, "--json") {
		t.Fatalf("completion --help must not advertise network or data flags:\n%s", compHelp)
	}
	_, newsReadHelp, _ := runCLI(t, "news", "read", "--help")
	_, newsReadOpts, _ := strings.Cut(newsReadHelp, "OPTIONS:")
	for _, flag := range []string{"--query", "--category", "--medium", "--limit"} {
		if strings.Contains(newsReadOpts, flag) {
			t.Fatalf("news read --help must not advertise %s:\n%s", flag, newsReadHelp)
		}
	}
	_, artReadHelp, _ := runCLI(t, "articles", "read", "--help")
	_, artReadOpts, _ := strings.Cut(artReadHelp, "OPTIONS:")
	for _, flag := range []string{"--query", "--tag", "--limit"} {
		if strings.Contains(artReadOpts, flag) {
			t.Fatalf("articles read --help must not advertise %s:\n%s", flag, artReadHelp)
		}
	}
	t.Setenv("FMIND_PROFILE_URL", "http://user:synth-pass@127.0.0.1/api/profile") // betterleaks:allow (synthetic credential)
	code, out, errOut = runCLI(t, "--help")
	if code != 0 || errOut != "" || strings.Contains(out, "synth-pass") {
		t.Fatalf("--help leaked FMIND_PROFILE_URL credential or failed: (%d, %q, %q)", code, out, errOut)
	}
	for _, listHelpCmd := range [][]string{{"articles"}, {"articles", "list"}, {"news"}, {"news", "list"}} {
		_, listHelp, _ := runCLI(t, append(listHelpCmd, "--help")...)
		if strings.Contains(listHelp, "(default: 0)") {
			t.Fatalf("%v --help must not show (default: 0):\n%s", listHelpCmd, listHelp)
		}
	}
	for _, args := range [][]string{
		{"--version", "whoami"},
		{"--version", "--json"},
		{"-V", "--json"},
		{"--profile-url", "https://example.test/api/profile", "--version"},
		{"--profile-url", "https://example.test/api/profile", "completion", "bash"},
	} {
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
		args []string
		key  string
	}{
		{[]string{"whoami"}, "metadata"},
		{[]string{"profile"}, "metadata"},
		{[]string{"about"}, "biography"},
		{[]string{"skills"}, "expertise"},
		{[]string{"experiences"}, "experience"},
		{[]string{"certifications"}, "certifications"},
		{[]string{"community"}, "leadership"},
		{[]string{"papers"}, "papers"},
		{[]string{"projects"}, "open_source"},
		{[]string{"sites"}, "site_pages"},
		{[]string{"articles"}, "articles"},
		{[]string{"articles", "list"}, "articles"},
		{[]string{"articles", "tags"}, "tags"},
		{[]string{"news"}, "editions"},
		{[]string{"news", "list"}, "editions"},
		{[]string{"news", "categories"}, "categories"},
		{[]string{"news", "mediums"}, "mediums"},
		{[]string{"hire"}, "services"},
	}
	for _, sec := range sections {
		textArgs := append([]string{"--no-color"}, sec.args...)
		code, out, errOut := runCLI(t, textArgs...)
		if code != 0 || strings.TrimSpace(out) == "" || errOut != "" {
			t.Errorf("section %v text got (%d, %q, %q)", sec.args, code, out, errOut)
		}
		jsonArgs := append(append([]string{}, sec.args...), "--json")
		code, jOut, errOut := runCLI(t, jsonArgs...)
		if code != 0 || errOut != "" {
			t.Errorf("section %v --json got (%d, %q, %q)", sec.args, code, jOut, errOut)
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(jOut), &obj); err != nil {
			t.Errorf("section %v --json not top-level object: %v (%q)", sec.args, err, jOut)
			continue
		}
		if _, ok := obj[sec.key]; !ok {
			t.Errorf("section %v --json missing key %q: %+v", sec.args, sec.key, obj)
		}
	}

	// Out-of-range --limit rejected with exit 2 on articles and news (and their list subcommands).
	for _, listCmd := range [][]string{{"articles"}, {"articles", "list"}, {"news"}, {"news", "list"}} {
		for _, bad := range []string{"0", "201"} {
			args := append(append([]string{}, listCmd...), "--limit", bad, "--json")
			code, out, errOut := runCLI(t, args...)
			if code != 2 || out != "" {
				t.Errorf("%v got (%d, %q, %q), want exit 2", args, code, out, errOut)
			}
			var env struct {
				ErrorCode string `json:"error_code"`
			}
			if err := json.Unmarshal([]byte(errOut), &env); err != nil || env.ErrorCode != "usage_error" {
				t.Errorf("%v bad error envelope: %v (%q)", args, err, errOut)
			}
		}
	}
	if c, o, e := runCLI(t, "projects", "--limit", "1"); c != 2 || o != "" || !strings.HasPrefix(e, "fmind: ") {
		t.Fatalf("projects --limit 1 got (%d, %q, %q), want exit 2", c, o, e)
	}
	if c, o, e := runCLI(t, "projects", "--json"); c != 0 || e != "" {
		t.Fatalf("projects --json got (%d, %q, %q)", c, o, e)
	} else {
		var proj map[string]any
		if err := json.Unmarshal([]byte(o), &proj); err != nil || len(proj) != 2 || proj["open_source"] == nil || proj["youtube_series"] == nil {
			t.Fatalf("projects --json unexpected keys: %v (%+v)", err, proj)
		}
	}

	// articles tags --json includes article_count alongside published fields.
	if c, o, e := runCLI(t, "articles", "tags", "--json"); c != 0 || e != "" {
		t.Fatalf("articles tags --json got (%d, %q, %q)", c, o, e)
	} else {
		var tagDoc struct {
			Tags []struct {
				Name         string `json:"name"`
				ArticleCount int    `json:"article_count"`
			} `json:"tags"`
		}
		if err := json.Unmarshal([]byte(o), &tagDoc); err != nil || len(tagDoc.Tags) != 2 || tagDoc.Tags[0].ArticleCount != 1 || tagDoc.Tags[1].ArticleCount != 1 {
			t.Fatalf("articles tags --json unexpected payload: %v (%s)", err, o)
		}
	}

	// news categories and news mediums emit sorted link counts.
	if c, o, e := runCLI(t, "news", "categories", "--json"); c != 0 || e != "" {
		t.Fatalf("news categories --json got (%d, %q, %q)", c, o, e)
	} else {
		var catDoc struct {
			Categories []struct {
				Name      string `json:"name"`
				LinkCount int    `json:"link_count"`
			} `json:"categories"`
		}
		if err := json.Unmarshal([]byte(o), &catDoc); err != nil || len(catDoc.Categories) != 3 || catDoc.Categories[0].Name != "agents" || catDoc.Categories[0].LinkCount != 1 {
			t.Fatalf("news categories --json unexpected payload: %v (%s)", err, o)
		}
	}
	if c, o, e := runCLI(t, "news", "mediums", "--json"); c != 0 || e != "" {
		t.Fatalf("news mediums --json got (%d, %q, %q)", c, o, e)
	} else {
		var medDoc struct {
			Mediums []struct {
				Name      string `json:"name"`
				LinkCount int    `json:"link_count"`
			} `json:"mediums"`
		}
		if err := json.Unmarshal([]byte(o), &medDoc); err != nil || len(medDoc.Mediums) != 2 || medDoc.Mediums[0].Name != "article" || medDoc.Mediums[1].Name != "code" {
			t.Fatalf("news mediums --json unexpected payload: %v (%s)", err, o)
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
	if code != 1 || out != "" || json.Unmarshal([]byte(errOut), &notFoundEnv) != nil || notFoundEnv.ErrorCode != "not_found" || strings.Contains(notFoundEnv.Message, "Try:") || !strings.Contains(notFoundEnv.Hint, "fmind articles -q missing-slug") {
		t.Fatalf("read missing --json got (%d, %q, %q)", code, out, errOut)
	}

	// Query filtering via -q / --query on articles and articles list (trimmed --tag); positional args rejected.
	for _, args := range [][]string{
		{"--no-color", "articles", "-q", "llm older", "--tag", " LLM "},
		{"--no-color", "articles", "list", "--query", "llm older", "--tag", "LLM"},
	} {
		code, out, errOut = runCLI(t, args...)
		if code != 0 || !strings.Contains(out, "Older") || strings.Contains(out, "Newer") || errOut != "" {
			t.Fatalf("%v got (%d, %q, %q)", args, code, out, errOut)
		}
	}
	if c, o, e := runCLI(t, "read"); c != 2 || o != "" || !strings.Contains(e, "missing <slug> argument") {
		t.Fatalf("read with 0 args got (%d, %q, %q), want missing <slug> argument", c, o, e)
	}
	if c, o, e := runCLI(t, "articles", "unexpected-positional"); c != 2 || o != "" || !strings.HasPrefix(e, "fmind: ") {
		t.Fatalf("articles positional got (%d, %q, %q), want exit 2", c, o, e)
	}

	// Both top-level read and articles read work identically.
	for _, args := range [][]string{
		{"--color=always", "read", "newer", "--raw", "--json"},
		{"--color=always", "articles", "read", "newer", "--raw", "--json"},
	} {
		code, out, errOut = runCLI(t, args...)
		if code != 0 || errOut != "" || strings.Contains(out, "\x1b") {
			t.Fatalf("%v got (%d, %q, %q)", args, code, out, errOut)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(out), &payload); err != nil || payload["slug"] != "newer" {
			t.Fatalf("%v invalid json: %v\n%s", args, err, out)
		}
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

	// Repeated --json invocations emit deterministic bytes (sorted map keys).
	_, firstJSON, errOut := runCLI(t, "whoami", "--json")
	if errOut != "" {
		t.Fatalf("whoami --json stderr = %q", errOut)
	}
	for i := range 9 {
		_, again, errAgain := runCLI(t, "whoami", "--json")
		if errAgain != "" || again != firstJSON {
			t.Fatalf("whoami --json run %d non-deterministic:\nfirst: %s\nagain: %s", i+2, firstJSON, again)
		}
	}

	// Filtered news text mode reports matched total distinct from shown count and archive size.
	t.Run("filtered news footer", func(t *testing.T) {
		newsPayload := map[string]any{
			"url": "https://example.test/news/",
			"editions": []any{
				map[string]any{
					"slug": "2024-08-18", "date": "2024-08-18", "title": "August 18, 2024", "url": "https://example.test/news/2024-08-18/",
					"items": []any{map[string]any{"title": "Agents", "url": "https://agents.example/a", "domain": "agents.example", "description": "Agent release."}},
				},
				map[string]any{
					"slug": "2024-08-17", "date": "2024-08-17", "title": "August 17, 2024", "url": "https://example.test/news/2024-08-17/",
					"items": []any{map[string]any{"title": "Agent Tools", "url": "https://agents.example/b", "domain": "agents.example", "description": "Tool update."}},
				},
				map[string]any{
					"slug": "2024-08-16", "date": "2024-08-16", "title": "August 16, 2024", "url": "https://example.test/news/2024-08-16/",
					"items": []any{map[string]any{"title": "Linux", "url": "https://linux.example/c", "domain": "linux.example", "description": "Kernel release."}},
				},
			},
		}
		newsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/news" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			b, err := json.Marshal(newsPayload)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
		}))
		t.Cleanup(newsSrv.Close)
		t.Setenv("FMIND_PROFILE_URL", newsSrv.URL+"/api/profile")

		c, o, e := runCLI(t, "--no-color", "news", "-q", "agent", "--limit", "1")
		if c != 0 || e != "" || !strings.HasSuffix(strings.TrimSpace(o), "1 shown · 2 matched · https://example.test/news/") {
			t.Fatalf("filtered news footer got (%d, %q, %q)", c, o, e)
		}

		// Bare `fmind news` requests ?limit=1 and preserves total from the server response.
		var sawQuery string
		pagedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/news" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			sawQuery = r.URL.RawQuery
			b, err := json.Marshal(map[string]any{
				"url":   "https://example.test/news/",
				"total": 42,
				"editions": []any{
					map[string]any{
						"slug": "2024-08-18", "date": "2024-08-18", "title": "August 18, 2024", "url": "https://example.test/news/2024-08-18/",
						"items": []any{map[string]any{"title": "Agents", "url": "https://agents.example/a", "domain": "agents.example", "description": "Agent release."}},
					},
				},
			})
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
		}))
		t.Cleanup(pagedSrv.Close)
		t.Setenv("FMIND_PROFILE_URL", pagedSrv.URL+"/api/profile")
		c, o, e = runCLI(t, "--no-color", "news")
		if c != 0 || e != "" || sawQuery != "limit=1" || !strings.HasSuffix(strings.TrimSpace(o), "1 shown · 42 editions · https://example.test/news/") {
			t.Fatalf("bare news pagination got (%d, query=%q, out=%q, err=%q)", c, sawQuery, o, e)
		}
	})

	// News category/medium filtering, unknown taxonomy refusal, and news read.
	if c, o, e := runCLI(t, "--no-color", "news", "--category", "engineering", "--medium", "code"); c != 0 || e != "" || !strings.Contains(o, "CLI Tools") || strings.Contains(o, "Agents") {
		t.Fatalf("news --category/--medium got (%d, %q, %q)", c, o, e)
	}
	if c, o, e := runCLI(t, "news", "--category", "bogus", "--json"); c != 1 || o != "" {
		t.Fatalf("news unknown category got (%d, %q, %q)", c, o, e)
	} else {
		var env struct {
			ErrorCode string `json:"error_code"`
			Hint      string `json:"hint"`
		}
		if err := json.Unmarshal([]byte(e), &env); err != nil || env.ErrorCode != "not_found" || !strings.Contains(env.Hint, "agents, engineering, security") {
			t.Fatalf("news unknown category envelope = %v %+v (%q)", err, env, e)
		}
	}
	if c, o, e := runCLI(t, "news", "--medium", "bogus", "--json"); c != 1 || o != "" {
		t.Fatalf("news unknown medium got (%d, %q, %q)", c, o, e)
	} else {
		var env struct {
			ErrorCode string `json:"error_code"`
			Hint      string `json:"hint"`
		}
		if err := json.Unmarshal([]byte(e), &env); err != nil || env.ErrorCode != "not_found" || !strings.Contains(env.Hint, "article, code") {
			t.Fatalf("news unknown medium envelope = %v %+v (%q)", err, env, e)
		}
	}
	if c, o, e := runCLI(t, "--no-color", "news", "-q", "read"); c != 0 || e != "" || strings.TrimSpace(o) != "no news edition matches" {
		t.Fatalf("news -q read got (%d, %q, %q)", c, o, e)
	}
	if c, o, e := runCLI(t, "--no-color", "news", "read", "08-16"); c != 0 || e != "" || !strings.Contains(o, "Daily digest body.") {
		t.Fatalf("news read partial slug got (%d, %q, %q)", c, o, e)
	}
	if c, o, e := runCLI(t, "news", "read", "2024-08-16", "--raw"); c != 0 || e != "" || !strings.HasPrefix(o, "# News: August 16, 2024") {
		t.Fatalf("news read --raw got (%d, %q, %q)", c, o, e)
	}
	if c, o, e := runCLI(t, "news", "read", "2024-08-16", "--json"); c != 0 || e != "" {
		t.Fatalf("news read --json got (%d, %q, %q)", c, o, e)
	} else {
		var ed map[string]any
		uerr := json.Unmarshal([]byte(o), &ed)
		md, _ := ed["markdown"].(string)
		if uerr != nil || ed["slug"] != "2024-08-16" || !strings.HasPrefix(md, "# News:") {
			t.Fatalf("news read --json payload = %v (%s)", uerr, o)
		}
	}
	if c, o, e := runCLI(t, "news", "read", "2024-08"); c != 1 || o != "" || !strings.Contains(e, "matches 2 news editions") {
		t.Fatalf("news read ambiguous got (%d, %q, %q)", c, o, e)
	}
	if c, o, e := runCLI(t, "news", "read", "missing"); c != 1 || o != "" || !strings.Contains(e, "fmind news -q missing") {
		t.Fatalf("news read missing got (%d, %q, %q)", c, o, e)
	}
	if c, o, e := runCLI(t, "news", "read", "--", "--draft"); c != 1 || o != "" || !strings.Contains(e, "fmind news -q=--draft") {
		t.Fatalf("news read -- --draft got (%d, %q, %q)", c, o, e)
	}
	if c, o, e := runCLI(t, "news", "read", "read digest"); c != 1 || o != "" || !strings.Contains(e, "fmind news -q 'read digest'") {
		t.Fatalf("news read 'read digest' hint got (%d, %q, %q)", c, o, e)
	}
	for _, badArgs := range [][]string{
		{"news", "unexpected-positional"},
		{"news", "read", "2024-08-16", "--category", "bogus"},
		{"news", "read", "2024-08-16", "--limit", "0"},
		{"news", "--category", "agents", "read", "2024-08-16"},
		{"news", "--medium", "article", "read", "2024-08-16"},
		{"news", "--limit", "1", "read", "2024-08-16"},
		{"news", "-q", "agent", "categories"},
		{"articles", "--tag", "Agent", "read", "newer"},
		{"articles", "--limit", "1", "tags"},
		{"articles", "-q", "agent", "list"},
	} {
		if c, o, e := runCLI(t, badArgs...); c != 2 || o != "" || !strings.HasPrefix(e, "fmind: ") {
			t.Errorf("%v got (%d, %q, %q), want exit 2", badArgs, c, o, e)
		}
	}

	// Lazy section-scoped validation: corrupting papers must not break whoami, read, or hire.
	t.Run("lazy section validation", func(t *testing.T) {
		partialSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/profile":
				doc := map[string]any{
					"metadata": map[string]any{
						"name": "Alex Example", "alternate_name": "Example", "job_title": "Architect",
						"headline_primary": "p", "headline_secondary": "s", "work_location": "City",
						"email": "alex@example.test", "site_url": "https://example.test", "socials": []any{},
					},
					"biography":       []any{"Bio."},
					"expertise":       []any{},
					"experience":      []any{map[string]any{"company": "Co", "title": "T", "description": "d", "tags": []any{"AI"}}},
					"leadership":      []any{},
					"certifications":  []any{},
					"specializations": []any{},
					"thesis":          map[string]any{"title": "T", "institution_details": "U", "description": "d", "url": "https://example.test/t"},
					"open_source":     []any{},
					"youtube_series":  []any{},
					"site_pages":      []any{},
					"services":        []any{map[string]any{"title": "Advisory", "description": "d", "badge": "open", "cta_url": "https://cal.example/x"}},
					"articles":        []any{map[string]any{"date": "2024-08-16T00:00:00Z", "title": "Newer", "description": "d", "slug": "newer", "tags": []any{"Agent"}, "reading_minutes": 9}},
					"tags":            []any{},
					"papers":          "broken-upstream-change",
				}
				b, err := json.Marshal(doc)
				if err != nil {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				_, _ = w.Write(b)
			case "/articles/newer.md":
				_, _ = w.Write([]byte("# Newer\n\nBody.\n"))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(partialSrv.Close)

		// CLI --profile-url overrides FMIND_PROFILE_URL on root, parent, and nested subcommands.
		t.Setenv("FMIND_PROFILE_URL", "http://127.0.0.1:1/api/profile")
		goodURL := partialSrv.URL + "/api/profile"
		for _, args := range [][]string{
			{"--profile-url", goodURL, "--no-color", "whoami"},
			{"hire", "--profile-url", goodURL, "--no-color"},
			{"read", "newer", "--raw", "--profile-url", goodURL},
			{"--profile-url", goodURL, "--no-color", "articles", "list"},
			{"--profile-url", goodURL, "--no-color", "articles", "read", "newer", "--raw"},
			{"--profile-url", goodURL, "--no-color", "articles", "tags"},
			{"--profile-url", "ftp://root-bad", "articles", "--profile-url", goodURL, "--no-color", "list"},
			{"--profile-url", "ftp://root-bad", "articles", "read", "newer", "--raw", "--profile-url", goodURL},
			{"--profile-url", "ftp://root-bad", "articles", "--profile-url", "ftp://parent-bad", "list", "--profile-url", goodURL, "--no-color"},
		} {
			if c, o, e := runCLI(t, args...); c != 0 || strings.TrimSpace(o) == "" || e != "" {
				t.Errorf("%v failed despite unrequested corrupt papers: (%d, %q, %q)", args, c, o, e)
			}
		}
		newsGoodURL := srv.URL + "/api/profile"
		for _, args := range [][]string{
			{"--profile-url", newsGoodURL, "--no-color", "news", "list"},
			{"--profile-url", newsGoodURL, "--no-color", "news", "read", "2024-08-16", "--raw"},
			{"--profile-url", newsGoodURL, "--no-color", "news", "categories"},
			{"--profile-url", newsGoodURL, "--no-color", "news", "mediums"},
			{"--profile-url", "ftp://root-bad", "news", "--profile-url", newsGoodURL, "--no-color", "categories"},
			{"--profile-url", "ftp://root-bad", "news", "read", "2024-08-16", "--raw", "--profile-url", newsGoodURL},
		} {
			if c, o, e := runCLI(t, args...); c != 0 || strings.TrimSpace(o) == "" || e != "" {
				t.Errorf("%v failed under FMIND_PROFILE_URL override: (%d, %q, %q)", args, c, o, e)
			}
		}
		for _, args := range [][]string{
			{"papers", "--profile-url", partialSrv.URL + "/api/profile"},
			{"profile", "--profile-url", partialSrv.URL + "/api/profile"},
		} {
			if c, o, e := runCLI(t, args...); c != 1 || o != "" || !strings.Contains(e, "profile.papers") {
				t.Errorf("%v should fail closed on corrupt papers: (%d, %q, %q)", args, c, o, e)
			}
		}
		// Syntactically invalid --profile-url / empty FMIND_PROFILE_URL exits 2 (usage_error).
		t.Setenv("FMIND_PROFILE_URL", "")
		if c, o, e := runCLI(t, "whoami"); c != 2 || o != "" || !strings.Contains(e, "valid http(s) URL") {
			t.Fatalf("empty FMIND_PROFILE_URL got (%d, %q, %q), want exit 2", c, o, e)
		}
		if c, o, e := runCLI(t, "whoami", "--profile-url", "ftp://bad", "--json"); c != 2 || o != "" || !strings.Contains(e, `"error_code":"usage_error"`) {
			t.Fatalf("invalid --profile-url --json got (%d, %q, %q), want usage_error exit 2", c, o, e)
		}
		// Empty published tags list returns a clean empty hint rather than dangling "Choose one of: ".
		if c, o, e := runCLI(t, "articles", "--tag", "Missing", "--profile-url", partialSrv.URL+"/api/profile"); c != 1 || o != "" || !strings.Contains(e, "No tag values published.") {
			t.Fatalf("empty tags list hint got (%d, %q, %q)", c, o, e)
		}
	})

	// Projects text mode displays open-source and video series entries without a limit footer.
	code, out, errOut = runCLI(t, "--no-color", "projects")
	if code != 0 || errOut != "" || !strings.Contains(out, "repo") || !strings.Contains(out, "VIDEO SERIES") || strings.Contains(out, "open source") {
		t.Fatalf("projects text output unexpected: (%d, %q, %q)", code, out, errOut)
	}

	// Flag-parsing error envelope checks matching urfave/cli/v3 parsed state.
	for _, tc := range []struct {
		name     string
		args     []string
		wantJSON bool
		wantSub  string
	}{
		{"single-dash -json error", []string{"articles", "-json", "--color=bogus"}, true, "usage_error"},
		{"single-dash -tag consumes --json", []string{"articles", "-tag", "--json", "--unknown-flag"}, false, "fmind: "},
		{"single-dash -q consumes --json", []string{"articles", "list", "-q", "--json", "--unknown-flag"}, false, "fmind: "},
		{"subcommand --json with unknown flag", []string{"articles", "--json", "--unknown-flag"}, true, "usage_error"},
		{"subcommand --json with bad limit syntax", []string{"articles", "--json", "--limit=abc"}, true, "usage_error"},
		{"root --json before unknown flag and mcp", []string{"--json", "--unknown-flag", "mcp"}, true, "usage_error"},
		{"root --json with mcp --json", []string{"--json", "mcp", "--json"}, false, "fmind: "},
		{"root --json with mcp unknown flag", []string{"--json", "mcp", "--unknown-flag"}, false, "fmind: "},
		{"root --json=false rejected on mcp", []string{"--json=false", "mcp"}, false, "fmind: "},
		{"root --json overridden by --json=false", []string{"--json", "articles", "--json=false", "--unknown-flag"}, false, "fmind: "},
		{"--version=true suppresses JSON", []string{"--json", "--version=true", "--unknown-flag"}, false, "fmind: "},
		{"-V suppresses JSON", []string{"--json", "-V", "--unknown-flag"}, false, "fmind: "},
		{"--version=false restores JSON", []string{"--version", "--version=false", "--json", "--unknown-flag"}, true, "usage_error"},
		{"root --color rejected on --version", []string{"--color=always", "--version"}, false, "fmind: "},
		{"root --timeout rejected on --version", []string{"--timeout=5s", "--version"}, false, "fmind: "},
		{"unknown arg before completion keeps JSON", []string{"--json", "bogus", "completion", "--unknown"}, true, "usage_error"},
		{"unknown arg before mcp keeps JSON", []string{"--json", "bogus", "mcp"}, true, "usage_error"},
		{"root --no-color rejected on mcp", []string{"--no-color", "mcp"}, false, "fmind: "},
		{"root --color rejected on mcp", []string{"--color=always", "mcp"}, false, "fmind: "},
		{"root --json rejected on completion", []string{"--json", "completion", "bash"}, false, "fmind: "},
		{"root --no-color rejected on completion", []string{"--no-color", "completion", "bash"}, false, "fmind: "},
		{"root --color rejected on completion", []string{"--color=always", "completion", "bash"}, false, "fmind: "},
		{"root --timeout rejected on completion", []string{"--timeout=5s", "completion", "bash"}, false, "fmind: "},
		{"root --json rejected on completion without shell", []string{"--json", "completion"}, false, "fmind: "},
		{"nested news read --json unknown flag", []string{"news", "read", "--json", "--unknown-flag"}, true, "usage_error"},
		{"nested --json news read unknown category", []string{"--json", "news", "read", "--category", "agents"}, true, "usage_error"},
		{"nested --json articles read unknown tag", []string{"--json", "articles", "read", "--tag", "Agent"}, true, "usage_error"},
		{"nested news --profile-url consumes --json", []string{"news", "--profile-url", "--json", "--unknown-flag"}, false, "fmind: "},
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
	if code := cli.Run(ctx, []string{"fmind", "whoami"}, &out, &errBuf, "9.0.0"); code != 130 {
		t.Fatalf("SIGINT exit = %d, want 130", code)
	}
	ctx2, cancel2 := context.WithCancelCause(t.Context())
	cancel2(cli.ErrSIGTERM)
	if code := cli.Run(ctx2, []string{"fmind", "whoami"}, &out, &errBuf, "9.0.0"); code != 143 {
		t.Fatalf("SIGTERM exit = %d, want 143", code)
	}
}

type epipeWriter struct{}

func (epipeWriter) Write([]byte) (int, error) { return 0, syscall.EPIPE }

func TestBrokenPipeOutputExitsZero(t *testing.T) {
	srv := syntheticSite(t)
	t.Setenv("FMIND_PROFILE_URL", srv.URL+"/api/profile")
	for _, args := range [][]string{
		{"fmind", "--version"},
		{"fmind", "--no-color", "whoami"},
		{"fmind", "whoami", "--json"},
	} {
		var errBuf bytes.Buffer
		if code := cli.Run(t.Context(), args, epipeWriter{}, &errBuf, "9.0.0"); code != 0 || errBuf.Len() != 0 {
			t.Errorf("%v on EPIPE got (code=%d, stderr=%q), want (0, empty)", args, code, errBuf.String())
		}
	}
}
