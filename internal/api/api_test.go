package api_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/errs"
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

func newTestHTTPClientWithProxy(t *testing.T, timeout time.Duration, allowLoopback bool, proxyFn func(*http.Request) (*url.URL, error)) *http.Client {
	t.Helper()
	tr := api.NewTransportWithProxy(timeout, allowLoopback, proxyFn)
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{
		Transport:     tr,
		CheckRedirect: api.CheckRedirect,
	}
}

func newTestHTTPClient(t *testing.T, timeout time.Duration, allowLoopback bool) *http.Client {
	t.Helper()
	return newTestHTTPClientWithProxy(t, timeout, allowLoopback, nil)
}

func TestValidateHTTPURL(t *testing.T) {
	t.Parallel()
	valid := []string{
		"https://www.fmind.dev/api/profile",
		"http://127.0.0.1:8080/api/profile?preview=1",
		"http://[::1]:8080/api/profile",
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
		"https://example.test/\x9b2J",
		"https://example.test/\xff",
		"http://127.0.0.1:0/api/profile",
		"https://example.test:0/api/profile",
		"http://[fe80::1%25eth0]/api/profile",
		"http://169.254.169.254/latest/meta-data/",
		"https://10.0.0.1/api/profile",
		"http://[::ffff:0:169.254.169.254]/api/profile",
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

func TestOriginAndArticleURL(t *testing.T) {
	t.Parallel()
	const local = "http://127.0.0.1:8080/api/profile/?preview=1"
	got, err := api.OriginURL(local, "/mcp")
	if err != nil || got != "http://127.0.0.1:8080/mcp" {
		t.Fatalf("OriginURL = (%q, %v), want http://127.0.0.1:8080/mcp", got, err)
	}
	art, err := api.ArticleURL(local, "newer-post-2026")
	if err != nil || art != "http://127.0.0.1:8080/articles/newer-post-2026.md" {
		t.Fatalf("ArticleURL = (%q, %v)", art, err)
	}
	if _, err := api.ArticleURL(local, "../escape"); err == nil {
		t.Fatal("ArticleURL accepted traversal slug")
	}
	got2, err := api.OriginURL("https://example.test/api/profile", "/api/news")
	if err != nil || got2 != "https://example.test/api/news" {
		t.Fatalf("OriginURL https = (%q, %v)", got2, err)
	}
}

func TestProxyLoopbackBypass(t *testing.T) {
	t.Parallel()
	called := false
	tr := api.NewTransportWithProxy(api.Timeout, true, func(_ *http.Request) (*url.URL, error) {
		called = true
		return nil, errors.New("proxy must not be called for loopback")
	})
	t.Cleanup(tr.CloseIdleConnections)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: tr, CheckRedirect: api.CheckRedirect}
	for _, raw := range []string{srv.URL, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, raw, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("loopback %s failed: %v", raw, err)
		}
		_ = resp.Body.Close()
		if called {
			t.Fatalf("proxy callback invoked for loopback %s", raw)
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

	// Nesting depth boundary: 32 containers accepted (both empty and holding a scalar), 33 rejected.
	buildNested := func(extra int, leaf any) []byte {
		doc := syntheticProfileMap()
		nested := leaf
		for range api.MaxDepth - 3 + extra {
			nested = []any{nested}
		}
		meta, _ := doc["metadata"].(map[string]any)
		meta["future"] = nested
		return mustMarshal(t, doc)
	}
	if _, err := api.ParseProfile(buildNested(0, []any{})); err != nil {
		t.Fatalf("depth 32 empty rejected: %v", err)
	}
	if _, err := api.ParseProfile(buildNested(0, []any{1})); err != nil {
		t.Fatalf("depth 32 with scalar rejected: %v", err)
	}
	if _, err := api.ParseProfile(buildNested(1, []any{})); err == nil || !strings.Contains(err.Error(), "nested over 32 levels") {
		t.Fatalf("depth 33 empty got %v, want nested over 32 levels", err)
	}
	if _, err := api.ParseProfile(buildNested(1, []any{1})); err == nil || !strings.Contains(err.Error(), "nested over 32 levels") {
		t.Fatalf("depth 33 scalar got %v, want nested over 32 levels", err)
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

	// Null elements inside string slices must fail closed instead of coercing to empty strings.
	bioNullDoc := syntheticProfileMap()
	bioNullDoc["biography"] = []any{"First paragraph.", nil}
	if _, err := api.ParseProfile(mustMarshal(t, bioNullDoc)); err == nil || !strings.Contains(err.Error(), "profile.biography[1]") {
		t.Fatalf("null in biography got %v, want profile.biography[1] error", err)
	}
	tagNullDoc := syntheticProfileMap()
	artsList, _ := tagNullDoc["articles"].([]any)
	a0, _ := artsList[0].(map[string]any)
	a0["tags"] = []any{"Agent", nil}
	if _, err := api.ParseProfile(mustMarshal(t, tagNullDoc)); err == nil || !strings.Contains(err.Error(), "profile.articles[0].tags[1]") {
		t.Fatalf("null in article tags got %v, want profile.articles[0].tags[1] error", err)
	}

	// Control characters rejected in validated string fields and JSON object keys.
	ctrlDoc := syntheticProfileMap()
	ctrlMeta, _ := ctrlDoc["metadata"].(map[string]any)
	ctrlMeta["name"] = "Alex\x1b]52;c;bad\x07"
	if _, err := api.ParseProfile(mustMarshal(t, ctrlDoc)); err == nil || !strings.Contains(err.Error(), "terminal control characters") {
		t.Fatalf("control char got %v", err)
	}
	ctrlKeyDoc := syntheticProfileMap()
	ctrlKeyDoc["bad\x1b[2Jkey"] = "value"
	if _, err := api.ParseProfile(mustMarshal(t, ctrlKeyDoc)); err == nil || !strings.Contains(err.Error(), "terminal control characters") {
		t.Fatalf("control char in object key got %v", err)
	}
	ctrlNestedKeyDoc := syntheticProfileMap()
	ctrlNestedMeta, _ := ctrlNestedKeyDoc["metadata"].(map[string]any)
	ctrlNestedMeta["bad\u202ekey"] = "value"
	if _, err := api.ParseProfile(mustMarshal(t, ctrlNestedKeyDoc)); err == nil || !strings.Contains(err.Error(), "terminal control characters") {
		t.Fatalf("bidi control in nested object key got %v", err)
	}

	// Extra fields pass through in Raw and struct Extra.
	extraDoc := syntheticProfileMap()
	extraDoc["future_top"] = "kept"
	extraMeta, _ := extraDoc["metadata"].(map[string]any)
	extraMeta["future_nested"] = "nested-kept"
	parsed, err := api.ParseProfile(mustMarshal(t, extraDoc))
	if err != nil {
		t.Fatalf("ParseProfile extra field: %v", err)
	}
	if string(parsed.Raw["future_top"]) != `"kept"` || string(parsed.Metadata.Extra["future_nested"]) != `"nested-kept"` {
		t.Fatalf("extra passthrough mismatch: top=%q nested=%q", parsed.Raw["future_top"], parsed.Metadata.Extra["future_nested"])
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
	for _, r := range []rune{'\u2028', '\u2029'} {
		if _, err := api.ParseMarkdown([]byte("# Title\n\nline" + string(r) + "break\n")); err == nil {
			t.Errorf("ParseMarkdown accepted %U", r)
		}
	}
	got, err := api.ParseMarkdown([]byte("# Title\n\nBody.\n"))
	if err != nil || got != "# Title\n\nBody.\n" {
		t.Fatalf("valid markdown got (%q, %v)", got, err)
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
		case "/hop2", "/over3":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/over0":
			http.Redirect(w, r, "/over1", http.StatusFound)
		case "/over1":
			http.Redirect(w, r, "/over2", http.StatusFound)
		case "/over2":
			http.Redirect(w, r, "/over3", http.StatusFound)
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
		case "/gzip-ok":
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			gz := gzip.NewWriter(w)
			_, _ = gz.Write([]byte(`{"ok":true}`))
			_ = gz.Close()
		case "/gzip-bomb":
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			gz := gzip.NewWriter(w)
			chunk := bytes.Repeat([]byte("a"), 64*1024)
			for written := 0; written <= api.MaxBytes; written += len(chunk) {
				_, _ = gz.Write(chunk)
			}
			_ = gz.Close()
		case "/gzip-wire-over":
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			var emptyMember bytes.Buffer
			gz := gzip.NewWriter(&emptyMember)
			_ = gz.Close()
			member := emptyMember.Bytes()
			batch := bytes.Repeat(member, 4096)
			for written := 0; written <= api.MaxBytes; written += len(batch) {
				if _, err := w.Write(batch); err != nil {
					return
				}
			}
		case "/bad-encoding":
			w.Header().Set("Content-Encoding", "br")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/err500":
			w.WriteHeader(http.StatusInternalServerError)
		case "/ok":
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	client := api.NewClient(srv.URL+"/api/profile", api.Timeout, "7.0.0")
	t.Cleanup(client.Close)
	data, err := client.Download(t.Context(), srv.URL+"/hop0", "application/json")
	if err != nil || string(data) != `{"ok":true}` {
		t.Fatalf("3-hop redirect failed: (%q, %v)", data, err)
	}
	if _, err := client.Download(t.Context(), srv.URL+"/over0", "application/json"); err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("4-hop redirect got %v", err)
	}
	for _, path := range []string{"/bad-ftp", "/bad-file", "/bad-cred"} {
		_, err := client.Download(t.Context(), srv.URL+path, "application/json")
		if err == nil || !strings.Contains(err.Error(), "unsafe URL") || strings.Contains(err.Error(), "synth-pass") {
			t.Fatalf("%s got %v", path, err)
		}
	}
	if _, err := client.Download(t.Context(), srv.URL+"/big", "application/json"); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("oversized body got %v", err)
	}
	if gzData, err := client.Download(t.Context(), srv.URL+"/gzip-ok", "application/json"); err != nil || string(gzData) != `{"ok":true}` {
		t.Fatalf("valid gzip body got (%q, %v)", gzData, err)
	}
	if _, err := client.Download(t.Context(), srv.URL+"/gzip-bomb", "application/json"); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("gzip decompressed bomb got %v", err)
	}
	if _, err := client.Download(t.Context(), srv.URL+"/gzip-wire-over", "application/json"); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("gzip wire-over body got %v", err)
	}
	if _, err := client.Download(t.Context(), srv.URL+"/bad-encoding", "application/json"); err == nil {
		t.Fatal("unsupported Content-Encoding unexpectedly succeeded")
	}
	if _, err := client.Download(t.Context(), srv.URL+"/err500", "application/json"); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("500 got %v", err)
	}

	// Verify HTTPS downgrade refusal and sensitive header stripping directly.
	httpsReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/start", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	httpNext, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.test/end", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.CheckRedirect(httpNext, []*http.Request{httpsReq}); err == nil || !strings.Contains(err.Error(), "HTTPS to plain HTTP") {
		t.Fatalf("HTTPS downgrade got %v", err)
	}

	// Cross-origin redirect and control characters in Location are rejected.
	crossNext, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://evil.example/api/profile", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.CheckRedirect(crossNext, []*http.Request{httpsReq}); err == nil || !strings.Contains(err.Error(), "unsafe URL") {
		t.Fatalf("cross-origin redirect got %v", err)
	}
	ctrlNext, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/b", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	ctrlNext.Response = &http.Response{Header: http.Header{"Location": []string{"https://example.test/b\x1b]52;c;x"}}}
	if err := api.CheckRedirect(ctrlNext, []*http.Request{httpsReq}); err == nil || !strings.Contains(err.Error(), "unsafe URL") {
		t.Fatalf("control Location redirect got %v", err)
	}

	srcReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/a", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	nextReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/b", http.NoBody)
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

	// Canceled context surfaces typed timeout error cleanly.
	cancelledCtx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, err = client.Download(cancelledCtx, srv.URL+"/ok", "application/json")
	apiErr, ok := errors.AsType[*errs.Error](err)
	if !ok || apiErr.Code != errs.CodeTimeout || !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expired deadline got %v", err)
	}

	// Non-loopback client refuses dialing loopback IP literal directly.
	strictClient := newTestHTTPClient(t, api.Timeout, false)
	strictReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/ok", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := strictClient.Do(strictReq); err == nil {
		_ = resp.Body.Close()
		t.Fatal("non-loopback HTTP client dialed loopback server")
	} else if !strings.Contains(err.Error(), "non-public IP") {
		t.Fatalf("strictClient err = %v, want non-public IP refusal", err)
	}
}

func TestParseNewsLoadersAndRawSlice(t *testing.T) {
	t.Parallel()
	newsDoc := map[string]any{
		"url":        "https://example.test/news/",
		"future_key": "kept",
		"editions": []any{
			map[string]any{
				"slug":  "2024-08-16",
				"date":  "2024-08-16",
				"title": "August 16, 2024",
				"url":   "https://example.test/news/2024-08-16/",
				"items": []any{
					map[string]any{
						"title":       "Agents",
						"url":         "https://agents.example/a",
						"domain":      "agents.example",
						"description": "Release.",
					},
				},
			},
		},
	}

	archive, err := api.ParseNews(mustMarshal(t, newsDoc))
	if err != nil || len(archive.Editions) != 1 || archive.URL != "https://example.test/news/" {
		t.Fatalf("ParseNews got (%+v, %v)", archive, err)
	}
	if _, err := api.ParseNews([]byte(`{"url":123,"editions":[]}`)); err == nil || !strings.Contains(err.Error(), "invalid news archive") {
		t.Fatalf("invalid ParseNews got %v", err)
	}
	if _, err := api.ParseProfile([]byte(`{"metadata":{}}`)); err == nil || !strings.Contains(err.Error(), "invalid portfolio document") {
		t.Fatalf("missing profile fields got %v", err)
	}

	// Reject float and out-of-range integer in reading_minutes.
	for _, badNum := range []string{"3.5", "99999999999999999999"} {
		doc := syntheticProfileMap()
		arts, _ := doc["articles"].([]any)
		a0, _ := arts[0].(map[string]any)
		a0["reading_minutes"] = "NUM"
		raw := bytes.ReplaceAll(mustMarshal(t, doc), []byte(`"NUM"`), []byte(badNum))
		if _, err := api.ParseProfile(raw); err == nil || !strings.Contains(err.Error(), "profile.articles[0]") {
			t.Errorf("ParseProfile reading_minutes=%s got %v", badNum, err)
		}
	}

	if _, err := api.ParseProfile(mustMarshal(t, syntheticProfileMap())); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/profile":
			_, _ = w.Write(mustMarshal(t, syntheticProfileMap()))
		case "/api/news":
			_, _ = w.Write(mustMarshal(t, newsDoc))
		case "/articles/newer.md":
			_, _ = w.Write([]byte("# Newer\n\nBody.\n"))
		case "/truncated":
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("short"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	client := api.NewClient(srv.URL+"/api/profile", api.Timeout, "7.0.0")
	t.Cleanup(client.Close)
	if p, err := client.LoadProfileSections(t.Context(), api.SectionAll); err != nil || p.Metadata.Name != "Alex Example" {
		t.Fatalf("LoadProfileSections got (%+v, %v)", p, err)
	}
	if n, err := client.LoadNews(t.Context()); err != nil || len(n.Editions) != 1 {
		t.Fatalf("LoadNews got (%+v, %v)", n, err)
	}
	if md, err := client.LoadArticle(t.Context(), "newer"); err != nil || !strings.HasPrefix(md, "# Newer") {
		t.Fatalf("LoadArticle got (%q, %v)", md, err)
	}
	if _, err := client.Download(t.Context(), srv.URL+"/truncated", "application/json"); err == nil {
		t.Fatal("Download accepted truncated Content-Length response")
	}
}

func TestParseProfileSectionsAndNewsMarkdown(t *testing.T) {
	t.Parallel()

	// Corrupting an unrequested section succeeds when only SectionMetadata is validated,
	// while requesting the corrupted section or SectionAll fails closed.
	partialDoc := syntheticProfileMap()
	partialDoc["papers"] = "invalid-papers"
	payload := mustMarshal(t, partialDoc)
	scoped, err := api.ParseProfileSections(payload, api.SectionMetadata)
	if err != nil || scoped.Metadata.Name != "Alex Example" {
		t.Fatalf("ParseProfileSections(SectionMetadata) got (%+v, %v)", scoped, err)
	}
	if _, err := api.ParseProfileSections(payload, api.SectionPapers); err == nil || !strings.Contains(err.Error(), "profile.papers") {
		t.Fatalf("ParseProfileSections(SectionPapers) got %v, want profile.papers error", err)
	}
	if _, err := api.ParseProfileSections(payload, 0); err == nil || !strings.Contains(err.Error(), "profile.papers") {
		t.Fatalf("ParseProfileSections(0) got %v, want SectionAll failure", err)
	}
	if _, err := api.ParseProfileSections(bytes.Repeat([]byte("["), api.MaxDepth+1), api.SectionMetadata); err == nil {
		t.Fatal("ParseProfileSections bypassed MaxDepth limit")
	}
	if _, err := api.ParseProfileSections([]byte{0xff}, api.SectionMetadata); err == nil {
		t.Fatal("ParseProfileSections bypassed UTF-8 validation")
	}

	// Optional /api/news fields decode cleanly and reject terminal control characters.
	richNews := map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			map[string]any{
				"slug":         "2026-12-23",
				"date":         "2026-12-23",
				"title":        "December 23, 2026",
				"topic":        "Agents",
				"description":  "Curated links.",
				"url":          "https://example.test/news/2026-12-23/",
				"markdown_url": "https://example.test/news/2026-12-23.md",
				"items": []any{
					map[string]any{
						"title":       "Agents",
						"url":         "https://agents.example/a",
						"domain":      "agents.example",
						"description": "Release.",
						"medium":      "article",
						"categories":  []any{"agents", "security"},
					},
				},
			},
		},
	}
	parsedNews, err := api.ParseNews(mustMarshal(t, richNews))
	if err != nil || parsedNews.Editions[0].Topic != "Agents" || parsedNews.Editions[0].MarkdownURL == "" || parsedNews.Editions[0].Items[0].Medium != "article" || len(parsedNews.Editions[0].Items[0].Categories) != 2 {
		t.Fatalf("ParseNews rich fields got (%+v, %v)", parsedNews, err)
	}
	badNews := map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			map[string]any{
				"slug":  "2026-12-23",
				"date":  "2026-12-23",
				"title": "December 23, 2026",
				"topic": "Bad\x1b]52;c;x",
				"url":   "https://example.test/news/2026-12-23/",
				"items": []any{},
			},
		},
	}
	if _, err := api.ParseNews(mustMarshal(t, badNews)); err == nil || !strings.Contains(err.Error(), "terminal control characters") {
		t.Fatalf("ParseNews control in optional topic got %v", err)
	}
	badCats := map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			map[string]any{
				"slug":  "2026-12-23",
				"date":  "2026-12-23",
				"title": "December 23, 2026",
				"url":   "https://example.test/news/2026-12-23/",
				"items": []any{
					map[string]any{
						"title":       "A",
						"url":         "https://a.example",
						"domain":      "a.example",
						"description": "d",
						"categories":  []any{"ok", "bad\u202e"},
					},
				},
			},
		},
	}
	if _, err := api.ParseNews(mustMarshal(t, badCats)); err == nil || !strings.Contains(err.Error(), "terminal control characters") {
		t.Fatalf("ParseNews control in categories got %v", err)
	}
	nullCats := map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			map[string]any{
				"slug":  "2026-12-23",
				"date":  "2026-12-23",
				"title": "December 23, 2026",
				"url":   "https://example.test/news/2026-12-23/",
				"items": []any{
					map[string]any{
						"title":       "A",
						"url":         "https://a.example",
						"domain":      "a.example",
						"description": "d",
						"categories":  []any{"ok", nil},
					},
				},
			},
		},
	}
	if _, err := api.ParseNews(mustMarshal(t, nullCats)); err == nil || !strings.Contains(err.Error(), "news.editions[0].items[0].categories[1]") {
		t.Fatalf("ParseNews null in categories got %v, want news.editions[0].items[0].categories[1] error", err)
	}

	// Second array elements must report index [1], not [0], across all strictObjectUnmarshaler types.
	twoItemsMissing := map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			map[string]any{
				"slug": "2026-12-23", "date": "2026-12-23", "title": "Dec 23",
				"url": "https://example.test/news/2026-12-23/",
				"items": []any{
					map[string]any{"title": "Good", "url": "https://a.example", "domain": "a.example", "description": "d"},
					map[string]any{"title": "Bad", "url": "https://b.example", "domain": "b.example"},
				},
			},
		},
	}
	if _, err := api.ParseNews(mustMarshal(t, twoItemsMissing)); err == nil || !strings.Contains(err.Error(), "news.editions[0].items[1].description") {
		t.Fatalf("ParseNews items[1] missing field got %v, want items[1].description", err)
	}
	twoItemsNonObj := map[string]any{
		"url": "https://example.test/news/",
		"editions": []any{
			map[string]any{
				"slug": "2026-12-23", "date": "2026-12-23", "title": "Dec 23",
				"url": "https://example.test/news/2026-12-23/",
				"items": []any{
					map[string]any{"title": "Good", "url": "https://a.example", "domain": "a.example", "description": "d"},
					"not-an-object",
				},
			},
		},
	}
	if _, err := api.ParseNews(mustMarshal(t, twoItemsNonObj)); err == nil || !strings.Contains(err.Error(), "news.editions[0].items[1]") {
		t.Fatalf("ParseNews items[1] non-object got %v, want items[1]", err)
	}
	badSocial := syntheticProfileMap()
	badSocialMeta, _ := badSocial["metadata"].(map[string]any)
	badSocialMeta["socials"] = []any{
		map[string]any{"name": "Code", "url": "https://code.example"},
		map[string]any{"name": "Docs", "url": 123},
	}
	if _, err := api.ParseProfileSections(mustMarshal(t, badSocial), api.SectionMetadata); err == nil || !strings.Contains(err.Error(), "profile.metadata.socials[1].url") {
		t.Fatalf("ParseProfile socials[1] wrong type got %v, want socials[1].url", err)
	}
	badThesisLink := syntheticProfileMap()
	badThesis, _ := badThesisLink["thesis"].(map[string]any)
	badThesis["links"] = []any{
		map[string]any{"label": "PDF", "url": "https://example.test/pdf"},
		map[string]any{"label": "Code"},
	}
	if _, err := api.ParseProfileSections(mustMarshal(t, badThesisLink), api.SectionThesis); err == nil || !strings.Contains(err.Error(), "profile.thesis.links[1].url") {
		t.Fatalf("ParseProfile thesis.links[1] missing url got %v, want thesis.links[1].url", err)
	}

	// NewsMarkdownURL enforces same-origin safety and validates fallback slugs.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/news/2026-12-23.md":
			_, _ = w.Write([]byte("# News: December 23, 2026\n\nBody.\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	const origin = "https://www.fmind.dev/api/profile"
	if got, err := api.NewsMarkdownURL(origin, api.NewsEdition{Slug: "2026-12-23", MarkdownURL: "https://www.fmind.dev/news/2026-12-23.md"}); err != nil || got != "https://www.fmind.dev/news/2026-12-23.md" {
		t.Fatalf("NewsMarkdownURL same-origin got (%q, %v)", got, err)
	}
	if got, err := api.NewsMarkdownURL(origin, api.NewsEdition{Slug: "2026-12-23"}); err != nil || got != "https://www.fmind.dev/news/2026-12-23.md" {
		t.Fatalf("NewsMarkdownURL fallback got (%q, %v)", got, err)
	}
	for _, tc := range []struct {
		name string
		ed   api.NewsEdition
	}{
		{"cross-origin", api.NewsEdition{Slug: "2026-12-23", MarkdownURL: "https://evil.example/news/2026-12-23.md"}},
		{"https-downgrade", api.NewsEdition{Slug: "2026-12-23", MarkdownURL: "http://www.fmind.dev/news/2026-12-23.md"}},
		{"credentialed", api.NewsEdition{Slug: "2026-12-23", MarkdownURL: "https://user:synth-pass@www.fmind.dev/news/2026-12-23.md"}}, // betterleaks:allow (synthetic credential)
		{"private-ip", api.NewsEdition{Slug: "2026-12-23", MarkdownURL: "https://127.0.0.1/news/2026-12-23.md"}},
		{"traversal-slug", api.NewsEdition{Slug: "../secret"}},
	} {
		if _, err := api.NewsMarkdownURL(origin, tc.ed); err == nil || strings.Contains(err.Error(), "synth-pass") {
			t.Errorf("NewsMarkdownURL(%s) = err %v, want safe refusal", tc.name, err)
		}
	}

	client := api.NewClient(srv.URL+"/api/profile", api.Timeout, "8.0.0")
	t.Cleanup(client.Close)
	md, err := client.LoadNewsMarkdown(t.Context(), api.NewsEdition{Slug: "2026-12-23", MarkdownURL: srv.URL + "/news/2026-12-23.md"})
	if err != nil || !strings.HasPrefix(md, "# News:") {
		t.Fatalf("LoadNewsMarkdown got (%q, %v)", md, err)
	}
}

func TestSSRFIPClassification(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"localhost", "LOCALHOST", "127.0.0.1", "::1"} {
		if !api.IsLoopbackHost(host) {
			t.Errorf("IsLoopbackHost(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"www.fmind.dev", "169.254.169.254", "10.0.0.1"} {
		if api.IsLoopbackHost(host) {
			t.Errorf("IsLoopbackHost(%q) = true, want false", host)
		}
	}
	blocked := []string{
		"0.0.0.0", "10.0.0.1", "100.64.0.1", "127.0.0.1", "169.254.169.254",
		"172.16.0.1", "192.168.1.1", "192.0.2.1", "198.18.0.1", "224.0.0.1",
		"::", "::1", "::ffff:169.254.169.254", "::ffff:127.0.0.1", "::ffff:0:169.254.169.254",
		"2001::1", "2002::1", "3fff::1", "5f00::1", "64:ff9b::1", "64:ff9b::1%eth0",
		"fe80::1", "fc00::1", "fd00:ec2::254", "fec0::1",
	}
	for _, s := range blocked {
		if !api.IsBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("IsBlockedIP(%s) = false, want true", s)
		}
	}
	for _, s := range []string{"93.184.216.34", "1.1.1.1", "2606:2800:220:1:248:1893:25c8:1946"} {
		if api.IsBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("IsBlockedIP(%s) = true, want false", s)
		}
	}
}

type trackingReadCloser struct {
	io.Reader

	closed bool
}

func (r *trackingReadCloser) Close() error {
	r.closed = true
	return nil
}

func TestInvalidSchemeProxyAndDNSTimeout(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	// Invalid-scheme proxy matching target host:port must not bypass IP pinning.
	ftpURL, err := url.Parse("ftp://user:synth-pass@" + srv.Listener.Addr().String()) // betterleaks:allow (synthetic credential)
	if err != nil {
		t.Fatal(err)
	}
	ftpClient := newTestHTTPClientWithProxy(t, api.Timeout, false, func(*http.Request) (*url.URL, error) {
		return ftpURL, nil
	})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/profile", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := ftpClient.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("invalid-scheme proxy bypassed IP pinning")
	} else if !strings.Contains(err.Error(), "non-public IP") {
		t.Fatalf("unexpected error for invalid-scheme proxy on loopback target: %v", err)
	}

	// Transport.RoundTrip rejects invalid-scheme proxies without leaking credentials and closes req.Body.
	tracked := &trackingReadCloser{Reader: strings.NewReader("{}")}
	badProxyReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.test/api/profile", tracked)
	if err != nil {
		t.Fatal(err)
	}
	tr := api.NewTransportWithProxy(api.Timeout, false, func(*http.Request) (*url.URL, error) {
		return ftpURL, nil
	})
	t.Cleanup(tr.CloseIdleConnections)
	if resp, err := tr.RoundTrip(badProxyReq); err == nil {
		_ = resp.Body.Close()
		t.Fatal("invalid proxy URL unexpectedly succeeded")
	} else if strings.Contains(err.Error(), "synth-pass") {
		t.Fatalf("proxy error leaked credential: %v", err)
	}
	if !tracked.closed {
		t.Fatal("Transport.RoundTrip did not close req.Body on proxy error")
	}

	// Direct dial (nil proxy) must never bypass IP pinning.
	noProxyClient := newTestHTTPClientWithProxy(t, api.Timeout, false, func(*http.Request) (*url.URL, error) {
		return nil, nil //nolint:nilnil // http.Transport.Proxy contract uses (nil, nil) for direct connections
	})
	if resp, err := noProxyClient.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("direct dial bypassed IP pinning")
	} else if !strings.Contains(err.Error(), "non-public IP") {
		t.Fatalf("unexpected error for direct dial: %v", err)
	}

	// Selected HTTP proxy is dialed even when allowLoopback is false.
	var proxied bool
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied = r.URL.Host == "example.test"
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(proxySrv.Close)
	parsedProxy, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxiedClient := newTestHTTPClientWithProxy(t, api.Timeout, false, http.ProxyURL(parsedProxy))
	extReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.test/api/profile", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := proxiedClient.Do(extReq)
	if err != nil {
		t.Fatalf("proxied request failed: %v", err)
	}
	_ = resp.Body.Close()
	if !proxied || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected proxy forwarding (proxied=%v status=%d)", proxied, resp.StatusCode)
	}

	// Expired context during hostname resolution preserves typed timeout error.
	expiredCtx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	client := api.NewClient("https://example.invalid/api/profile", api.Timeout, "7.0.0")
	t.Cleanup(client.Close)
	_, err = client.Download(expiredCtx, "https://example.invalid/api/profile", "application/json")
	apiErr, ok := errors.AsType[*errs.Error](err)
	if !ok || apiErr.Code != errs.CodeTimeout || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("DNS expired deadline got %v, want typed timeout", err)
	}
}
