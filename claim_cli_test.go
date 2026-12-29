package fmind_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/fmind/go-claims"
)

var modCLI = claims.Module{
	Slug:        "cli",
	Title:       "CLI",
	Description: "Identity card, offline version, live origin fetching, JSON piping, and terminal color control.",
}

func TestClaimCLIIdentity(t *testing.T) {
	t.Parallel()
	modCLI.Test(t, claims.Spec{
		ID:          "CLI-IDENTITY",
		Title:       "Bare invocation renders the identity card and omits hints in JSON mode",
		Description: "Running fmind without a subcommand renders the whoami card with the featured role and a fmind --help footer, while bare fmind --json emits compact single-line JSON without the footer.",
		Tags:        []string{"cli"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)
		var expLen int
		var lineCount int

		c.Step("Run bare fmind --color=never and check identity, featured role, and help hint", func() {
			bare := runCLI(c, site.profileURL(), nil, "--color=never")
			if bare.code != 0 || bare.stderr != "" {
				c.Fatalf("bare got code=%d stderr=%q", bare.code, bare.stderr)
			}
			if !strings.Contains(bare.stdout, "Alex Example") || !strings.Contains(bare.stdout, "Current Company") || strings.Contains(bare.stdout, "Past Company") {
				c.Fatalf("unexpected whoami output:\n%s", bare.stdout)
			}
			if !strings.HasSuffix(strings.TrimSpace(bare.stdout), "fmind --help lists every command.") {
				c.Fatalf("missing help footer:\n%s", bare.stdout)
			}
		})

		c.Step("Run bare fmind --json and confirm single-line JSON with no help hint", func() {
			bareJSON := runCLI(c, site.profileURL(), nil, "--json")
			if bareJSON.code != 0 || bareJSON.stderr != "" {
				c.Fatalf("bare --json got code=%d stderr=%q", bareJSON.code, bareJSON.stderr)
			}
			lines := strings.Split(strings.TrimSuffix(bareJSON.stdout, "\n"), "\n")
			lineCount = len(lines)
			if lineCount != 1 || strings.Contains(bareJSON.stdout, "fmind --help") {
				c.Fatalf("unexpected bare --json output:\n%s", bareJSON.stdout)
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(bareJSON.stdout), &payload); err != nil {
				c.Fatalf("invalid json: %v", err)
			}
			meta, _ := payload["metadata"].(map[string]any)
			exp, _ := payload["experience"].([]any)
			expLen = len(exp)
			if meta["name"] != "Alex Example" || expLen != 1 {
				c.Fatalf("unexpected payload: %+v", payload)
			}
		})

		c.Record("whoami_featured_experiences", expLen)
		c.Record("bare_json_output_lines", lineCount)
	})
}

func TestClaimCLIVersion(t *testing.T) {
	t.Parallel()
	modCLI.Test(t, claims.Spec{
		ID:          "CLI-VERSION",
		Title:       "Version output works offline without contacting the origin",
		Description: "Passing --version or -V prints the fmind version and exits cleanly without reading FMIND_PROFILE_URL.",
		Tags:        []string{"cli"},
	}, func(c *claims.C) {
		for _, flag := range []string{"--version", "-V"} {
			ver := runCLI(c, closedProfileURL(c), nil, flag)
			if ver.code != 0 || ver.stderr != "" || !strings.HasPrefix(strings.TrimSpace(ver.stdout), "fmind ") {
				c.Fatalf("%s got code=%d out=%q err=%q", flag, ver.code, ver.stdout, ver.stderr)
			}
		}
		c.Record("version_exit_code", 0)
		c.Record("requires_network", false)
	})
}

func TestClaimCLILive(t *testing.T) {
	t.Parallel()
	modCLI.Test(t, claims.Spec{
		ID:          "CLI-LIVE",
		Title:       "Commands fetch live origin data with no local cache",
		Description: "Changes to /api/profile, /api/news, and article Markdown at FMIND_PROFILE_URL appear immediately on the next command with no refresh flag.",
		Tags:        []string{"cli"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("Mutate /api/profile and verify fmind experiences updates immediately", func() {
			before := runCLI(c, site.profileURL(), nil, "--no-color", "experiences")
			if before.code != 0 || before.stderr != "" || !strings.Contains(before.stdout, "CURRENT COMPANY") {
				c.Fatalf("before experiences: %+v", before)
			}
			unlock := site.lock()
			expList, _ := site.profile["experience"].([]any)
			first, _ := expList[0].(map[string]any)
			first["company"] = "Updated Company"
			unlock()

			after := runCLI(c, site.profileURL(), nil, "--no-color", "experiences")
			if after.code != 0 || after.stderr != "" || !strings.Contains(after.stdout, "UPDATED COMPANY") || strings.Contains(after.stdout, "CURRENT COMPANY") {
				c.Fatalf("after experiences: %+v", after)
			}
		})

		c.Step("Mutate /api/news and verify fmind news updates immediately", func() {
			before := runCLI(c, site.profileURL(), nil, "--no-color", "news")
			if before.code != 0 || before.stderr != "" || !strings.Contains(before.stdout, "Agents") {
				c.Fatalf("before news: %+v", before)
			}
			unlock := site.lock()
			edList, _ := site.news["editions"].([]any)
			firstEd, _ := edList[0].(map[string]any)
			items, _ := firstEd["items"].([]any)
			firstItem, _ := items[0].(map[string]any)
			firstItem["title"] = "Fresh Agents"
			unlock()

			after := runCLI(c, site.profileURL(), nil, "--no-color", "news")
			if after.code != 0 || after.stderr != "" || !strings.Contains(after.stdout, "Fresh Agents") || strings.Contains(after.stdout, "\nAgents\n") {
				c.Fatalf("after news: %+v", after)
			}
		})

		c.Step("Mutate /articles/newer.md and verify fmind read updates immediately", func() {
			before := runCLI(c, site.profileURL(), nil, "read", "newer", "--raw")
			if before.code != 0 || before.stderr != "" || !strings.Contains(before.stdout, "The body of the article.") {
				c.Fatalf("before read: %+v", before)
			}
			unlock := site.lock()
			site.articles["newer"] = "# Newer\n\nUpdated article body.\n"
			unlock()

			after := runCLI(c, site.profileURL(), nil, "read", "newer", "--raw")
			if after.code != 0 || after.stderr != "" || !strings.Contains(after.stdout, "Updated article body.") || strings.Contains(after.stdout, "The body of the article.") {
				c.Fatalf("after read: %+v", after)
			}
		})

		c.Record("uses_local_cache", false)
		c.Record("live_endpoints", []string{"/api/profile", "/api/news", "/articles/<slug>.md"})
	})
}

func TestClaimCLIJSON(t *testing.T) {
	t.Parallel()
	modCLI.Test(t, claims.Spec{
		ID:          "CLI-JSON",
		Title:       "Piped JSON output is compact, preserves extra fields, and overrides raw mode",
		Description: "--json works before or after subcommands, preserves unknown upstream fields, overrides read --raw, and never emits ANSI escape sequences even when color is forced.",
		Tags:        []string{"cli", "json"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)
		unlock := site.lock()
		meta, _ := site.profile["metadata"].(map[string]any)
		meta["future_field"] = "v2-extra"
		unlock()

		var lines int
		c.Step("Emit compact single-line JSON before the subcommand under FORCE_COLOR=1 with pass-through fields", func() {
			res := runCLI(c, site.profileURL(), map[string]string{"FORCE_COLOR": "1", "TERM": "xterm-256color"}, "--json", "whoami")
			if res.code != 0 || res.stderr != "" || strings.Contains(res.stdout, "\x1b") {
				c.Fatalf("whoami --json got %+v", res)
			}
			lines = len(strings.Split(strings.TrimSuffix(res.stdout, "\n"), "\n"))
			if lines != 1 {
				c.Fatalf("expected 1 line, got %d:\n%s", lines, res.stdout)
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(res.stdout), &payload); err != nil {
				c.Fatalf("invalid json: %v", err)
			}
			m, _ := payload["metadata"].(map[string]any)
			if m["future_field"] != "v2-extra" {
				c.Fatalf("pass-through field lost: %+v", m)
			}
		})

		c.Step("Emit compact single-line JSON after read --raw under --color=always", func() {
			res := runCLI(c, site.profileURL(), nil, "--color=always", "read", "newer", "--raw", "--json")
			if res.code != 0 || res.stderr != "" || strings.Contains(res.stdout, "\x1b") {
				c.Fatalf("read --raw --json got %+v", res)
			}
			if len(strings.Split(strings.TrimSuffix(res.stdout, "\n"), "\n")) != 1 {
				c.Fatalf("expected 1 line:\n%s", res.stdout)
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(res.stdout), &payload); err != nil {
				c.Fatalf("invalid json: %v", err)
			}
			md, _ := payload["markdown"].(string)
			if payload["slug"] != "newer" || !strings.HasPrefix(md, "# Newer") {
				c.Fatalf("unexpected payload: %+v", payload)
			}
		})

		c.Record("piped_json_lines", lines)
		c.Record("ansi_escapes_in_json", false)
		c.Record("json_overrides_raw_flag", true)
	})
}

func TestClaimCLIColor(t *testing.T) {
	t.Parallel()
	modCLI.Test(t, claims.Spec{
		ID:          "CLI-COLOR",
		Title:       "Color suppression strips all ANSI escapes even when color is forced",
		Description: "Passing --no-color or setting NO_COLOR disables all terminal escape sequences even when FORCE_COLOR=1 is set.",
		Tags:        []string{"cli"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("Confirm FORCE_COLOR=1 emits ANSI escapes without suppression", func() {
			res := runCLI(c, site.profileURL(), map[string]string{"FORCE_COLOR": "1", "TERM": "xterm-256color"}, "whoami")
			if res.code != 0 || res.stderr != "" || !strings.Contains(res.stdout, "Alex Example") || !strings.Contains(res.stdout, "\x1b[") {
				c.Fatalf("forced color got %+v", res)
			}
		})

		c.Step("Confirm --no-color, --color=never, and NO_COLOR=1 strip all escapes while preserving content", func() {
			flagOff := runCLI(c, site.profileURL(), map[string]string{"FORCE_COLOR": "1", "TERM": "xterm-256color"}, "--no-color", "whoami")
			if flagOff.code != 0 || flagOff.stderr != "" || !strings.Contains(flagOff.stdout, "Alex Example") || strings.Contains(flagOff.stdout, "\x1b") {
				c.Fatalf("--no-color got %+v", flagOff)
			}
			flagAfter := runCLI(c, site.profileURL(), map[string]string{"FORCE_COLOR": "1", "TERM": "xterm-256color"}, "whoami", "--color=never")
			if flagAfter.code != 0 || flagAfter.stderr != "" || !strings.Contains(flagAfter.stdout, "Alex Example") || strings.Contains(flagAfter.stdout, "\x1b") {
				c.Fatalf("whoami --color=never got %+v", flagAfter)
			}
			envOff := runCLI(c, site.profileURL(), map[string]string{"FORCE_COLOR": "1", "NO_COLOR": "1", "TERM": "xterm-256color"}, "whoami")
			if envOff.code != 0 || envOff.stderr != "" || !strings.Contains(envOff.stdout, "Alex Example") || strings.Contains(envOff.stdout, "\x1b") {
				c.Fatalf("NO_COLOR=1 got %+v", envOff)
			}
			alwaysOn := runCLI(c, site.profileURL(), map[string]string{"NO_COLOR": "1"}, "--color=always", "whoami")
			if alwaysOn.code != 0 || alwaysOn.stderr != "" || !strings.Contains(alwaysOn.stdout, "\x1b[") {
				c.Fatalf("--color=always under NO_COLOR=1 got %+v", alwaysOn)
			}
		})

		c.Record("force_color_emits_ansi", true)
		c.Record("suppressed_color_emits_ansi", false)
	})
}
