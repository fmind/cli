// Package content filters, counts, and resolves articles and daily news editions.
package content

import (
	"cmp"
	"slices"
	"strings"

	"github.com/fmind/cli/v9/internal/api"
)

func matchSlugCandidates[T any](items []T, wanted string, slugOf func(T) string) []string {
	wanted = strings.ToLower(strings.TrimSpace(wanted))
	if wanted == "" {
		return nil
	}
	for _, item := range items {
		if s := slugOf(item); strings.EqualFold(s, wanted) {
			return []string{s}
		}
	}
	var out []string
	for _, item := range items {
		if s := slugOf(item); strings.Contains(strings.ToLower(s), wanted) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

func findBySlug[T any](items []T, slug string, slugOf func(T) string) (T, bool) {
	for _, item := range items {
		if slugOf(item) == slug {
			return item, true
		}
	}
	var zero T
	return zero, false
}

// LatestArticles returns the most recently published articles, newest first,
// breaking date ties deterministically by ascending slug.
func LatestArticles(articles []api.Article, limit int) []api.Article {
	if limit <= 0 || len(articles) == 0 {
		return []api.Article{}
	}
	sorted := slices.Clone(articles)
	slices.SortStableFunc(sorted, func(a, b api.Article) int {
		if d := cmp.Compare(b.Date, a.Date); d != 0 {
			return d
		}
		return cmp.Compare(a.Slug, b.Slug)
	})
	if len(sorted) > limit {
		return sorted[:limit]
	}
	return sorted
}

func articleHaystack(a api.Article) string {
	parts := make([]string, 0, 3+len(a.Tags))
	parts = append(parts, a.Title, a.Description, a.Slug)
	parts = append(parts, a.Tags...)
	return strings.ToLower(strings.Join(parts, " "))
}

func matchesAllTerms(haystack string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

// SearchArticles returns newest-first articles matching every whitespace-separated term
// in query (and tag when non-empty), plus the total match count before limit truncation.
func SearchArticles(articles []api.Article, query, tag string, limit int) (shown []api.Article, total int) {
	terms := strings.Fields(strings.ToLower(query))
	wantTag := strings.ToLower(strings.TrimSpace(tag))
	found := make([]api.Article, 0, len(articles))
	for _, a := range articles {
		if wantTag != "" && !hasFoldTrim(a.Tags, wantTag) {
			continue
		}
		if len(terms) > 0 && !matchesAllTerms(articleHaystack(a), terms) {
			continue
		}
		found = append(found, a)
	}
	return LatestArticles(found, limit), len(found)
}

// TagCounts returns case-insensitive article counts keyed by trimmed lowercase tag name,
// counting each article at most once per tag.
func TagCounts(articles []api.Article) map[string]int {
	counts := make(map[string]int)
	for _, post := range articles {
		seen := make(map[string]bool, len(post.Tags))
		for _, tag := range post.Tags {
			low := strings.ToLower(strings.TrimSpace(tag))
			if low != "" && !seen[low] {
				seen[low] = true
				counts[low]++
			}
		}
	}
	return counts
}

// ArticleCandidates returns exact slug match when present, otherwise all slugs containing wanted sorted ascending.
func ArticleCandidates(articles []api.Article, wanted string) []string {
	return matchSlugCandidates(articles, wanted, func(a api.Article) string { return a.Slug })
}

// ArticleBySlug returns the article index entry matching slug, if present.
func ArticleBySlug(articles []api.Article, slug string) (api.Article, bool) {
	return findBySlug(articles, slug, func(a api.Article) string { return a.Slug })
}
