package content_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/fmind/cli/v8/internal/api"
	"github.com/fmind/cli/v8/internal/content"
)

func TestLatestAndSearchArticles(t *testing.T) {
	t.Parallel()
	articles := []api.Article{
		{Slug: "b-same-day", Date: "2024-08-16T00:00:00Z", Title: "B", Tags: []string{"Agent", "agent"}},
		{Slug: "a-same-day", Date: "2024-08-16T00:00:00Z", Title: "A", Tags: []string{"Agent"}},
		{Slug: "older", Date: "2024-01-01T00:00:00Z", Title: "Older Post", Description: "Guide", Tags: []string{"LLM"}},
	}

	latest := content.LatestArticles(articles, 2)
	gotSlugs := []string{latest[0].Slug, latest[1].Slug}
	if want := []string{"a-same-day", "b-same-day"}; !slices.Equal(gotSlugs, want) {
		t.Fatalf("tie-break order = %v, want %v", gotSlugs, want)
	}
	if len(content.LatestArticles(articles, 0)) != 0 {
		t.Fatal("limit 0 should return empty slice")
	}

	found, total := content.SearchArticles(articles, "older guide", "llm", 10)
	if len(found) != 1 || total != 1 || found[0].Slug != "older" {
		t.Fatalf("SearchArticles got (%+v, %d)", found, total)
	}
	trunc, truncTotal := content.SearchArticles(articles, "", "Agent", 1)
	if len(trunc) != 1 || truncTotal != 2 {
		t.Fatalf("SearchArticles truncated got (%d, %d), want (1, 2)", len(trunc), truncTotal)
	}

	wantCounts := map[string]int{"agent": 2, "llm": 1}
	if got := content.TagCounts(articles); !maps.Equal(got, wantCounts) {
		t.Fatalf("TagCounts = %v, want %v", got, wantCounts)
	}

	if got, want := content.ArticleCandidates(articles, "older"), []string{"older"}; !slices.Equal(got, want) {
		t.Fatalf("exact candidate = %v, want %v", got, want)
	}
	if got, want := content.ArticleCandidates(articles, "same-day"), []string{"a-same-day", "b-same-day"}; !slices.Equal(got, want) {
		t.Fatalf("sorted partial candidates = %v, want %v", got, want)
	}
	if got := content.ArticleCandidates(articles, ""); len(got) != 0 {
		t.Fatalf("empty wanted got %v", got)
	}
	if art, ok := content.ArticleBySlug(articles, "older"); !ok || art.Title != "Older Post" {
		t.Fatalf("ArticleBySlug got (%+v, %v)", art, ok)
	}
}

func TestSearchNewsAndTaxonomy(t *testing.T) {
	t.Parallel()
	editions := []api.NewsEdition{
		{
			Slug: "2024-08-16-b", Date: "2024-08-16", Title: "August 16 B", Topic: "Summit",
			Items: []api.NewsItem{
				{Title: "Paper", Domain: "arxiv.example", Description: "Research note", URL: "https://arxiv.example/1", Medium: "paper", Categories: []string{"models"}, Raw: map[string]any{"title": "Paper"}},
			},
			Raw: map[string]any{"slug": "2024-08-16-b", "items": []any{map[string]any{"title": "Paper"}}},
		},
		{
			Slug: "2024-08-16-a", Date: "2024-08-16", Title: "August 16 A", Description: "Daily briefing",
			Items: []api.NewsItem{
				{Title: "Latest", Domain: "lat.example", Description: "Release", URL: "https://lat.example/1", Medium: "article", Categories: []string{"agents"}, Raw: map[string]any{"title": "Latest"}},
			},
			Raw: map[string]any{"slug": "2024-08-16-a", "items": []any{map[string]any{"title": "Latest"}}},
		},
		{
			Slug: "2024-07-01", Date: "2024-07-01", Title: "July 1, 2024",
			Items: []api.NewsItem{
				{Title: "Security", Domain: "sec.example", Description: "Supply chain advisory", URL: "https://sec.example/1", Medium: "article", Categories: []string{"security", "agents"}, Raw: map[string]any{"title": "Security"}},
				{Title: "Tooling", Domain: "ag.example", Description: "Other topic", URL: "https://ag.example/1", Medium: "code", Categories: []string{"engineering"}, Raw: map[string]any{"title": "Tooling"}},
			},
			Raw: map[string]any{"slug": "2024-07-01", "items": []any{map[string]any{"title": "Security"}, map[string]any{"title": "Tooling"}}},
		},
	}

	latest, latestTotal := content.SearchNews(editions, "", "", "", 1)
	if len(latest) != 1 || latestTotal != 3 || latest[0].Slug != "2024-08-16-a" {
		t.Fatalf("latest tie-break got (%+v, %d), want 2024-08-16-a", latest, latestTotal)
	}
	filtered, filtTotal := content.SearchNews(editions, "supply chain", " AGENTS ", " ARTICLE ", 10)
	if len(filtered) != 1 || filtTotal != 1 || filtered[0].Slug != "2024-07-01" || len(filtered[0].Items) != 1 || filtered[0].Items[0].Title != "Security" {
		t.Fatalf("filtered got (%+v, %d)", filtered, filtTotal)
	}
	padded := []api.NewsEdition{{
		Slug: "2024-07-02", Date: "2024-07-02", Title: "Padded",
		Items: []api.NewsItem{{Title: "Item", Medium: " article ", Categories: []string{" agents "}}},
	}}
	if got, tot := content.SearchNews(padded, "", "agents", "article", 10); len(got) != 1 || tot != 1 {
		t.Fatalf("padded taxonomy match got (%d, %d), want (1, 1)", len(got), tot)
	}
	rawItems, _ := filtered[0].Raw["items"].([]any)
	if len(rawItems) != 1 {
		t.Fatalf("Raw[items] not filtered: %+v", rawItems)
	}
	topicMatch, topicTotal := content.SearchNews(editions, "summit", "", "", 10)
	if len(topicMatch) != 1 || topicTotal != 1 || topicMatch[0].Slug != "2024-08-16-b" {
		t.Fatalf("topic match got (%+v, %d)", topicMatch, topicTotal)
	}
	if empty, emptyTotal := content.SearchNews(editions, "nonexistent", "", "", 10); len(empty) != 0 || emptyTotal != 0 {
		t.Fatalf("expected empty result, got (%d, %d)", len(empty), emptyTotal)
	}
	if empty, emptyTotal := content.SearchNews(editions, "", "", "", 0); len(empty) != 0 || emptyTotal != 0 {
		t.Fatalf("expected empty result for limit 0, got (%d, %d)", len(empty), emptyTotal)
	}
	if got, want := content.NewsCategories(editions), []string{"agents", "engineering", "models", "security"}; !slices.Equal(got, want) {
		t.Fatalf("NewsCategories = %v, want %v", got, want)
	}
	if got, want := content.NewsMediums(editions), []string{"article", "code", "paper"}; !slices.Equal(got, want) {
		t.Fatalf("NewsMediums = %v, want %v", got, want)
	}
	if got, want := content.NewsEditionCandidates(editions, "2024-08-16"), []string{"2024-08-16-a", "2024-08-16-b"}; !slices.Equal(got, want) {
		t.Fatalf("NewsEditionCandidates partial = %v, want %v", got, want)
	}
	if got, want := content.NewsEditionCandidates(editions, "2024-07-01"), []string{"2024-07-01"}; !slices.Equal(got, want) {
		t.Fatalf("NewsEditionCandidates exact = %v, want %v", got, want)
	}
	if ed, ok := content.NewsEditionBySlug(editions, "2024-07-01"); !ok || ed.Title != "July 1, 2024" {
		t.Fatalf("NewsEditionBySlug got (%+v, %v)", ed, ok)
	}
}
