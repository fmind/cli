package render_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fmind/cli/v5/internal/api"
	"github.com/fmind/cli/v5/internal/render"
)

func sampleProfile() *api.Profile {
	return &api.Profile{
		Metadata: api.Metadata{
			Name:              "Alex Example",
			AlternateName:     "Example",
			JobTitle:          "Software Architect",
			HeadlinePrimary:   "Example expertise",
			HeadlineSecondary: "Example credentials",
			WorkLocation:      "Example City",
			Email:             "alex@example.test",
			SiteURL:           "https://example.test",
			Socials:           []api.Social{{Name: "Code Host", URL: "https://code.example.test/alex"}},
		},
		Biography: []string{"A **bold** introduction."},
		Expertise: []api.Expertise{{Title: "Automation", Description: "agents"}},
		Experience: []api.Experience{
			{Company: "Current Company", Title: "Architect", Description: "current", Tags: []string{"AI/ML"}},
			{Company: "Past Company", Title: "Partner", Description: "past", Tags: []string{"Security"}},
		},
		Leadership:      []api.Leadership{{Organization: "Example Foundation", Role: "Ambassador", Description: "d", URL: "https://example.test/lead"}},
		Certifications:  []api.Certification{{Title: "Cloud Architect", Issuer: "Cloud Provider", Active: true, URL: "https://example.test/c"}},
		Specializations: []api.Specialization{{Title: "Containers", IssuerDetails: "Past", URL: "https://example.test/s"}},
		Thesis:          api.Thesis{Title: "Ground truth", InstitutionDetails: "Example U", Description: "d", URL: "https://example.test/t"},
		Papers:          []api.Paper{{Title: "Example Paper", Venue: "Conf", URL: "https://example.test/p", Code: "https://example.test/code", CodeLabel: "Code"}},
		Articles: []api.Article{
			{Title: "Newer", Slug: "newer", Date: "2024-08-16T00:00:00Z", Tags: []string{"Agent"}, ReadingMinutes: 9},
		},
		Tags:     []api.Tag{{Name: "Agent", Description: "d"}, {Name: "AI & ML", Description: "d"}},
		Services: []api.Service{{Title: "Mentoring", Description: "d", Badge: "open", CTAURL: "https://cal.example/x"}},
	}
}

func TestLinkOSC8Safety(t *testing.T) {
	t.Parallel()
	for _, u := range []string{"https://example.test/a", "http://127.0.0.1:8080/x", "mailto:alex@example.test"} {
		out := render.Link(u, true)
		if !strings.Contains(out, "\x1b]8;;"+u+"\x1b\\") {
			t.Errorf("Link(%q) missing OSC 8: %q", u, out)
		}
	}
	unsafe := []string{
		"javascript:alert(1)",
		"relative/path",
		"https://example.test/has space",
		"https://example.test/\x1b]8;;",
		"https://example.test/\x07bel",
		"https://example.test/\u202ebidi",
		"https://example.test/café",
	}
	for _, u := range unsafe {
		out := render.Link(u, true)
		if strings.HasPrefix(out, "\x1b]8;;") || !strings.Contains(out, "\x1b[4m") {
			t.Errorf("Link(%q) unsafe OSC 8 behavior: %q", u, out)
		}
	}
	if plain := render.Link("https://example.test/a", false); strings.Contains(plain, "\x1b") {
		t.Errorf("Link with color=false emitted ANSI: %q", plain)
	}
}

func TestShellArgQuoting(t *testing.T) {
	t.Parallel()
	if got := render.ShellArg("--draft", true); got != "-- --draft" {
		t.Errorf("got %q, want -- --draft", got)
	}
	if got := render.ShellArg("odd;slug", true); got != "'odd;slug'" {
		t.Errorf("got %q, want 'odd;slug'", got)
	}
	if got := render.ShellArg("Agent", false); got != "Agent" {
		t.Errorf("got %q, want Agent", got)
	}
	if got := render.ShellArg("AI & ML", false); got != "'AI & ML'" {
		t.Errorf("got %q, want 'AI & ML'", got)
	}
}

func TestMarkdownAndEntityControls(t *testing.T) {
	t.Parallel()
	doc := sampleProfile()
	about, err := render.About(doc, render.Options{Color: false, Width: 80})
	if err != nil || !strings.Contains(about, "A bold introduction.") || strings.Contains(about, "**") {
		t.Fatalf("About got (%q, %v)", about, err)
	}
	doc.Biography = nil
	if empty, err := render.About(doc, render.Options{}); err != nil || empty != "no biography published" {
		t.Fatalf("empty About got (%q, %v)", empty, err)
	}

	codeOut, err := render.ArticleBody("```python\ndef greet() -> str:\n    return 'hi'\n```\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(codeOut, "\x1b[34mdef\x1b[0m") || strings.Contains(codeOut, "\x1b[94m") {
		t.Fatalf("unexpected code ANSI slots: %q", codeOut)
	}

	for _, entity := range []string{"&#x202e;", "&#8238;", "&#x2066;", "&rlm;", "&lrm;"} {
		if _, err := render.ArticleBody("# Heading\n\nSafe "+entity+"spoof\n", render.Options{}); err == nil {
			t.Errorf("expected entity %s rejection in prose", entity)
		}
		lit, err := render.ArticleBody("```html\n"+entity+"\n```\n", render.Options{})
		if err != nil || !strings.Contains(lit, entity) || api.HasControlChars(lit) {
			t.Errorf("code block entity %s got (%q, %v)", entity, lit, err)
		}
	}
}

func TestFinalizeRejectsRawControls(t *testing.T) {
	t.Parallel()
	if _, err := render.Finalize("bad\u202etext"); err == nil {
		t.Fatal("Finalize accepted raw bidi control")
	}
	if _, err := render.Finalize("bad\x1b]52;c;x\x07"); err == nil {
		t.Fatal("Finalize accepted raw OSC 52")
	}
	out, err := render.Finalize("clean line   \nsecond\t ")
	if err != nil || out != "clean line\nsecond" {
		t.Fatalf("Finalize got (%q, %v)", out, err)
	}
}

func TestResolveColorPrecedence(t *testing.T) {
	var buf bytes.Buffer
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if !render.ResolveColor(&buf, nil) {
		t.Fatal("FORCE_COLOR=1 should enable color")
	}
	off := false
	if render.ResolveColor(&buf, &off) {
		t.Fatal("--no-color should override FORCE_COLOR")
	}
	t.Setenv("NO_COLOR", "1")
	if render.ResolveColor(&buf, nil) {
		t.Fatal("NO_COLOR=1 should override FORCE_COLOR")
	}
	on := true
	if !render.ResolveColor(&buf, &on) {
		t.Fatal("--color should override NO_COLOR")
	}
}

func TestWhoamiAndOptionalSections(t *testing.T) {
	t.Parallel()
	doc := sampleProfile()
	doc.Experience = nil
	doc.Services = nil
	id := render.Whoami(doc, render.Options{})
	if !strings.Contains(id, "Experience   —") {
		t.Fatalf("missing empty experience dash: %q", id)
	}
	doc.Specializations = nil
	if strings.Contains(render.Certifications(doc, render.Options{}), "SPECIALIZATIONS") {
		t.Fatal("empty specializations header shown")
	}
	doc.Papers = nil
	if strings.Contains(render.Papers(doc, render.Options{}), "PUBLICATIONS") {
		t.Fatal("empty publications header shown")
	}
}

func TestColoredMarkdownWordWrap(t *testing.T) {
	t.Parallel()
	const longURL = "https://example.test/very/long/path/that/must/not/wrap"
	src := "Intro **bold words spanning wrap** and `code` before " + longURL + " end."
	out, err := render.ArticleBody(src, render.Options{Color: true, Width: 28})
	if err != nil {
		t.Fatalf("ArticleBody error: %v", err)
	}
	if _, err := render.Finalize(out); err != nil {
		t.Fatalf("Finalize rejected wrapped ANSI output: %v", err)
	}
	lines := strings.Split(out, "\n")
	if len(lines) < 2 {
		t.Fatalf("expected wrapped multi-line output, got %d line(s): %q", len(lines), out)
	}
	sgrRe := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	urlLines := 0
	for i, line := range lines {
		plain := sgrRe.ReplaceAllString(line, "")
		if strings.Contains(plain, longURL) {
			urlLines++
		} else if w := utf8.RuneCountInString(plain); w > 28 {
			t.Errorf("line %d width %d > 28: %q", i, w, plain)
		}
		active := false
		for _, tok := range sgrRe.FindAllString(line, -1) {
			if tok == "\x1b[0m" {
				active = false
			} else {
				active = true
			}
		}
		if active {
			t.Errorf("line %d left ANSI SGR open: %q", i, line)
		}
	}
	if urlLines != 1 {
		t.Errorf("expected long URL intact on 1 line, found on %d lines:\n%s", urlLines, out)
	}
}

func TestArticlesDateRuneSafeSlicing(t *testing.T) {
	t.Parallel()
	posts := []api.Article{
		{
			Title:          "Multibyte Date",
			Slug:           "multibyte-date",
			Date:           "2024年08月16日 extra",
			Tags:           []string{"Agent"},
			ReadingMinutes: 5,
		},
	}
	out := render.Articles(posts, "", "", render.Options{Color: false, Width: 80})
	if !utf8.ValidString(out) {
		t.Fatalf("Articles produced invalid UTF-8: %q", out)
	}
	if !strings.Contains(out, "2024年08月16") || strings.Contains(out, "extra") {
		t.Fatalf("Articles sliced multibyte date unexpectedly: %q", out)
	}
}

func TestMarkdownListWrapRespectsWidth(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"- First bullet item containing enough words to require wrapping cleanly inside thirty two columns.",
		"  - Nested bullet item with several longish words to confirm inner indentation reduces wrap width.",
		"10. Ordered list item with a wider marker prefix that must still wrap within the terminal width.",
		"",
	}, "\n")
	sgrRe := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, colored := range []bool{false, true} {
		out, err := render.ArticleBody(src, render.Options{Color: colored, Width: 32})
		if err != nil {
			t.Fatalf("ArticleBody(color=%v) error: %v", colored, err)
		}
		for i, line := range strings.Split(out, "\n") {
			plain := sgrRe.ReplaceAllString(line, "")
			if w := utf8.RuneCountInString(plain); w > 32 {
				t.Errorf("color=%v line %d width %d > 32: %q", colored, i, w, plain)
			}
		}
	}
}
