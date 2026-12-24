package content_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/cli/v6/internal/api"
	"github.com/fmind/cli/v6/internal/content"
)

func TestLatestAndSearchArticles(t *testing.T) {
	t.Parallel()
	articles := []api.Article{
		{Slug: "b-same-day", Date: "2024-08-16T00:00:00Z", Title: "B", Tags: []string{"Agent"}},
		{Slug: "a-same-day", Date: "2024-08-16T00:00:00Z", Title: "A", Tags: []string{"Agent"}},
		{Slug: "older", Date: "2024-01-01T00:00:00Z", Title: "Older Post", Description: "Guide", Tags: []string{"LLM"}},
	}

	latest := content.LatestArticles(articles, 2)
	gotSlugs := []string{latest[0].Slug, latest[1].Slug}
	if diff := cmp.Diff([]string{"a-same-day", "b-same-day"}, gotSlugs); diff != "" {
		t.Fatalf("tie-break order mismatch (-want +got):\n%s", diff)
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

	if diff := cmp.Diff([]string{"older"}, content.ArticleCandidates(articles, "older")); diff != "" {
		t.Fatalf("exact candidate mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"b-same-day", "a-same-day"}, content.ArticleCandidates(articles, "same-day")); diff != "" {
		t.Fatalf("partial candidate mismatch (-want +got):\n%s", diff)
	}
	if got := content.ArticleCandidates(articles, ""); len(got) != 0 {
		t.Fatalf("empty wanted got %v", got)
	}
	if art, ok := content.ArticleBySlug(articles, "older"); !ok || art.Title != "Older Post" {
		t.Fatalf("ArticleBySlug got (%+v, %v)", art, ok)
	}
}

func TestSearchNews(t *testing.T) {
	t.Parallel()
	editions := []api.NewsEdition{
		{
			Slug: "2024-07-01", Date: "2024-07-01", Title: "July 1, 2024",
			Items: []api.NewsItem{
				{Title: "Security", Domain: "sec.example", Description: "Supply chain advisory", URL: "https://sec.example/1", Raw: map[string]any{"title": "Security"}},
				{Title: "Agents", Domain: "ag.example", Description: "Other topic", URL: "https://ag.example/1", Raw: map[string]any{"title": "Agents"}},
			},
			Raw: map[string]any{"slug": "2024-07-01", "items": []any{map[string]any{"title": "Security"}, map[string]any{"title": "Agents"}}},
		},
		{
			Slug: "2024-08-16", Date: "2024-08-16", Title: "August 16, 2024",
			Items: []api.NewsItem{
				{Title: "Latest", Domain: "lat.example", Description: "Release", URL: "https://lat.example/1", Raw: map[string]any{"title": "Latest"}},
			},
			Raw: map[string]any{"slug": "2024-08-16", "items": []any{map[string]any{"title": "Latest"}}},
		},
	}

	latest, latestTotal := content.SearchNews(editions, "", 1)
	if len(latest) != 1 || latestTotal != 2 || latest[0].Slug != "2024-08-16" {
		t.Fatalf("latest got (%+v, %d)", latest, latestTotal)
	}
	filtered, filtTotal := content.SearchNews(editions, "supply chain", 10)
	if len(filtered) != 1 || filtTotal != 1 || filtered[0].Slug != "2024-07-01" || len(filtered[0].Items) != 1 || filtered[0].Items[0].Title != "Security" {
		t.Fatalf("filtered got (%+v, %d)", filtered, filtTotal)
	}
	rawItems, _ := filtered[0].Raw["items"].([]any)
	if len(rawItems) != 1 {
		t.Fatalf("Raw[items] not filtered: %+v", rawItems)
	}
	if empty, emptyTotal := content.SearchNews(editions, "nonexistent", 10); len(empty) != 0 || emptyTotal != 0 {
		t.Fatalf("expected empty result, got (%d, %d)", len(empty), emptyTotal)
	}
	if empty, emptyTotal := content.SearchNews(editions, "", 0); len(empty) != 0 || emptyTotal != 0 {
		t.Fatalf("expected empty result for limit 0, got (%d, %d)", len(empty), emptyTotal)
	}
}
