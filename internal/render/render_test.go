package render_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/render"
	"github.com/fmind/cli/v9/internal/textguard"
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
	if !strings.Contains(codeOut, "  def greet() -> str:") || strings.Contains(codeOut, "\x1b[") {
		t.Fatalf("unexpected code block rendering: %q", codeOut)
	}

	for _, entity := range []string{"&#x202e;", "&#8238;", "&#x2066;", "&rlm;", "&lrm;"} {
		if _, err := render.ArticleBody("# Heading\n\nSafe "+entity+"spoof\n", render.Options{}); err == nil {
			t.Errorf("expected entity %s rejection in prose", entity)
		}
		lit, err := render.ArticleBody("```html\n"+entity+"\n```\n", render.Options{})
		if err != nil || !strings.Contains(lit, entity) || textguard.HasControlChars(lit) {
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
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if !render.ResolveColor(&buf, "auto", false) {
		t.Fatal("FORCE_COLOR=1 should enable color")
	}
	if render.ResolveColor(&buf, "auto", true) {
		t.Fatal("--no-color should override FORCE_COLOR")
	}
	if render.ResolveColor(&buf, "never", false) {
		t.Fatal("--color=never should override FORCE_COLOR")
	}
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "1")
	if !render.ResolveColor(&buf, "auto", false) {
		t.Fatal("CLICOLOR_FORCE=1 should enable color")
	}
	if render.ResolveColor(&buf, "auto", true) {
		t.Fatal("--no-color should override CLICOLOR_FORCE")
	}
	t.Setenv("CLICOLOR_FORCE", "0")
	if render.ResolveColor(&buf, "auto", false) {
		t.Fatal("CLICOLOR_FORCE=0 should not enable color")
	}
	t.Setenv("CLICOLOR", "0")
	if render.ResolveColor(&buf, "auto", false) {
		t.Fatal("CLICOLOR=0 should disable color")
	}
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("NO_COLOR", "1")
	if render.ResolveColor(&buf, "auto", false) {
		t.Fatal("NO_COLOR=1 should override CLICOLOR_FORCE")
	}
	t.Setenv("FORCE_COLOR", "1")
	if render.ResolveColor(&buf, "auto", false) {
		t.Fatal("NO_COLOR=1 should override FORCE_COLOR")
	}
	if !render.ResolveColor(&buf, "always", false) {
		t.Fatal("--color=always should override NO_COLOR")
	}
	if render.ResolveColor(&buf, "always", true) {
		t.Fatal("--no-color should beat --color=always")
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
			active = tok != "\x1b[m" && tok != "\x1b[0m"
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

func TestMarkdownItalicNestedCodeAndBlockquoteList(t *testing.T) {
	t.Parallel()

	emOut, err := render.ArticleBody("Use *italic* words.\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody italic error: %v", err)
	}
	if !strings.Contains(emOut, "\x1b[3mitalic\x1b[0m") {
		t.Fatalf("expected ANSI italic in %q", emOut)
	}
	if _, err := render.Finalize(emOut); err != nil {
		t.Fatalf("Finalize italic: %v", err)
	}

	nestedOut, err := render.ArticleBody("**bold `code` after**\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody nested bold+code error: %v", err)
	}
	wantNested := "\x1b[1mbold \x1b[34mcode\x1b[0m\x1b[1m after\x1b[0m"
	if nestedOut != wantNested {
		t.Fatalf("nested bold+code = %q, want %q", nestedOut, wantNested)
	}
	if _, err := render.Finalize(nestedOut); err != nil {
		t.Fatalf("Finalize nested bold+code: %v", err)
	}

	bqList := "> - First paragraph.\n>\n>   Second paragraph.\n"
	bqOut, err := render.ArticleBody(bqList, render.Options{Color: false, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody blockquote list error: %v", err)
	}
	wantBQ := "│ • First paragraph.\n│\n│   Second paragraph."
	if bqOut != wantBQ {
		t.Fatalf("blockquote list = %q, want %q", bqOut, wantBQ)
	}
}

func TestAllSectionRenderersAndEmptyStates(t *testing.T) {
	t.Parallel()
	doc := sampleProfile()
	doc.Thesis.Links = []api.ThesisLink{{Label: "Slides", URL: "https://example.test/slides"}}
	doc.OpenSource = []api.OpenSourceProject{
		{Title: "Tool", Description: "desc", Href: "https://example.test/tool", Repo: "https://github.com/example/tool"},
	}
	doc.YoutubeSeries = []api.YoutubeSeries{{Title: "Series", Description: "videos", URL: "https://example.test/yt"}}
	doc.SitePages = []api.SitePage{{Title: "Calc", Description: "calc", Audience: "architects", URL: "https://example.test/calc"}}

	opts := render.Options{Color: true, Width: 80}
	if out := render.Skills(doc, opts); !strings.Contains(out, "Automation") {
		t.Fatalf("Skills = %q", out)
	}
	if out := render.Experiences(doc, opts); !strings.Contains(out, "CURRENT COMPANY") || !strings.Contains(out, "AI/ML") {
		t.Fatalf("Experiences = %q", out)
	}
	if out := render.Community(doc, opts); !strings.Contains(out, "Example Foundation") {
		t.Fatalf("Community = %q", out)
	}
	if out := render.Profile(doc, opts); !strings.Contains(out, "SECTIONS") || !strings.Contains(out, "1 articles") || !strings.Contains(out, "fmind profile --json") {
		t.Fatalf("Profile = %q", out)
	}
	if out := render.Projects(doc, opts); !strings.Contains(out, "VIDEO SERIES") || !strings.Contains(out, "Code") {
		t.Fatalf("Projects = %q", out)
	}
	tags := []api.Tag{
		{Name: "Agent", Description: "d", ArticleCount: new(1)},
		{Name: "AI & ML", Description: "d"},
	}
	if out := render.Tags(tags, opts); !strings.Contains(out, "1 article ") || !strings.Contains(out, "0 articles") || !strings.Contains(out, "'AI & ML'") {
		t.Fatalf("Tags = %q", out)
	}
	if out := render.Papers(doc, opts); !strings.Contains(out, "PUBLICATIONS") || !strings.Contains(out, "Slides") || !strings.Contains(out, "https://example.test/code") {
		t.Fatalf("Papers = %q", out)
	}
	if out := render.Sites(doc, opts); !strings.Contains(out, "for architects") {
		t.Fatalf("Sites = %q", out)
	}
	if out := render.Hire(doc, opts); !strings.Contains(out, "Mentoring") || !strings.Contains(out, "https://cal.example/x") {
		t.Fatalf("Hire = %q", out)
	}
	if out := render.Articles(doc.Articles, "1 published", "https://example.test/articles/", opts); !strings.Contains(out, "1 published") || !strings.Contains(out, "https://example.test/articles/") {
		t.Fatalf("Articles with footer = %q", out)
	}
	if out := render.Articles(nil, "", "", opts); out != "no article matches" {
		t.Fatalf("empty Articles = %q", out)
	}
	editions := []api.NewsEdition{
		{
			Slug:        "2024-08-16",
			Title:       "August 16, 2024",
			Description: "Daily briefing.",
			URL:         "https://example.test/news/2024-08-16/",
			Items:       []api.NewsItem{{Title: "Agents", Description: "Release.", URL: "https://agents.example/a", Medium: "article", Categories: []string{"agents", "security"}}},
		},
	}
	if out := render.News(editions, "1 shown", "https://example.test/news/", opts); !strings.Contains(out, "August 16, 2024") || !strings.Contains(out, "Daily briefing.") || !strings.Contains(out, "fmind news read") || !strings.Contains(out, "[article]") || !strings.Contains(out, "agents  security") || !strings.Contains(out, "1 shown") {
		t.Fatalf("News = %q", out)
	}
	if out := render.News(editions, "", "", render.Options{}); strings.HasSuffix(out, "\n") {
		t.Fatalf("News without footer should trim trailing newline: %q", out)
	}
	if out := render.News(nil, "", "", opts); out != "no news edition matches" {
		t.Fatalf("empty News = %q", out)
	}
	taxOut := render.NewsTaxonomy("--category", "no category published", []render.TaxonomyItem{
		{Name: "agents", Count: 1},
		{Name: "security", Count: 3},
	}, opts)
	if !strings.Contains(taxOut, "1 link ") || !strings.Contains(taxOut, "3 links") || !strings.Contains(taxOut, "fmind news --category") {
		t.Fatalf("NewsTaxonomy = %q", taxOut)
	}
	if out := render.NewsTaxonomy("--category", "no category published", nil, opts); out != "no category published" {
		t.Fatalf("empty NewsTaxonomy = %q", out)
	}

	empty := &api.Profile{}
	if out := render.Skills(empty, opts); out != "no expertise published" {
		t.Fatalf("empty Skills = %q", out)
	}
	if out := render.Projects(empty, opts); out != "no project published" {
		t.Fatalf("empty Projects = %q", out)
	}
	if got := render.Dim("hint", true); got != "\x1b[2mhint\x1b[0m" {
		t.Fatalf("Dim(true) = %q", got)
	}
	if got := render.Dim("hint", false); got != "hint" {
		t.Fatalf("Dim(false) = %q", got)
	}
	if got := render.ShellArg("", false); got != "''" {
		t.Fatalf("ShellArg empty = %q", got)
	}
	if got := render.ShellArg("it's", false); got != `'it'"'"'s'` {
		t.Fatalf("ShellArg single quote = %q", got)
	}
}

func TestMarkdownBlocksTablesAndEntityChecks(t *testing.T) {
	t.Parallel()
	md := strings.Join([]string{
		"# Title",
		"",
		"### Subheading",
		"",
		"Link [Docs](https://example.test/docs), auto <https://example.test/auto>, image ![Alt](https://example.test/img.png), hard break  ",
		"next line.",
		"",
		"| Name | Value |",
		"| --- | --- |",
		"| Go | 1.27 |",
		"",
		"---",
		"",
		"    indented code line",
		"",
		"<div>plain html block</div>",
		"",
	}, "\n")
	out, err := render.ArticleBody(md, render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody rich markdown error: %v", err)
	}
	for _, want := range []string{"Title", "### Subheading", "Docs (https://example.test/docs)", "https://example.test/auto", "Alt", "Name | Value", "Go | 1.27", "──────────", "indented code line", "<div>plain html block</div>"} {
		if !strings.Contains(out, want) {
			t.Errorf("rich markdown missing %q:\n%s", want, out)
		}
	}
	if _, err := render.Finalize(out); err != nil {
		t.Fatalf("Finalize rich markdown: %v", err)
	}

	for _, bad := range []string{
		"[bad](https://example.test/&#x202e;)",
		"![bad](https://example.test/&#x202e;)",
		"<div>&#x202e;</div>",
		"inline <span>&#x202e;</span> html",
	} {
		if _, err := render.ArticleBody(bad+"\n", render.Options{}); err == nil {
			t.Errorf("ArticleBody accepted entity control in %q", bad)
		}
	}
}

func TestTerminalWidthAndNonFileTTY(t *testing.T) {
	var buf bytes.Buffer
	if render.IsTTY(&buf) {
		t.Fatal("bytes.Buffer must not report TTY")
	}
	t.Setenv("COLUMNS", "100")
	if got := render.TerminalWidth(&buf); got != 100 {
		t.Fatalf("TerminalWidth(COLUMNS=100) = %d, want 100", got)
	}
	t.Setenv("COLUMNS", "invalid")
	if got := render.TerminalWidth(&buf); got != 80 {
		t.Fatalf("TerminalWidth(invalid) = %d, want 80", got)
	}
}

func TestCRLFHardBreakGFMAndDepthGuard(t *testing.T) {
	t.Parallel()

	crlfMD := "# Title\r\n\r\n<div>footer</div>\r\n"
	out, err := render.ArticleBody(crlfMD, render.Options{Color: false, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody CRLF error: %v", err)
	}
	if _, err := render.Finalize(out); err != nil {
		t.Fatalf("Finalize CRLF error: %v", err)
	}

	doc := sampleProfile()
	doc.Biography = []string{"Line one\r\nLine two\r\n"}
	about, err := render.About(doc, render.Options{Color: false, Width: 80})
	if err != nil {
		t.Fatalf("About CRLF error: %v", err)
	}
	if _, err := render.Finalize(about); err != nil {
		t.Fatalf("Finalize About CRLF error: %v", err)
	}

	hardBreakBold := "> **bold line one  \n> bold line two**\n"
	hbOut, err := render.ArticleBody(hardBreakBold, render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody hard break bold error: %v", err)
	}
	sgrRe := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	hbLines := strings.Split(hbOut, "\n")
	if len(hbLines) != 2 || !strings.Contains(hbLines[1], "│ \x1b[1mbold line two\x1b[0m") {
		t.Fatalf("hard break line 2 did not reopen bold after gutter: %q", hbOut)
	}
	for i, line := range hbLines {
		active := false
		for _, tok := range sgrRe.FindAllString(line, -1) {
			active = tok != "\x1b[m" && tok != "\x1b[0m"
		}
		if active {
			t.Errorf("hard break line %d left ANSI SGR open: %q", i, line)
		}
	}

	nestedBold, err := render.ArticleBody("****nested****\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody nested bold error: %v", err)
	}
	if strings.Contains(nestedBold, "\x1b[1m\x1b[1m") {
		t.Fatalf("nested bold emitted duplicate SGR: %q", nestedBold)
	}

	gfm := "- [x] Done task\n- [ ] Open task\n\n~~Old~~ new.\n"
	plainGFM, err := render.ArticleBody(gfm, render.Options{Color: false, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody GFM plain error: %v", err)
	}
	for _, want := range []string{"[x] Done task", "[ ] Open task", "~~Old~~"} {
		if !strings.Contains(plainGFM, want) {
			t.Errorf("plain GFM missing %q:\n%s", want, plainGFM)
		}
	}
	colorGFM, err := render.ArticleBody(gfm, render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("ArticleBody GFM color error: %v", err)
	}
	if !strings.Contains(colorGFM, "\x1b[9mOld\x1b[0m") {
		t.Errorf("color GFM missing strikethrough ANSI:\n%s", colorGFM)
	}

	deep := strings.Repeat("> ", api.MaxDepth+5) + "deep\n"
	if _, err := render.ArticleBody(deep, render.Options{Color: false, Width: 80}); err == nil || !strings.Contains(err.Error(), "nested over") {
		t.Fatalf("deep Markdown got err=%v, want nested over error", err)
	}

	// Regression: preceding code spans must never underflow the AST depth counter.
	codeThenDeep := strings.Repeat("`x` ", 40) + "\n\n" + deep
	if _, err := render.ArticleBody(codeThenDeep, render.Options{Color: false, Width: 80}); err == nil || !strings.Contains(err.Error(), "nested over") {
		t.Fatalf("code spans + deep Markdown bypassed depth guard: err=%v", err)
	}
}

func TestMarkdownControlAndBudgetHardening(t *testing.T) {
	t.Parallel()

	// Raw terminal controls must fail closed everywhere, including code spans, code blocks, autolinks, and \r\r\n.
	rawBad := []string{
		"`\x1b]52;c;bad\x07`",
		"    \x1b]52;c;bad\x07\n",
		"```\n\x1b]52;c;bad\x07\n```\n",
		"<https://example.test/\u202e>",
		"line\r\r\nnext",
		"# A&#13;&#10;B\n",
		"body &#13; text\n",
	}
	for _, colored := range []bool{false, true} {
		for _, src := range rawBad {
			if out, err := render.ArticleBody(src, render.Options{Color: colored, Width: 80}); err == nil {
				t.Errorf("ArticleBody(color=%v, %q) succeeded with %q, want control-char rejection", colored, src, out)
			}
		}
	}

	// Link-reference amplification must fail closed at Options.MaxBytes inside checkASTControls.
	smallOpts := render.Options{Width: 80, MaxBytes: 4096}
	refDef := "[a]: https://example.test/" + strings.Repeat("x", 256) + "\n\n"
	bomb := refDef + strings.Repeat("[a] ", 20)
	if _, err := render.ArticleBody(bomb, smallOpts); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("link-ref amplification bomb got err=%v, want exceeded error", err)
	}

	// render.About must enforce one cumulative MaxBytes budget across biography paragraphs.
	para := strings.Repeat("a", 1024)
	bio := make([]string, 5)
	for i := range bio {
		bio[i] = para
	}
	if _, err := render.About(&api.Profile{Biography: bio}, smallOpts); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("About cumulative budget got err=%v, want exceeded error", err)
	}

	// render.About must also share the AST scan budget across paragraphs holding unrendered image destinations.
	imgPara := "[a]: https://example.test/" + strings.Repeat("x", 256) + "\n\n" + strings.Repeat("![a]", 10)
	imgBio := []string{imgPara, imgPara}
	if _, err := render.About(&api.Profile{Biography: imgBio}, smallOpts); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("About cumulative AST scan budget got err=%v, want exceeded error", err)
	}
}

func TestColoredHeadingAndTableHeaderNestedStyles(t *testing.T) {
	t.Parallel()

	h1Out, err := render.ArticleBody("# Using `fmind` in CI\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("H1 error: %v", err)
	}
	wantH1 := "\x1b[1;34mUsing \x1b[34mfmind\x1b[0m\x1b[1;34m in CI\x1b[0m"
	if h1Out != wantH1 {
		t.Fatalf("H1 = %q, want %q", h1Out, wantH1)
	}
	if _, err := render.Finalize(h1Out); err != nil {
		t.Fatalf("Finalize H1: %v", err)
	}

	h3Out, err := render.ArticleBody("### Running *local* checks\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("H3 error: %v", err)
	}
	wantH3 := "\x1b[1m### Running \x1b[3mlocal\x1b[0m\x1b[1m checks\x1b[0m"
	if h3Out != wantH3 {
		t.Fatalf("H3 = %q, want %q", h3Out, wantH3)
	}
	if _, err := render.Finalize(h3Out); err != nil {
		t.Fatalf("Finalize H3: %v", err)
	}

	tblOut, err := render.ArticleBody("| Flag | `--json` | Notes |\n| --- | --- | --- |\n| a | b | c |\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("table error: %v", err)
	}
	headerLine, _, _ := strings.Cut(tblOut, "\n")
	wantHeader := "\x1b[1mFlag | \x1b[34m--json\x1b[0m\x1b[1m | Notes\x1b[0m"
	if headerLine != wantHeader {
		t.Fatalf("table header = %q, want %q", headerLine, wantHeader)
	}
	if _, err := render.Finalize(tblOut); err != nil {
		t.Fatalf("Finalize table: %v", err)
	}

	setextOut, err := render.ArticleBody("> Line 1  \n> Line 2\n> ===\n", render.Options{Color: true, Width: 80})
	if err != nil {
		t.Fatalf("setext blockquote error: %v", err)
	}
	setextLines := strings.Split(setextOut, "\n")
	if len(setextLines) != 2 {
		t.Fatalf("setext lines = %d (%q), want 2", len(setextLines), setextOut)
	}
	sgrRe := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for i, line := range setextLines {
		if !strings.HasPrefix(line, "│ ") {
			t.Errorf("setext line %d missing blockquote prefix: %q", i, line)
		}
		active := false
		for _, tok := range sgrRe.FindAllString(line, -1) {
			active = tok != "\x1b[m" && tok != "\x1b[0m"
		}
		if active {
			t.Errorf("setext line %d left ANSI SGR open: %q", i, line)
		}
	}
	if setextLines[0] != "│ \x1b[1;34mLine 1\x1b[0m" || setextLines[1] != "│ \x1b[1;34mLine 2\x1b[0m" {
		t.Fatalf("setext lines = %q, want reopened accent on both lines", setextLines)
	}
	if _, err := render.Finalize(setextOut); err != nil {
		t.Fatalf("Finalize setext: %v", err)
	}

	// Regression: headings must restore tempBytes so >50% headings do not trigger false overflow.
	for _, colored := range []bool{false, true} {
		longHeading := "# " + strings.Repeat("a", 2500) + "\n\nbody\n"
		out, err := render.ArticleBody(longHeading, render.Options{Color: colored, Width: 80, MaxBytes: 4096})
		if err != nil || !strings.Contains(out, "body") {
			t.Fatalf("long heading (color=%v) got (%d bytes, err=%v), want body rendered", colored, len(out), err)
		}
	}
}

func TestMarkdownDeepNestingStress(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		src  string
	}{
		{"deep blockquotes", strings.Repeat("> ", 20000) + "leaf\n"},
		{"deep emphasis", strings.Repeat("*", 20000) + "leaf" + strings.Repeat("*", 20000) + "\n"},
		{"deep links", strings.Repeat("[", 20000) + "leaf" + strings.Repeat("](https://example.test)", 20000) + "\n"},
		{"deep nested lists", func() string {
			var b strings.Builder
			for i := range 200 {
				b.WriteString(strings.Repeat("  ", i))
				b.WriteString("- item\n")
			}
			return b.String()
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, err := render.ArticleBody(tc.src, render.Options{Color: false, Width: 80})
			if err == nil && len(out) > api.MaxBytes {
				t.Fatalf("%s exceeded MaxBytes: %d", tc.name, len(out))
			}
			if tc.name == "deep blockquotes" || tc.name == "deep nested lists" {
				if err == nil || !strings.Contains(err.Error(), "nested over") {
					t.Fatalf("%s got err=%v, want nested over error", tc.name, err)
				}
			}
		})
	}
}

func FuzzArticleBody(f *testing.F) {
	for _, seed := range []struct {
		src   string
		width int
	}{
		{"# Heading\n\nSome **bold** and *italic* with `code`.\n", 80},
		{"> Quoted **line one  \n> line two**\n", 32},
		{"```go\nfunc main() { return }\n```\n", 60},
		{"[docs](https://example.test/docs) and <https://example.test/auto>\n", 40},
		{"- [x] Done\n- [ ] ~~Old~~ new\n", 28},
		{"| A | B |\n| --- | --- |\n| 1 | 2 |\n", 40},
		{"# A&#13;&#10;B\n", 80},
		{"body &#x202e; &rlm; &amp; end\n", 80},
		{"`\x1b]52;c;bad\x07`", 80},
		{"line\r\r\nnext", 80},
	} {
		f.Add(seed.src, seed.width)
	}
	f.Fuzz(func(t *testing.T, src string, width int) {
		width = 10 + (width%111+111)%111
		plain1, err1 := render.ArticleBody(src, render.Options{Color: false, Width: width})
		plain2, err2 := render.ArticleBody(src, render.Options{Color: false, Width: width})
		if (err1 != nil) != (err2 != nil) || plain1 != plain2 {
			t.Fatalf("plain Markdown not deterministic: err=(%v,%v)", err1, err2)
		}
		if err1 == nil {
			if len(plain1) > api.MaxBytes {
				t.Fatalf("plain Markdown exceeded MaxBytes: %d", len(plain1))
			}
			if strings.ContainsRune(plain1, '\x1b') {
				t.Fatalf("plain Markdown leaked ESC sequence: %q", plain1)
			}
			if textguard.HasControlChars(plain1) {
				t.Fatalf("plain Markdown leaked control char: %q", plain1)
			}
		}

		colored, errC := render.ArticleBody(src, render.Options{Color: true, Width: width})
		if errC == nil {
			if len(colored) > api.MaxBytes {
				t.Fatalf("colored Markdown exceeded MaxBytes: %d", len(colored))
			}
			if _, err := render.Finalize(colored); err != nil {
				t.Fatalf("colored Markdown failed Finalize: %v (%q)", err, colored)
			}
		}
	})
}
