package api_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/cli/v5/internal/api"
)

func syntheticProfileMap() map[string]any {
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
			"socials":            []any{map[string]any{"name": "Code Host", "url": "https://code.example.test/alex"}},
		},
		"biography": []any{"First paragraph."},
		"expertise": []any{map[string]any{"title": "Automation", "description": "agents"}},
		"experience": []any{
			map[string]any{"company": "Current Company", "title": "Architect", "description": "current", "tags": []any{"AI/ML"}},
		},
		"leadership":      []any{map[string]any{"role": "Ambassador", "organization": "Example Foundation", "description": "d", "url": "u"}},
		"certifications":  []any{map[string]any{"url": "u", "title": "Cloud Architect", "issuer": "Cloud Provider", "active": true}},
		"specializations": []any{map[string]any{"url": "u", "title": "Containers", "issuer_details": "Past Company"}},
		"thesis": map[string]any{
			"title":               "Ground truth",
			"url":                 "u",
			"institution_details": "Example University",
			"description":         "d",
		},
		"papers": []any{
			map[string]any{"title": "Example Paper", "url": "https://orbilu.example/p", "venue": "Conf", "code": "", "code_label": ""},
		},
		"tags":           []any{map[string]any{"name": "Agent", "description": "d"}},
		"articles":       []any{map[string]any{"date": "2024-08-16T00:00:00Z", "title": "Newer", "description": "d", "slug": "newer", "tags": []any{"Agent"}, "reading_minutes": 9}},
		"site_pages":     []any{map[string]any{"title": "Calc", "description": "d", "audience": "leaders", "url": "https://example.test/calc"}},
		"open_source":    []any{map[string]any{"title": "repo", "href": "https://example.test/repo", "description": "d"}},
		"youtube_series": []any{map[string]any{"title": "series", "url": "https://example.test/yt", "description": "d"}},
		"services":       []any{map[string]any{"title": "Mentoring", "description": "d", "badge": "open", "cta_url": "https://cal.example/x"}},
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func TestValidateHTTPURL(t *testing.T) {
	t.Parallel()
	valid := []string{
		"https://www.fmind.dev/api/profile",
		"http://127.0.0.1:8080/api/profile?preview=1",
	}
	for _, raw := range valid {
		if _, err := api.ValidateHTTPURL(raw); err != nil {
			t.Errorf("ValidateHTTPURL(%q) unexpected error: %v", raw, err)
		}
	}
	invalid := []string{
		"",
		"file:///etc/passwd",
		"ftp://example.test/api",
		"http://user:synth-pass@127.0.0.1/api/profile", // betterleaks:allow (synthetic credential)
		"https://example.test/has space",
		"https://example.test/\x1b]8;;",
		"https://example.test/\u202e",
		"https://example.test/\r",
		"http://127.0.0.1:0/api/profile",
		"https://example.test:0/api/profile",
	}
	for _, raw := range invalid {
		_, err := api.ValidateHTTPURL(raw)
		if err == nil {
			t.Errorf("ValidateHTTPURL(%q) succeeded, want error", raw)
			continue
		}
		if strings.Contains(err.Error(), "synth-pass") {
			t.Errorf("ValidateHTTPURL(%q) leaked credential: %v", raw, err)
		}
	}
}

func TestOriginAndArticleURLCallTime(t *testing.T) {
	t.Setenv("FMIND_PROFILE_URL", "http://127.0.0.1:8080/api/profile/?preview=1")
	got, err := api.OriginURL("/mcp")
	if err != nil || got != "http://127.0.0.1:8080/mcp" {
		t.Fatalf("OriginURL = (%q, %v), want http://127.0.0.1:8080/mcp", got, err)
	}
	art, err := api.ArticleURL("newer-post-2026")
	if err != nil || art != "http://127.0.0.1:8080/articles/newer-post-2026.md" {
		t.Fatalf("ArticleURL = (%q, %v)", art, err)
	}
	if _, err := api.ArticleURL("../escape"); err == nil {
		t.Fatal("ArticleURL accepted traversal slug")
	}
	t.Setenv("FMIND_PROFILE_URL", "https://example.test/api/profile")
	got2, err := api.OriginURL("/api/news")
	if err != nil || got2 != "https://example.test/api/news" {
		t.Fatalf("OriginURL after env change = (%q, %v)", got2, err)
	}
}

func TestProxyFromEnvCallTime(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9001")
	t.Setenv("NO_PROXY", "localhost,.internal.test,10.0.0.0/8")

	reqExternal, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.test/api", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := api.ProxyFromEnv(reqExternal)
	if err != nil || proxy == nil || proxy.String() != "http://127.0.0.1:9001" {
		t.Fatalf("external proxy = (%v, %v)", proxy, err)
	}

	for _, bypass := range []string{"http://localhost/x", "http://api.internal.test/x", "http://10.1.2.3/x"} {
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, bypass, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := api.ProxyFromEnv(r)
		if err != nil || p != nil {
			t.Fatalf("NO_PROXY failed for %s: (%v, %v)", bypass, p, err)
		}
	}
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9002")
	proxy2, err := api.ProxyFromEnv(reqExternal)
	if err != nil || proxy2 == nil || proxy2.String() != "http://127.0.0.1:9002" {
		t.Fatalf("updated proxy = (%v, %v)", proxy2, err)
	}
	t.Setenv("HTTP_PROXY", "127.0.0.1:9003")
	proxy3, err := api.ProxyFromEnv(reqExternal)
	if err != nil || proxy3 == nil || proxy3.String() != "http://127.0.0.1:9003" {
		t.Fatalf("schemeless proxy = (%v, %v)", proxy3, err)
	}
	for _, bad := range []string{"ftp://proxy.example:21", "http://"} {
		t.Setenv("HTTP_PROXY", bad)
		if p, err := api.ProxyFromEnv(reqExternal); err == nil {
			t.Errorf("ProxyFromEnv(%q) = (%v, nil), want error", bad, p)
		}
	}
}

func TestParseProfileValidationAndSafety(t *testing.T) {
	t.Parallel()

	invalidJSON := [][]byte{
		[]byte("<html>nope</html>"),
		{0xff},
		bytes.Repeat([]byte("["), 2000),
		append(bytes.Repeat([]byte("["), 100000), bytes.Repeat([]byte("]"), 100000)...),
		[]byte(`{"metadata": NaN}`),
		[]byte(`{"metadata": -Infinity}`),
	}
	for _, payload := range invalidJSON {
		_, err := api.ParseProfile(payload)
		if err == nil || (!strings.Contains(err.Error(), "did not return JSON") && !strings.Contains(err.Error(), "nested over")) {
			t.Errorf("ParseProfile invalid payload got %v", err)
		}
	}

	// Nesting depth boundary: 32 accepted, 33 rejected.
	buildNested := func(extra int) []byte {
		doc := syntheticProfileMap()
		var nested any = []any{}
		for range api.MaxDepth - 2 + extra {
			nested = []any{nested}
		}
		meta, _ := doc["metadata"].(map[string]any)
		meta["future"] = nested
		return mustMarshal(t, doc)
	}
	if _, err := api.ParseProfile(buildNested(0)); err != nil {
		t.Fatalf("depth 32 rejected: %v", err)
	}
	if _, err := api.ParseProfile(buildNested(1)); err == nil || !strings.Contains(err.Error(), "nested over 32 levels") {
		t.Fatalf("depth 33 got %v, want nested over 32 levels", err)
	}

	// Non-finite overflowing JSON numbers rejected; finite huge integer accepted.
	doc := syntheticProfileMap()
	meta, _ := doc["metadata"].(map[string]any)
	meta["future"] = "NUMBER"
	overflow := bytes.ReplaceAll(mustMarshal(t, doc), []byte(`"NUMBER"`), []byte("1e999"))
	if _, err := api.ParseProfile(overflow); err == nil || !strings.Contains(err.Error(), "non-finite number") {
		t.Fatalf("1e999 got %v", err)
	}
	hugeInt := bytes.ReplaceAll(mustMarshal(t, doc), []byte(`"NUMBER"`), []byte("1"+strings.Repeat("0", 100)))
	if _, err := api.ParseProfile(hugeInt); err != nil {
		t.Fatalf("1e100 rejected: %v", err)
	}

	// Control characters rejected in validated string fields.
	ctrlDoc := syntheticProfileMap()
	ctrlMeta, _ := ctrlDoc["metadata"].(map[string]any)
	ctrlMeta["name"] = "Alex\x1b]52;c;bad\x07"
	if _, err := api.ParseProfile(mustMarshal(t, ctrlDoc)); err == nil || !strings.Contains(err.Error(), "terminal control characters") {
		t.Fatalf("control char got %v", err)
	}

	// Extra fields pass through in Raw.
	extraDoc := syntheticProfileMap()
	extraDoc["future_top"] = "kept"
	parsed, err := api.ParseProfile(mustMarshal(t, extraDoc))
	if err != nil {
		t.Fatalf("ParseProfile extra field: %v", err)
	}
	if diff := cmp.Diff("kept", parsed.Raw["future_top"]); diff != "" {
		t.Fatalf("Raw mismatch (-want +got):\n%s", diff)
	}
}

func TestParseMarkdown(t *testing.T) {
	t.Parallel()
	if _, err := api.ParseMarkdown([]byte{0xff}); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("invalid utf8 got %v", err)
	}
	if _, err := api.ParseMarkdown([]byte("<!doctype html><p>404</p>")); err == nil || !strings.Contains(err.Error(), "did not return Markdown") {
		t.Fatalf("html got %v", err)
	}
	if _, err := api.ParseMarkdown([]byte("   \n\t ")); err == nil || !strings.Contains(err.Error(), "did not return Markdown") {
		t.Fatalf("blank got %v", err)
	}
	if _, err := api.ParseMarkdown([]byte("# Title\n\nBad \u202e text")); err == nil || !strings.Contains(err.Error(), "terminal control characters") {
		t.Fatalf("bidi got %v", err)
	}
	got, err := api.ParseMarkdown([]byte("# Title\n\nBody.\n"))
	if err != nil || got != "# Title\n\nBody.\n" {
		t.Fatalf("valid markdown got (%q, %v)", got, err)
	}
}

func TestUnicodeLineSeparatorControls(t *testing.T) {
	t.Parallel()
	for _, r := range []rune{'\u2028', '\u2029'} {
		s := "line" + string(r) + "break"
		if !api.IsControlRune(r) {
			t.Errorf("IsControlRune(%U) = false, want true", r)
		}
		if !api.HasControlChars(s) {
			t.Errorf("HasControlChars(%q) = false, want true", s)
		}
		if escaped := api.EscapeControlChars(s); strings.ContainsRune(escaped, r) {
			t.Errorf("EscapeControlChars(%q) kept raw %U: %q", s, r, escaped)
		}
		if escapedJSON := string(api.EscapeJSONControls([]byte(`"` + s + `"`))); strings.ContainsRune(escapedJSON, r) {
			t.Errorf("EscapeJSONControls(%q) kept raw %U: %q", s, r, escapedJSON)
		}
		if _, err := api.ParseMarkdown([]byte("# Title\n\n" + s + "\n")); err == nil {
			t.Errorf("ParseMarkdown accepted %U", r)
		}
	}
}

func TestDownloadRedirectsBoundsAndErrors(t *testing.T) {
	t.Parallel()

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hop0":
			http.Redirect(w, r, "/hop1", http.StatusFound)
		case "/hop1":
			http.Redirect(w, r, "/hop2", http.StatusFound)
		case "/hop2":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/over0":
			http.Redirect(w, r, "/over1", http.StatusFound)
		case "/over1":
			http.Redirect(w, r, "/over2", http.StatusFound)
		case "/over2":
			http.Redirect(w, r, "/over3", http.StatusFound)
		case "/over3":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/bad-ftp":
			w.Header().Set("Location", "ftp://127.0.0.1/api")
			w.WriteHeader(http.StatusFound)
		case "/bad-file":
			w.Header().Set("Location", "file:///etc/passwd")
			w.WriteHeader(http.StatusFound)
		case "/bad-cred":
			credPrefix := "http://user:synth-pass@" // betterleaks:allow (synthetic credential)
			w.Header().Set("Location", strings.Replace(srv.URL, "http://", credPrefix, 1)+"/ok")
			w.WriteHeader(http.StatusFound)
		case "/big":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte("a"), api.MaxBytes+1))
		case "/err500":
			w.WriteHeader(http.StatusInternalServerError)
		case "/ok":
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	data, err := api.Download(t.Context(), srv.URL+"/hop0", "application/json", "5.0.0")
	if err != nil || string(data) != `{"ok":true}` {
		t.Fatalf("3-hop redirect failed: (%q, %v)", data, err)
	}
	if _, err := api.Download(t.Context(), srv.URL+"/over0", "application/json", "5.0.0"); err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("4-hop redirect got %v", err)
	}
	for _, path := range []string{"/bad-ftp", "/bad-file", "/bad-cred"} {
		_, err := api.Download(t.Context(), srv.URL+path, "application/json", "5.0.0")
		if err == nil || !strings.Contains(err.Error(), "unsafe URL") || strings.Contains(err.Error(), "synth-pass") {
			t.Fatalf("%s got %v", path, err)
		}
	}
	if _, err := api.Download(t.Context(), srv.URL+"/big", "application/json", "5.0.0"); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("oversized body got %v", err)
	}
	if _, err := api.Download(t.Context(), srv.URL+"/err500", "application/json", "5.0.0"); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("500 got %v", err)
	}

	// Verify HTTPS downgrade refusal and sensitive header stripping directly.
	httpsReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	httpNext, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.test/end", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.CheckRedirect(httpNext, []*http.Request{httpsReq}); err == nil || !strings.Contains(err.Error(), "HTTPS to plain HTTP") {
		t.Fatalf("HTTPS downgrade got %v", err)
	}

	srcReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/a", nil)
	if err != nil {
		t.Fatal(err)
	}
	nextReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/b", nil)
	if err != nil {
		t.Fatal(err)
	}
	nextReq.Header.Set("Authorization", "Bearer secret")
	nextReq.Header.Set("Proxy-Authorization", "Basic secret")
	nextReq.Header.Set("Cookie", "sid=secret")
	if err := api.CheckRedirect(nextReq, []*http.Request{srcReq}); err != nil {
		t.Fatalf("safe redirect rejected: %v", err)
	}
	for _, h := range []string{"Authorization", "Proxy-Authorization", "Cookie"} {
		if v := nextReq.Header.Get(h); v != "" {
			t.Errorf("redirect kept header %s=%q", h, v)
		}
	}

	// Canceled context surfaces timeout message cleanly.
	cancelledCtx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, err = api.Download(cancelledCtx, srv.URL+"/ok", "application/json", "5.0.0")
	_, ok := errors.AsType[*api.Error](err)
	if !ok || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expired deadline got %v", err)
	}
}
