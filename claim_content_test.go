package fmind_test

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/fmind/go-claims"
)

var modContent = claims.Module{
	Slug:        "content",
	Title:       "Content",
	Description: "Default list limits, article search and reading, daily news filtering, and clean refusals.",
}

func TestClaimContentLimits(t *testing.T) {
	t.Parallel()
	modContent.Test(t, claims.Spec{
		ID:          "CONTENT-LIMITS",
		Title:       "List commands apply bounded defaults and accept explicit limits",
		Description: "The articles and news commands return bounded default slices and accept explicit --limit values between the minimum and maximum bounds.",
		Tags:        []string{"cli", "content", "json"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)
		unlock := site.lock()
		artList, _ := site.profile["articles"].([]any)
		baseArt, _ := artList[0].(map[string]any)
		newArts := make([]any, 12)
		for i := range 12 {
			a := maps.Clone(baseArt)
			a["slug"] = fmt.Sprintf("post-%02d", i)
			a["title"] = fmt.Sprintf("Agent Post %02d", i)
			a["date"] = fmt.Sprintf("2024-08-%02dT00:00:00Z", i+1)
			newArts[i] = a
		}
		site.profile["articles"] = newArts

		edList, _ := site.news["editions"].([]any)
		baseEd, _ := edList[0].(map[string]any)
		eds := make([]any, 12)
		for i := range 12 {
			e := maps.Clone(baseEd)
			e["slug"] = fmt.Sprintf("2024-08-%02d", i+1)
			e["date"] = fmt.Sprintf("2024-08-%02d", i+1)
			e["title"] = fmt.Sprintf("August %d, 2024", i+1)
			eds[i] = e
		}
		site.news["editions"] = eds
		unlock()

		var articlesDefault, searchDefault, newsDefault, newsSearchDefault int
		c.Step("Verify default JSON object counts and metadata for articles and news", func() {
			decodeFieldLen := func(field string, args ...string) (shown, total int, truncated bool) {
				res := runCLI(c, site.profileURL(), nil, args...)
				if res.code != 0 || res.stderr != "" {
					c.Fatalf("%v got %+v", args, res)
				}
				var obj map[string]any
				if err := json.Unmarshal([]byte(res.stdout), &obj); err != nil {
					c.Fatalf("%v invalid json object: %v", args, err)
				}
				arr, _ := obj[field].([]any)
				tot, _ := obj["total"].(float64)
				trunc, _ := obj["truncated"].(bool)
				return len(arr), int(tot), trunc
			}
			var total int
			var trunc bool
			articlesDefault, total, trunc = decodeFieldLen("articles", "articles", "--json")
			if articlesDefault != 6 || total != 12 || !trunc {
				c.Fatalf("articles defaults got shown=%d total=%d truncated=%v", articlesDefault, total, trunc)
			}
			searchDefault, total, trunc = decodeFieldLen("articles", "articles", "-q", "agent", "--json")
			if searchDefault != 10 || total != 12 || !trunc {
				c.Fatalf("filtered articles defaults got shown=%d total=%d truncated=%v", searchDefault, total, trunc)
			}
			newsDefault, total, trunc = decodeFieldLen("editions", "news", "--json")
			if newsDefault != 1 || total != 12 || !trunc {
				c.Fatalf("news defaults got shown=%d total=%d truncated=%v", newsDefault, total, trunc)
			}
			newsSearchDefault, total, trunc = decodeFieldLen("editions", "news", "-q", "agent", "--json")
			if newsSearchDefault != 10 || total != 12 || !trunc {
				c.Fatalf("news search defaults got shown=%d total=%d truncated=%v", newsSearchDefault, total, trunc)
			}
		})

		c.Step("Verify explicit --limit minimum and maximum boundary values succeed", func() {
			low := runCLI(c, site.profileURL(), nil, "articles", "--limit", "1", "--json")
			high := runCLI(c, site.profileURL(), nil, "articles", "--limit", "200", "--json")
			if low.code != 0 || high.code != 0 {
				c.Fatalf("bounds failed low=%+v high=%+v", low, high)
			}
			var lowObj, highObj struct {
				Articles  []any `json:"articles"`
				Total     int   `json:"total"`
				Truncated bool  `json:"truncated"`
			}
			_ = json.Unmarshal([]byte(low.stdout), &lowObj)
			_ = json.Unmarshal([]byte(high.stdout), &highObj)
			if len(lowObj.Articles) != 1 || !lowObj.Truncated || len(highObj.Articles) != 12 || highObj.Truncated {
				c.Fatalf("bounds got low=%+v high=%+v", lowObj, highObj)
			}
		})

		c.Record("articles_default_limit", articlesDefault)
		c.Record("articles_filtered_default_limit", searchDefault)
		c.Record("news_default_editions", newsDefault)
		c.Record("news_search_default_editions", newsSearchDefault)
		c.Record("limit_flag_min", 1)
		c.Record("limit_flag_max", 200)
	})
}

func TestClaimContentSearch(t *testing.T) {
	t.Parallel()
	modContent.Test(t, claims.Spec{
		ID:          "CONTENT-SEARCH",
		Title:       "Article search matches terms and tags case-insensitively and rejects unknown tags",
		Description: "fmind articles tags prints articles --tag hints, fmind articles filters by -q/--query terms and case-insensitive --tag, and an unknown --tag fails closed listing published tags.",
		Tags:        []string{"cli", "content"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("List published tags and filter articles by -q terms plus case-insensitive --tag", func() {
			tagsOut := runCLI(c, site.profileURL(), nil, "--no-color", "articles", "tags")
			if tagsOut.code != 0 || tagsOut.stderr != "" || !strings.Contains(tagsOut.stdout, "fmind articles --tag LLM") {
				c.Fatalf("articles tags got %+v", tagsOut)
			}
			found := runCLI(c, site.profileURL(), nil, "--no-color", "articles", "-q", "older llm", "--tag", "llm")
			if found.code != 0 || found.stderr != "" || !strings.Contains(found.stdout, "Older") || strings.Contains(found.stdout, "Newer") {
				c.Fatalf("articles filter got %+v", found)
			}
		})

		var badCode int
		c.Step("Reject an unknown --tag with a one-line stderr error listing valid tags", func() {
			bad := runCLI(c, site.profileURL(), nil, "--no-color", "articles", "--tag", "UnknownTag")
			badCode = bad.code
			if bad.code != 1 || bad.stdout != "" || !strings.HasPrefix(bad.stderr, "fmind: ") || !strings.Contains(bad.stderr, "unknown tag 'UnknownTag'") || !strings.Contains(bad.stderr, "Agent, LLM") || len(strings.Split(strings.TrimSuffix(bad.stderr, "\n"), "\n")) != 1 {
				c.Fatalf("unknown tag got %+v", bad)
			}
		})

		c.Record("unknown_tag_exit_code", badCode)
	})
}

func TestClaimContentRead(t *testing.T) {
	t.Parallel()
	modContent.Test(t, claims.Spec{
		ID:          "CONTENT-READ",
		Title:       "Article reading resolves unique partial slugs and fails cleanly on misses",
		Description: "fmind read renders terminal prose or emits raw Markdown via --raw, suggests a shell-safe fmind articles command on misses, and truncates long ambiguous slug lists.",
		Tags:        []string{"cli", "content"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("Read a unique partial slug via read and articles read in rendered and --raw Markdown modes", func() {
			rendered := runCLI(c, site.profileURL(), nil, "--no-color", "read", "new")
			if rendered.code != 0 || rendered.stderr != "" || !strings.Contains(rendered.stdout, "The body of the article.") {
				c.Fatalf("rendered read got %+v", rendered)
			}
			namespaced := runCLI(c, site.profileURL(), nil, "--no-color", "articles", "read", "new")
			if namespaced.code != 0 || namespaced.stderr != "" || namespaced.stdout != rendered.stdout {
				c.Fatalf("articles read got %+v", namespaced)
			}
			raw := runCLI(c, site.profileURL(), nil, "read", "new", "--raw")
			if raw.code != 0 || raw.stderr != "" || !strings.HasPrefix(raw.stdout, "# Newer") || !strings.Contains(raw.stdout, "The body of the article.") {
				c.Fatalf("raw read got %+v", raw)
			}
		})

		var missCode int
		c.Step("Refuse a missing dash-prefixed slug with a flag-safe fmind articles -q hint", func() {
			miss := runCLI(c, site.profileURL(), nil, "read", "--", "--draft")
			missCode = miss.code
			if miss.code != 1 || miss.stdout != "" || !strings.HasPrefix(miss.stderr, "fmind: ") || !strings.Contains(miss.stderr, "fmind articles -q=--draft") || len(strings.Split(strings.TrimSuffix(miss.stderr, "\n"), "\n")) != 1 {
				c.Fatalf("miss got %+v", miss)
			}
		})

		c.Step("Refuse an ambiguous partial slug and truncate the candidate list", func() {
			unlock := site.lock()
			artList, _ := site.profile["articles"].([]any)
			baseArt, _ := artList[0].(map[string]any)
			dups := make([]any, 12)
			for i := range 12 {
				a := maps.Clone(baseArt)
				a["slug"] = fmt.Sprintf("newer-%02d", i)
				dups[i] = a
			}
			site.profile["articles"] = dups
			unlock()

			amb := runCLI(c, site.profileURL(), nil, "read", "newer")
			if amb.code != 1 || amb.stdout != "" || !strings.HasPrefix(amb.stderr, "fmind: ") || !strings.Contains(amb.stderr, "matches 12 articles") || !strings.Contains(amb.stderr, "(+2 more)") || len(strings.Split(strings.TrimSuffix(amb.stderr, "\n"), "\n")) != 1 {
				c.Fatalf("ambiguous got %+v", amb)
			}
		})

		c.Record("ambiguous_slug_max_listed", 10)
		c.Record("missing_slug_exit_code", missCode)
	})
}

func TestClaimContentNews(t *testing.T) {
	t.Parallel()
	modContent.Test(t, claims.Spec{
		ID:          "CONTENT-NEWS",
		Title:       "Daily news shows the latest edition, lists taxonomies, filters dynamically, and opens Markdown editions",
		Description: "fmind news returns only the newest edition when unfiltered, lists published categories and mediums, filters by -q/--query, --category, and --medium (rejecting unknown taxonomy values), reads edition Markdown via news read, and exits cleanly when nothing matches.",
		Tags:        []string{"cli", "content"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("Show only the latest edition when called without filters", func() {
			latest := runCLI(c, site.profileURL(), nil, "--no-color", "news")
			if latest.code != 0 || latest.stderr != "" || !strings.Contains(latest.stdout, "August 16, 2024") || strings.Contains(latest.stdout, "Summit") || strings.Contains(latest.stdout, "July 1, 2024") {
				c.Fatalf("latest news got %+v", latest)
			}
		})

		c.Step("List published news categories and mediums with filter hints", func() {
			cats := runCLI(c, site.profileURL(), nil, "--no-color", "news", "categories")
			if cats.code != 0 || cats.stderr != "" || !strings.Contains(cats.stdout, "fmind news --category agents") {
				c.Fatalf("news categories got %+v", cats)
			}
			meds := runCLI(c, site.profileURL(), nil, "--no-color", "news", "mediums")
			if meds.code != 0 || meds.stderr != "" || !strings.Contains(meds.stdout, "fmind news --medium article") {
				c.Fatalf("news mediums got %+v", meds)
			}
		})

		c.Step("Search older editions with -q terms and keep only matching links", func() {
			filtered := runCLI(c, site.profileURL(), nil, "--no-color", "news", "-q", "supply chain")
			if filtered.code != 0 || filtered.stderr != "" || !strings.Contains(filtered.stdout, "July 1, 2024") || !strings.Contains(filtered.stdout, "Security") || strings.Contains(filtered.stdout, "Agents") {
				c.Fatalf("filtered news got %+v", filtered)
			}
		})

		c.Step("Filter editions by category and medium and refuse unknown taxonomy values", func() {
			catOut := runCLI(c, site.profileURL(), nil, "--no-color", "news", "--category", "security", "--medium", "article")
			if catOut.code != 0 || catOut.stderr != "" || !strings.Contains(catOut.stdout, "Security") || !strings.Contains(catOut.stdout, "Agents") || strings.Contains(catOut.stdout, "Python") {
				c.Fatalf("category/medium filter got %+v", catOut)
			}
			badCat := runCLI(c, site.profileURL(), nil, "news", "--category", "unknown", "--json")
			if badCat.code != 1 || badCat.stdout != "" || !strings.Contains(badCat.stderr, `"error_code":"not_found"`) {
				c.Fatalf("unknown category got %+v", badCat)
			}
		})

		c.Step("Read one edition's Markdown in rendered, raw, and JSON modes", func() {
			rendered := runCLI(c, site.profileURL(), nil, "--no-color", "news", "read", "2024-08-16")
			if rendered.code != 0 || rendered.stderr != "" || !strings.Contains(rendered.stdout, "Digest body for August 16.") {
				c.Fatalf("news read rendered got %+v", rendered)
			}
			raw := runCLI(c, site.profileURL(), nil, "news", "read", "2024-08-16", "--raw")
			if raw.code != 0 || raw.stderr != "" || !strings.HasPrefix(raw.stdout, "# News: August 16, 2024") {
				c.Fatalf("news read --raw got %+v", raw)
			}
			asJSON := runCLI(c, site.profileURL(), nil, "news", "read", "2024-08-16", "--json")
			if asJSON.code != 0 || asJSON.stderr != "" {
				c.Fatalf("news read --json got %+v", asJSON)
			}
			var obj map[string]any
			if err := json.Unmarshal([]byte(asJSON.stdout), &obj); err != nil || obj["slug"] != "2024-08-16" {
				c.Fatalf("news read --json invalid: %v (%s)", err, asJSON.stdout)
			}
		})

		var emptyCode int
		c.Step("Exit cleanly with an empty-match notice when no news edition matches", func() {
			empty := runCLI(c, site.profileURL(), nil, "--no-color", "news", "-q", "nonexistent-topic")
			emptyCode = empty.code
			if empty.code != 0 || empty.stderr != "" || empty.stdout != "no news edition matches\n" {
				c.Fatalf("empty news got %+v", empty)
			}
		})

		c.Record("news_default_editions", 1)
		c.Record("empty_search_exit_code", emptyCode)
	})
}
