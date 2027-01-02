// Package render formats terminal cards, ANSI styles, and bounded Markdown output.
package render

import (
	"fmt"
	"strings"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/errs"
)

// TaxonomyItem pairs a published taxonomy label with its matching link count for display.
type TaxonomyItem struct {
	Name  string
	Count int
}

func trimNewlines(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

func entry(lines ...string) string {
	return strings.ReplaceAll(strings.Join(lines, "\n"), "\r\n", "\n") + "\n\n"
}

func listing(blocks []string, empty string) string {
	if len(blocks) == 0 {
		return empty
	}
	return trimNewlines(strings.Join(blocks, ""))
}

func labelRow(label, value string, colored bool) string {
	return accent(fmt.Sprintf("%-11s", label), colored) + "  " + value
}

func footerLine(prefix, rawURL string, colored bool) string {
	if rawURL == "" {
		return prefix
	}
	return prefix + " · " + Link(rawURL, colored)
}

// Whoami renders the identity card with 11-char aligned labels and unwrapped links.
func Whoami(doc *api.Profile, opts Options) string {
	meta := doc.Metadata
	mission := "—"
	if len(doc.Experience) > 0 {
		featured := doc.Experience[0]
		mission = featured.Company + " — " + featured.Title
	}
	statusLines := make([]string, 0, len(doc.Services))
	for _, svc := range doc.Services {
		statusLines = append(statusLines, bold(svc.Title, opts.Color)+" — "+svc.Badge)
	}
	statusFirst := ""
	var statusRest []string
	if len(statusLines) > 0 {
		statusFirst = statusLines[0]
		statusRest = statusLines[1:]
	}
	var headlineLines []string
	if meta.HeadlinePrimary != "" {
		headlineLines = append(headlineLines, meta.HeadlinePrimary)
	}
	if meta.HeadlineSecondary != "" {
		headlineLines = append(headlineLines, meta.HeadlineSecondary)
	}
	headlineFirst := ""
	var headlineRest []string
	if len(headlineLines) > 0 {
		headlineFirst = headlineLines[0]
		headlineRest = headlineLines[1:]
	}
	pad := strings.Repeat(" ", 13)
	rows := make([]string, 0, 8+len(headlineRest)+len(statusRest)+len(meta.Socials))
	rows = append(rows,
		labelRow("Name", bold(fmt.Sprintf("%s (%s)", meta.Name, meta.AlternateName), opts.Color), opts.Color),
		labelRow("Role", meta.JobTitle, opts.Color),
		labelRow("Headline", headlineFirst, opts.Color),
	)
	for _, extra := range headlineRest {
		rows = append(rows, pad+extra)
	}
	rows = append(rows,
		labelRow("Location", meta.WorkLocation, opts.Color),
		labelRow("Experience", mission, opts.Color),
		labelRow("Status", statusFirst, opts.Color),
	)
	for _, extra := range statusRest {
		rows = append(rows, pad+extra)
	}
	rows = append(rows,
		labelRow("Contact", Link(meta.Email, opts.Color), opts.Color),
		labelRow("Website", Link(meta.SiteURL, opts.Color), opts.Color),
	)
	for _, social := range meta.Socials {
		rows = append(rows, labelRow(social.Name, Link(social.URL, opts.Color), opts.Color))
	}
	return strings.Join(rows, "\n")
}

// About renders biography paragraphs through the safe Markdown renderer within shared output and scan budgets.
func About(doc *api.Profile, opts Options) (string, error) {
	limit := effectiveMaxBytes(opts.MaxBytes)
	remaining := limit
	scanRemaining := limit
	blocks := make([]string, 0, len(doc.Biography))
	for _, p := range doc.Biography {
		rendered, err := renderMarkdownBudget(p, opts, remaining, &scanRemaining)
		if err != nil {
			return "", err
		}
		block := entry(rendered)
		if len(block) > remaining {
			return "", errs.Runtime(fmt.Sprintf("the rendered output exceeded %d bytes", limit))
		}
		remaining -= len(block)
		blocks = append(blocks, block)
	}
	return listing(blocks, "no biography published"), nil
}

// Skills renders core expertise cards.
func Skills(doc *api.Profile, opts Options) string {
	blocks := make([]string, 0, len(doc.Expertise))
	for _, card := range doc.Expertise {
		blocks = append(blocks, entry(bold(card.Title, opts.Color), card.Description))
	}
	return listing(blocks, "no expertise published")
}

// Experiences renders engagements in website order.
func Experiences(doc *api.Profile, opts Options) string {
	blocks := make([]string, 0, len(doc.Experience))
	for _, job := range doc.Experience {
		blocks = append(blocks, entry(
			accent(strings.ToUpper(job.Company), opts.Color),
			bold(job.Title, opts.Color),
			job.Description,
			strings.Join(job.Tags, "  "),
		))
	}
	return listing(blocks, "no experience published")
}

// Community renders ambassador and advisory roles.
func Community(doc *api.Profile, opts Options) string {
	blocks := make([]string, 0, len(doc.Leadership))
	for _, role := range doc.Leadership {
		blocks = append(blocks, entry(
			accent(role.Organization, opts.Color),
			bold(role.Role, opts.Color),
			role.Description,
			Link(role.URL, opts.Color),
		))
	}
	return listing(blocks, "no community role published")
}

// Certifications renders credentials, doctorate, and specializations.
func Certifications(doc *api.Profile, opts Options) string {
	var blocks []string
	for _, badge := range doc.Certifications {
		state := "past"
		if badge.Active {
			state = "active"
		}
		blocks = append(blocks, entry(
			accent(fmt.Sprintf("[%s] %s", state, badge.Title), opts.Color),
			badge.Issuer,
			Link(badge.URL, opts.Color),
		))
	}
	thesis := doc.Thesis
	blocks = append(blocks, entry(
		accent(thesis.Title, opts.Color),
		thesis.InstitutionDetails,
		Link(thesis.URL, opts.Color),
	))
	if len(doc.Specializations) > 0 {
		blocks = append(blocks, accent("SPECIALIZATIONS", opts.Color)+"\n\n")
	}
	for _, spec := range doc.Specializations {
		blocks = append(blocks, entry(
			bold(spec.Title, opts.Color),
			spec.IssuerDetails,
			Link(spec.URL, opts.Color),
		))
	}
	return trimNewlines(strings.Join(blocks, ""))
}

// Profile renders the identity card with a compact summary of published sections.
func Profile(doc *api.Profile, opts Options) string {
	summary := []string{
		fmt.Sprintf("%d biography paragraphs", len(doc.Biography)),
		fmt.Sprintf("%d expertise areas", len(doc.Expertise)),
		fmt.Sprintf("%d experiences", len(doc.Experience)),
		fmt.Sprintf("%d certifications", len(doc.Certifications)),
		fmt.Sprintf("%d specializations", len(doc.Specializations)),
		fmt.Sprintf("%d community roles", len(doc.Leadership)),
		fmt.Sprintf("%d papers", len(doc.Papers)),
		fmt.Sprintf("%d open-source projects", len(doc.OpenSource)),
		fmt.Sprintf("%d video series", len(doc.YoutubeSeries)),
		fmt.Sprintf("%d interactive sites", len(doc.SitePages)),
		fmt.Sprintf("%d articles", len(doc.Articles)),
		fmt.Sprintf("%d tags", len(doc.Tags)),
		fmt.Sprintf("%d services", len(doc.Services)),
	}
	return Whoami(doc, opts) + "\n\n" + accent("SECTIONS", opts.Color) + "\n" + strings.Join(summary, "\n") + "\n\n" + Dim("fmind profile --json prints the full document.", opts.Color)
}

// Projects renders open-source repositories and video series.
func Projects(doc *api.Profile, opts Options) string {
	var blocks []string
	for _, proj := range doc.OpenSource {
		lines := []string{
			bold(proj.Title, opts.Color),
			proj.Description,
			Link(proj.Href, opts.Color),
		}
		if proj.Repo != "" && proj.Repo != proj.Href {
			lines = append(lines, "  Code  "+Link(proj.Repo, opts.Color))
		}
		blocks = append(blocks, entry(lines...))
	}
	if len(doc.YoutubeSeries) > 0 {
		blocks = append(blocks, accent("VIDEO SERIES", opts.Color)+"\n\n")
	}
	for _, video := range doc.YoutubeSeries {
		blocks = append(blocks, entry(
			bold(video.Title, opts.Color),
			video.Description,
			Link(video.URL, opts.Color),
		))
	}
	return listing(blocks, "no project published")
}

// Articles renders article entries with shell-safe `fmind read` hints.
func Articles(posts []api.Article, footer, footerURL string, opts Options) string {
	if len(posts) == 0 {
		return "no article matches"
	}
	blocks := make([]string, 0, len(posts))
	for _, post := range posts {
		date := post.Date
		if runes := []rune(date); len(runes) > 10 {
			date = string(runes[:10])
		}
		head := accent(date, opts.Color) + fmt.Sprintf("  %d min  %s", post.ReadingMinutes, strings.Join(post.Tags, "  "))
		body := "fmind read " + bold(ShellArg(post.Slug, true), opts.Color)
		blocks = append(blocks, entry(head, bold(post.Title, opts.Color), body))
	}
	out := strings.Join(blocks, "")
	if footer != "" {
		return out + footerLine(footer, footerURL, opts.Color)
	}
	return trimNewlines(out)
}

// Tags renders published article tags using each tag's ArticleCount (defaulting to 0).
func Tags(tags []api.Tag, opts Options) string {
	blocks := make([]string, 0, len(tags))
	for _, tag := range tags {
		count := 0
		if tag.ArticleCount != nil {
			count = *tag.ArticleCount
		}
		suffix := "s"
		if count == 1 {
			suffix = ""
		}
		hint := fmt.Sprintf("%d article%s · fmind articles --tag %s", count, suffix, bold(ShellArg(tag.Name, false), opts.Color))
		blocks = append(blocks, entry(accent(tag.Name, opts.Color), tag.Description, hint))
	}
	return listing(blocks, "no tag published")
}

func formatNewsItemMeta(item api.NewsItem, colored bool) string {
	var parts []string
	if item.Medium != "" {
		parts = append(parts, accent("["+item.Medium+"]", colored))
	}
	if len(item.Categories) > 0 {
		parts = append(parts, strings.Join(item.Categories, "  "))
	}
	return strings.Join(parts, "  ")
}

// News renders daily news editions with curated links, optional metadata, and read hints.
func News(editions []api.NewsEdition, footer, footerURL string, opts Options) string {
	if len(editions) == 0 {
		return "no news edition matches"
	}
	var blocks []string
	for _, ed := range editions {
		head := []string{accent(ed.Title, opts.Color)}
		if ed.Description != "" {
			head = append(head, ed.Description)
		}
		head = append(head, Link(ed.URL, opts.Color))
		if ed.Slug != "" {
			head = append(head, "fmind news read "+bold(ShellArg(ed.Slug, true), opts.Color))
		}
		blocks = append(blocks, entry(head...))
		for _, item := range ed.Items {
			lines := []string{bold(item.Title, opts.Color)}
			if meta := formatNewsItemMeta(item, opts.Color); meta != "" {
				lines = append(lines, meta)
			}
			lines = append(lines, item.Description, Link(item.URL, opts.Color))
			blocks = append(blocks, entry(lines...))
		}
	}
	out := strings.Join(blocks, "")
	if footer != "" {
		return out + footerLine(footer, footerURL, opts.Color)
	}
	return trimNewlines(out)
}

// NewsTaxonomy renders published news categories or mediums with link counts and filter hints.
func NewsTaxonomy(flag, empty string, items []TaxonomyItem, opts Options) string {
	blocks := make([]string, 0, len(items))
	for _, item := range items {
		suffix := "s"
		if item.Count == 1 {
			suffix = ""
		}
		hint := fmt.Sprintf("%d link%s · fmind news %s %s", item.Count, suffix, flag, bold(ShellArg(item.Name, false), opts.Color))
		blocks = append(blocks, entry(accent(item.Name, opts.Color), hint))
	}
	return listing(blocks, empty)
}

// ArticleBody renders a published article's Markdown source.
func ArticleBody(markdown string, opts Options) (string, error) {
	return renderMarkdown(markdown, opts)
}

// Papers renders the doctorate and peer-reviewed publications.
func Papers(doc *api.Profile, opts Options) string {
	thesis := doc.Thesis
	thesisLines := make([]string, 0, 4+len(thesis.Links))
	thesisLines = append(thesisLines,
		bold(thesis.Title, opts.Color),
		thesis.InstitutionDetails,
		thesis.Description,
		Link(thesis.URL, opts.Color),
	)
	for _, l := range thesis.Links {
		thesisLines = append(thesisLines, fmt.Sprintf("  %s  %s", l.Label, Link(l.URL, opts.Color)))
	}
	parts := []string{entry(thesisLines...)}
	if len(doc.Papers) > 0 {
		parts = append(parts, accent("PUBLICATIONS", opts.Color)+"\n\n")
	}
	for _, paper := range doc.Papers {
		lines := []string{
			bold(paper.Title, opts.Color),
			paper.Venue,
			Link(paper.URL, opts.Color),
		}
		if paper.Code != "" {
			label := paper.CodeLabel
			if label == "" {
				label = "Code"
			}
			lines = append(lines, fmt.Sprintf("  %s  %s", label, Link(paper.Code, opts.Color)))
		}
		parts = append(parts, entry(lines...))
	}
	return trimNewlines(strings.Join(parts, ""))
}

// Sites renders interactive tools published alongside writing.
func Sites(doc *api.Profile, opts Options) string {
	blocks := make([]string, 0, len(doc.SitePages))
	for _, page := range doc.SitePages {
		blocks = append(blocks, entry(
			bold(page.Title, opts.Color),
			page.Description,
			"for "+page.Audience,
			Link(page.URL, opts.Color),
		))
	}
	return listing(blocks, "no interactive site published")
}

// Hire renders bookable services.
func Hire(doc *api.Profile, opts Options) string {
	blocks := make([]string, 0, len(doc.Services))
	for _, svc := range doc.Services {
		blocks = append(blocks, entry(
			bold(svc.Title, opts.Color),
			svc.Description,
			bold(svc.Badge, opts.Color),
			Link(svc.CTAURL, opts.Color),
		))
	}
	return listing(blocks, "no service published")
}
