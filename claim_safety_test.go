package fmind_test

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"github.com/fmind/go-claims"
)

var modSafety = claims.Module{
	Slug:        "safety",
	Title:       "Safety",
	Description: "Untrusted-origin validation, bounded exchanges, redirect boundaries, terminal guards, and clean exits.",
}

func TestClaimSafeUsage(t *testing.T) {
	t.Parallel()
	modSafety.Test(t, claims.Spec{
		ID:          "SAFE-USAGE",
		Title:       "Invalid CLI usage fails offline without writing to stdout",
		Description: "Out-of-range --limit values, empty read slugs, and unknown subcommands exit with code 2, empty stdout, and a helpful stderr diagnostic without contacting the origin.",
		Tags:        []string{"cli", "security"},
	}, func(c *claims.C) {
		cases := []struct {
			name   string
			args   []string
			expect string
		}{
			{"articles --limit 0", []string{"articles", "--limit", "0"}, "--limit"},
			{"articles --limit 201", []string{"articles", "--limit", "201"}, "--limit"},
			{"read <empty>", []string{"read", ""}, "slug must not be empty"},
			{"unknown-command", []string{"unknown-command"}, "unknown command"},
			{"invalid --color", []string{"--color=bogus", "whoami"}, "invalid --color"},
			{"invalid --timeout", []string{"--timeout=0s", "whoami"}, "--timeout"},
		}
		for _, tc := range cases {
			c.Case(claims.Case{Name: tc.name, Params: claims.Params{"invocation": tc.name}}, func(sub *claims.C) {
				res := runCLI(sub, closedProfileURL(sub), nil, tc.args...)
				if res.code != 2 || res.stdout != "" || !strings.Contains(res.stderr, tc.expect) {
					sub.Fatalf("%s got %+v", tc.name, res)
				}
			})
		}
	})
}

func TestClaimSafeProfileURL(t *testing.T) {
	t.Parallel()
	modSafety.Test(t, claims.Spec{
		ID:          "SAFE-PROFILE-URL",
		Title:       "Invalid or credentialed origin URLs fail offline without leaking secrets",
		Description: "Non-HTTP schemes and --profile-url / FMIND_PROFILE_URL values containing userinfo fail closed with exit code 2, empty stdout, and a single sanitized fmind: stderr line.",
		Tags:        []string{"cli", "security"},
	}, func(c *claims.C) {
		cases := []struct {
			name string
			url  string
		}{
			{"invalid-scheme", "file:///etc/passwd"},
			{"credentialed", "http://user:synth-pass@127.0.0.1/api/profile"}, // betterleaks:allow (synthetic credential)
		}
		for _, tc := range cases {
			c.Case(claims.Case{Name: tc.name, Params: claims.Params{"case": tc.name}}, func(sub *claims.C) {
				bndCLI.Verify(sub,
					claims.Reject("invalid or credentialed origin URL exits 2 without leaking credentials", func() {
						res := runCLI(sub, tc.url, nil, "--no-color", "whoami")
						if res.code != 2 || res.stdout != "" || !strings.HasPrefix(res.stderr, "fmind: ") || !strings.Contains(res.stderr, "valid http(s) URL") || strings.Contains(res.stderr, "synth-pass") || len(strings.Split(strings.TrimSuffix(res.stderr, "\n"), "\n")) != 1 {
							sub.Fatalf("%s got %+v", tc.name, res)
						}
					}),
				)
			})
		}
	})
}

func TestClaimSafeOrigin(t *testing.T) {
	t.Parallel()
	modSafety.Test(t, claims.Spec{
		ID:          "SAFE-ORIGIN",
		Title:       "Upstream origin failures report clean errors without tracebacks",
		Description: "HTTP errors, malformed JSON, missing required fields, HTML served instead of Markdown, and unreachable origins exit with code 1, empty stdout, and a single fmind: stderr line.",
		Requires:    []string{"SAFE-PROFILE-URL"},
		Tags:        []string{"cli", "security"},
	}, func(c *claims.C) {
		cases := []struct {
			name   string
			expect string
		}{
			{"http-500", "HTTP 500"},
			{"malformed-json", "did not return JSON"},
			{"missing-fields", "invalid portfolio document"},
			{"html-article", "did not return Markdown"},
			{"unreachable", "could not read"},
		}
		for _, tc := range cases {
			c.Case(claims.Case{Name: tc.name, Params: claims.Params{"case": tc.name}}, func(sub *claims.C) {
				site := newSiteFixture(sub)
				targetURL := site.profileURL()
				args := []string{"--no-color", "whoami"}
				unlock := site.lock()
				switch tc.name {
				case "http-500":
					site.statusOverrides["/api/profile"] = 500
				case "malformed-json":
					site.rawOverrides["/api/profile"] = []byte("{not valid json")
				case "missing-fields":
					site.rawOverrides["/api/profile"] = []byte(`{"metadata": {}}`)
				case "html-article":
					site.rawOverrides["/articles/newer.md"] = []byte("<!doctype html><p>404</p>")
					args = []string{"--no-color", "read", "newer"}
				case "unreachable":
					targetURL = closedProfileURL(sub)
				}
				unlock()

				res := runCLI(sub, targetURL, nil, args...)
				if res.code != 1 || res.stdout != "" || !strings.HasPrefix(res.stderr, "fmind: ") || !strings.Contains(res.stderr, tc.expect) || len(strings.Split(strings.TrimSuffix(res.stderr, "\n"), "\n")) != 1 {
					sub.Fatalf("%s got %+v", tc.name, res)
				}
			})
		}
	})
}

func TestClaimSafeBounds(t *testing.T) {
	t.Parallel()
	modSafety.Test(t, claims.Spec{
		ID:          "SAFE-BOUNDS",
		Title:       "Oversized responses and deep JSON fail closed",
		Description: "Responses exceeding the response byte ceiling or JSON nesting limit fail closed with exit code 1, empty stdout, and a single-line stderr error (fmind: in text mode or a JSON error envelope under --json).",
		Requires:    []string{"SAFE-ORIGIN"},
		Tags:        []string{"cli", "security"},
	}, func(c *claims.C) {
		const maxBytes = 8 * 1024 * 1024
		const maxDepth = 32
		site := newSiteFixture(c)

		var rejectedCode int
		c.Step("Reject a response whose Content-Length exceeds the byte ceiling", func() {
			unlock := site.lock()
			site.contentLengthOverrides["/api/profile"] = maxBytes + 1
			unlock()
			res := runCLI(c, site.profileURL(), nil, "--no-color", "whoami")
			rejectedCode = res.code
			if res.code != 1 || res.stdout != "" || !strings.HasPrefix(res.stderr, "fmind: ") || !strings.Contains(res.stderr, fmt.Sprintf("more than %d bytes", maxBytes)) || len(strings.Split(strings.TrimSuffix(res.stderr, "\n"), "\n")) != 1 {
				c.Fatalf("oversized got %+v", res)
			}
			unlock = site.lock()
			delete(site.contentLengthOverrides, "/api/profile")
			unlock()
		})

		c.Step("Accept JSON at the maximum nesting depth and reject one level deeper with a JSON error envelope", func() {
			var okNested any = []any{1}
			for range maxDepth - 3 {
				okNested = []any{okNested}
			}
			unlock := site.lock()
			meta, _ := site.profile["metadata"].(map[string]any)
			meta["future_nested"] = okNested
			unlock()

			within := runCLI(c, site.profileURL(), nil, "--json", "whoami")
			if within.code != 0 || within.stderr != "" {
				c.Fatalf("depth 32 got %+v", within)
			}

			unlock = site.lock()
			meta, _ = site.profile["metadata"].(map[string]any)
			meta["future_nested"] = []any{okNested}
			unlock()

			tooDeep := runCLI(c, site.profileURL(), nil, "--json", "whoami")
			var env struct {
				ErrorCode string `json:"error_code"`
				Message   string `json:"message"`
			}
			if err := json.Unmarshal([]byte(tooDeep.stderr), &env); err != nil {
				c.Fatalf("depth 33 stderr not JSON envelope: %v (%+v)", err, tooDeep)
			}
			if tooDeep.code != 1 || tooDeep.stdout != "" || env.ErrorCode != "runtime_error" || !strings.Contains(env.Message, fmt.Sprintf("nested over %d levels", maxDepth)) || len(strings.Split(strings.TrimSuffix(tooDeep.stderr, "\n"), "\n")) != 1 {
				c.Fatalf("depth 33 got %+v (env=%+v)", tooDeep, env)
			}
		})

		c.Record("max_response_bytes", maxBytes)
		c.Record("max_json_nesting_depth", maxDepth)
		c.Record("rejected_exit_code", rejectedCode)
	})
}

func TestClaimSafeRedirect(t *testing.T) {
	t.Parallel()
	modSafety.Test(t, claims.Spec{
		ID:          "SAFE-REDIRECT",
		Title:       "HTTP redirects follow safe hops and block unsafe targets",
		Description: "Safe same-origin redirects succeed up to the hop cap, while excess hops, ftp://, file://, and credentialed redirect targets fail closed with one stderr line and no leaked userinfo.",
		Requires:    []string{"SAFE-PROFILE-URL"},
		Tags:        []string{"security"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("Follow a safe same-origin redirect chain at the maximum hop limit", func() {
			unlock := site.lock()
			site.redirects["/hop/0"] = "/hop/1"
			site.redirects["/hop/1"] = "/hop/2"
			site.redirects["/hop/2"] = "/api/profile"
			unlock()
			ok := runCLI(c, site.baseURL+"/hop/0", nil, "--no-color", "whoami")
			if ok.code != 0 || ok.stderr != "" || !strings.Contains(ok.stdout, "Alex Example") {
				c.Fatalf("3-hop got %+v", ok)
			}
		})

		var rejectedCode int
		bndOrigin.Verify(c,
			claims.Reject("blocks excess redirect hops, non-HTTP schemes, cross-origin, and credentialed redirects", func() {
				unlock := site.lock()
				site.redirects["/over/0"] = "/over/1"
				site.redirects["/over/1"] = "/over/2"
				site.redirects["/over/2"] = "/over/3"
				site.redirects["/over/3"] = "/api/profile"
				unlock()
				tooMany := runCLI(c, site.baseURL+"/over/0", nil, "--no-color", "whoami")
				rejectedCode = tooMany.code
				if tooMany.code != 1 || tooMany.stdout != "" || !strings.HasPrefix(tooMany.stderr, "fmind: ") || !strings.Contains(tooMany.stderr, "HTTP 302") || len(strings.Split(strings.TrimSuffix(tooMany.stderr, "\n"), "\n")) != 1 {
					c.Fatalf("4-hop got %+v", tooMany)
				}

				unlock = site.lock()
				site.redirects["/bad-ftp"] = "ftp://127.0.0.1/api/profile"
				site.redirects["/bad-file"] = "file:///etc/passwd"
				site.redirects["/bad-origin"] = "https://other.example/api/profile"
				credPrefix := "http://user:synth-pass@" // betterleaks:allow (synthetic credential)
				site.redirects["/bad-cred"] = strings.Replace(site.baseURL, "http://", credPrefix, 1) + "/api/profile"
				unlock()

				for _, path := range []string{"/bad-ftp", "/bad-file", "/bad-origin", "/bad-cred"} {
					res := runCLI(c, site.baseURL+path, nil, "--no-color", "whoami")
					if res.code != 1 || res.stdout != "" || !strings.HasPrefix(res.stderr, "fmind: ") || !strings.Contains(res.stderr, "unsafe URL") || strings.Contains(res.stderr, "synth-pass") || len(strings.Split(strings.TrimSuffix(res.stderr, "\n"), "\n")) != 1 {
						c.Fatalf("%s got %+v", path, res)
					}
				}
			}),
		)

		c.Record("max_redirect_hops", 3)
		c.Record("rejected_exit_code", rejectedCode)
	})
}

func TestClaimSafeTerminal(t *testing.T) {
	t.Parallel()
	modSafety.Test(t, claims.Spec{
		ID:          "SAFE-TERMINAL",
		Title:       "Terminal control sequences are rejected in prose and escaped in JSON and errors",
		Description: "Control characters fail closed in validated profile fields and fetched Markdown, while unvalidated --json fields and echoed CLI error messages escape C0, C1, DEL, and bidi codes.",
		Tags:        []string{"cli", "json", "security"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("Escape C0, C1 CSI, DEL, and bidi controls in unvalidated pass-through --json fields", func() {
			dirty := "safe\x1b[31m\u009b2J\x7f\u202e"
			unlock := site.lock()
			meta, _ := site.profile["metadata"].(map[string]any)
			meta["future_field"] = dirty
			unlock()

			res := runCLI(c, site.profileURL(), nil, "--json", "whoami")
			if res.code != 0 || res.stderr != "" || len(strings.Split(strings.TrimSuffix(res.stdout, "\n"), "\n")) != 1 {
				c.Fatalf("json controls got %+v", res)
			}
			for _, ctrl := range []string{"\x1b", "\u009b", "\x7f", "\u202e"} {
				if strings.Contains(res.stdout, ctrl) {
					c.Fatalf("raw control %q leaked into JSON: %q", ctrl, res.stdout)
				}
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(res.stdout), &payload); err != nil {
				c.Fatalf("invalid json: %v", err)
			}
			m, _ := payload["metadata"].(map[string]any)
			if m["future_field"] != dirty {
				c.Fatalf("round-trip mismatch: got %q want %q", m["future_field"], dirty)
			}
		})

		c.Step("Reject control sequences in validated profile fields and fetched article Markdown", func() {
			unlock := site.lock()
			meta, _ := site.profile["metadata"].(map[string]any)
			origName := meta["name"]
			meta["name"] = "Alex\x1b]52;c;bad\x07"
			unlock()

			prof := runCLI(c, site.profileURL(), nil, "--no-color", "whoami")
			if prof.code != 1 || prof.stdout != "" || !strings.HasPrefix(prof.stderr, "fmind: ") || !strings.Contains(prof.stderr, "terminal control characters") || strings.ContainsAny(prof.stderr, "\x1b\x07") {
				c.Fatalf("profile ctrl got %+v", prof)
			}

			unlock = site.lock()
			meta, _ = site.profile["metadata"].(map[string]any)
			meta["name"] = origName
			site.articles["newer"] = "# Newer\n\nBody with \x1b]52;c;bad\x07 control.\n"
			unlock()

			art := runCLI(c, site.profileURL(), nil, "--no-color", "read", "newer")
			if art.code != 1 || art.stdout != "" || !strings.HasPrefix(art.stderr, "fmind: ") || !strings.Contains(art.stderr, "terminal control characters") || strings.ContainsAny(art.stderr, "\x1b\x07") {
				c.Fatalf("article ctrl got %+v", art)
			}

			unlock = site.lock()
			site.articles["newer"] = "# Newer\n\nBody with &#x202e; entity control.\n"
			unlock()

			ent := runCLI(c, site.profileURL(), nil, "--no-color", "read", "newer")
			if ent.code != 1 || ent.stdout != "" || !strings.HasPrefix(ent.stderr, "fmind: ") || !strings.Contains(ent.stderr, "terminal control characters") || strings.Contains(ent.stderr, "\u202e") {
				c.Fatalf("entity bidi got %+v", ent)
			}
		})

		c.Step("Escape raw control sequences when untrusted CLI input is echoed in stderr errors", func() {
			echoed := runCLI(c, site.profileURL(), nil, "read", "bad\x1b]52;c;bad\x07\u009b2J\x7f\u202e")
			if echoed.code != 1 || echoed.stdout != "" || !strings.HasPrefix(echoed.stderr, "fmind: ") || len(strings.Split(strings.TrimSuffix(echoed.stderr, "\n"), "\n")) != 1 {
				c.Fatalf("echoed ctrl got %+v", echoed)
			}
			for _, ctrl := range []string{"\x1b", "\x07", "\u009b", "\x7f", "\u202e"} {
				if strings.Contains(echoed.stderr, ctrl) {
					c.Fatalf("raw control %q leaked into stderr: %q", ctrl, echoed.stderr)
				}
			}
		})
	})
}
