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
		Description: "The articles, projects, and news commands return bounded default slices and accept explicit --limit values between the minimum and maximum bounds.",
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

		ossList, _ := site.profile["open_source"].([]any)
		baseRepo, _ := ossList[0].(map[string]any)
		ytList, _ := site.profile["youtube_series"].([]any)
		baseSeries, _ := ytList[0].(map[string]any)
		repos := make([]any, 8)
		series := make([]any, 8)
		for i := range 8 {
			r := maps.Clone(baseRepo)
			r["title"] = fmt.Sprintf("repo-%d", i)
			repos[i] = r
			s := maps.Clone(baseSeries)
			s["title"] = fmt.Sprintf("series-%d", i)
			series[i] = s
		}
		site.profile["open_source"] = repos
		site.profile["youtube_series"] = series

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

		var articlesDefault, searchDefault, projDefault, newsDefault, newsSearchDefault int
		c.Step("Verify default JSON object counts and metadata for articles, projects, and news", func() {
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
			searchDefault, total, trunc = decodeFieldLen("articles", "articles", "agent", "--json")
			if searchDefault != 10 || total != 12 || !trunc {
				c.Fatalf("filtered articles defaults got shown=%d total=%d truncated=%v", searchDefault, total, trunc)
			}
			newsDefault, total, trunc = decodeFieldLen("editions", "news", "--json")
			if newsDefault != 1 || total != 12 || !trunc {
				c.Fatalf("news defaults got shown=%d total=%d truncated=%v", newsDefault, total, trunc)
			}
			newsSearchDefault, total, trunc = decodeFieldLen("editions", "news", "agent", "--json")
			if newsSearchDefault != 10 || total != 12 || !trunc {
				c.Fatalf("news search defaults got shown=%d total=%d truncated=%v", newsSearchDefault, total, trunc)
			}

			pRes := runCLI(c, site.profileURL(), nil, "projects", "--json")
			if pRes.code != 0 || pRes.stderr != "" {
				c.Fatalf("projects --json got %+v", pRes)
			}
			var proj map[string]any
			if err := json.Unmarshal([]byte(pRes.stdout), &proj); err != nil {
				c.Fatalf("projects json: %v", err)
			}
			oss, _ := proj["open_source"].([]any)
			yt, _ := proj["youtube_series"].([]any)
			projDefault = len(oss)
			truncFlag, _ := proj["truncated"].(bool)
			if projDefault != 6 || len(yt) != 6 || !truncFlag {
				c.Fatalf("projects defaults got %+v", proj)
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
		c.Record("projects_default_limit_per_list", projDefault)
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
		Description: "fmind tags prints articles --tag hints, fmind articles requires all query terms and matches --tag case-insensitively, and an unknown --tag fails closed listing published tags.",
		Tags:        []string{"cli", "content"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("List published tags and filter articles by multiple terms plus case-insensitive --tag", func() {
			tagsOut := runCLI(c, site.profileURL(), nil, "--no-color", "tags")
			if tagsOut.code != 0 || tagsOut.stderr != "" || !strings.Contains(tagsOut.stdout, "fmind articles --tag LLM") {
				c.Fatalf("tags got %+v", tagsOut)
			}
			found := runCLI(c, site.profileURL(), nil, "--no-color", "articles", "older", "llm", "--tag", "llm")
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

		c.Step("Read a unique partial slug in both rendered terminal and --raw Markdown modes", func() {
			rendered := runCLI(c, site.profileURL(), nil, "--no-color", "read", "new")
			if rendered.code != 0 || rendered.stderr != "" || !strings.Contains(rendered.stdout, "The body of the article.") {
				c.Fatalf("rendered read got %+v", rendered)
			}
			raw := runCLI(c, site.profileURL(), nil, "read", "new", "--raw")
			if raw.code != 0 || raw.stderr != "" || !strings.HasPrefix(raw.stdout, "# Newer") || !strings.Contains(raw.stdout, "The body of the article.") {
				c.Fatalf("raw read got %+v", raw)
			}
		})

		var missCode int
		c.Step("Refuse a missing dash-prefixed slug with a shell-safe fmind articles -- hint", func() {
			miss := runCLI(c, site.profileURL(), nil, "read", "--", "--draft")
			missCode = miss.code
			if miss.code != 1 || miss.stdout != "" || !strings.HasPrefix(miss.stderr, "fmind: ") || !strings.Contains(miss.stderr, "fmind articles -- --draft") || len(strings.Split(strings.TrimSuffix(miss.stderr, "\n"), "\n")) != 1 {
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
		Title:       "Daily news shows the latest edition by default and filters older editions by query",
		Description: "fmind news returns only the newest edition when unfiltered, searches older editions keeping only links matching all terms, and exits cleanly when nothing matches.",
		Tags:        []string{"cli", "content"},
	}, func(c *claims.C) {
		site := newSiteFixture(c)

		c.Step("Show only the latest edition when called without query terms", func() {
			latest := runCLI(c, site.profileURL(), nil, "--no-color", "news")
			if latest.code != 0 || latest.stderr != "" || !strings.Contains(latest.stdout, "August 16, 2024") || strings.Contains(latest.stdout, "Summit") || strings.Contains(latest.stdout, "July 1, 2024") {
				c.Fatalf("latest news got %+v", latest)
			}
		})

		c.Step("Search older editions with multiple terms and keep only matching links", func() {
			filtered := runCLI(c, site.profileURL(), nil, "--no-color", "news", "supply", "chain")
			if filtered.code != 0 || filtered.stderr != "" || !strings.Contains(filtered.stdout, "July 1, 2024") || !strings.Contains(filtered.stdout, "Security") || strings.Contains(filtered.stdout, "Agents") {
				c.Fatalf("filtered news got %+v", filtered)
			}
		})

		var emptyCode int
		c.Step("Exit cleanly with an empty-match notice when no news edition matches", func() {
			empty := runCLI(c, site.profileURL(), nil, "--no-color", "news", "nonexistent-topic")
			emptyCode = empty.code
			if empty.code != 0 || empty.stderr != "" || empty.stdout != "no news edition matches\n" {
				c.Fatalf("empty news got %+v", empty)
			}
		})

		c.Record("news_default_editions", 1)
		c.Record("empty_search_exit_code", emptyCode)
	})
}
