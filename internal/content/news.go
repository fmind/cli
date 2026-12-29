package content

import (
	"cmp"
	"slices"
	"strings"

	"github.com/fmind/cli/v9/internal/api"
)

// TaxonomyCount pairs a published news category or medium name with its matching link count.
type TaxonomyCount struct {
	Name      string `json:"name"`
	LinkCount int    `json:"link_count"`
}

func editionText(ed api.NewsEdition) string {
	return strings.ToLower(strings.Join([]string{ed.Slug, ed.Title, ed.Topic, ed.Description}, " "))
}

func itemText(item api.NewsItem) string {
	parts := make([]string, 0, 5+len(item.Categories))
	parts = append(parts, item.Title, item.Domain, item.Description, item.URL, item.Medium)
	parts = append(parts, item.Categories...)
	return strings.ToLower(strings.Join(parts, " "))
}

// SearchNews returns newest-first editions (Date DESC, Slug ASC) containing only links matching
// every term in query plus optional case-insensitive category and medium filters,
// alongside the total matching edition count before limit truncation.
func SearchNews(editions []api.NewsEdition, query, category, medium string, limit int) (shown []api.NewsEdition, total int) {
	if limit <= 0 || len(editions) == 0 {
		return []api.NewsEdition{}, 0
	}
	sorted := slices.Clone(editions)
	slices.SortStableFunc(sorted, func(a, b api.NewsEdition) int {
		if d := cmp.Compare(b.Date, a.Date); d != 0 {
			return d
		}
		return cmp.Compare(a.Slug, b.Slug)
	})
	terms := strings.Fields(strings.ToLower(query))
	wantCat := strings.ToLower(strings.TrimSpace(category))
	wantMed := strings.ToLower(strings.TrimSpace(medium))
	found := make([]api.NewsEdition, 0, min(limit, len(sorted)))
	for _, ed := range sorted {
		matched, ok := filterEditionItems(ed, terms, wantCat, wantMed)
		if !ok {
			continue
		}
		total++
		if len(found) < limit {
			found = append(found, matched)
		}
	}
	return found, total
}

func hasFoldTrim(values []string, want string) bool {
	for _, v := range values {
		if strings.EqualFold(strings.TrimSpace(v), want) {
			return true
		}
	}
	return false
}

func filterEditionItems(ed api.NewsEdition, terms []string, wantCat, wantMed string) (api.NewsEdition, bool) {
	items := ed.Items
	if len(terms) > 0 || wantCat != "" || wantMed != "" {
		header := editionText(ed)
		filtered := make([]api.NewsItem, 0, len(ed.Items))
		for _, item := range ed.Items {
			if wantCat != "" && !hasFoldTrim(item.Categories, wantCat) {
				continue
			}
			if wantMed != "" && !strings.EqualFold(strings.TrimSpace(item.Medium), wantMed) {
				continue
			}
			if len(terms) > 0 && !matchesAllTerms(header+" "+itemText(item), terms) {
				continue
			}
			filtered = append(filtered, item)
		}
		items = filtered
	}
	if len(items) == 0 {
		return api.NewsEdition{}, false
	}
	ed.Items = items
	return ed, true
}

func collectTaxonomyCounts(editions []api.NewsEdition, extract func(api.NewsItem) []string) []TaxonomyCount {
	counts := make(map[string]int)
	for _, ed := range editions {
		for _, item := range ed.Items {
			seen := make(map[string]bool)
			for _, v := range extract(item) {
				low := strings.ToLower(strings.TrimSpace(v))
				if low != "" && !seen[low] {
					seen[low] = true
					counts[low]++
				}
			}
		}
	}
	out := make([]TaxonomyCount, 0, len(counts))
	for name, n := range counts {
		out = append(out, TaxonomyCount{Name: name, LinkCount: n})
	}
	slices.SortFunc(out, func(a, b TaxonomyCount) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

func taxonomyNames(counts []TaxonomyCount) []string {
	out := make([]string, len(counts))
	for i, c := range counts {
		out[i] = c.Name
	}
	return out
}

// NewsCategoryCounts returns sorted unique lowercase categories with link counts across editions.
func NewsCategoryCounts(editions []api.NewsEdition) []TaxonomyCount {
	return collectTaxonomyCounts(editions, func(item api.NewsItem) []string {
		return item.Categories
	})
}

// NewsMediumCounts returns sorted unique lowercase mediums with link counts across editions.
func NewsMediumCounts(editions []api.NewsEdition) []TaxonomyCount {
	return collectTaxonomyCounts(editions, func(item api.NewsItem) []string {
		if item.Medium == "" {
			return nil
		}
		return []string{item.Medium}
	})
}

// NewsCategories returns sorted unique lowercase categories published across editions.
func NewsCategories(editions []api.NewsEdition) []string {
	return taxonomyNames(NewsCategoryCounts(editions))
}

// NewsMediums returns sorted unique lowercase mediums published across editions.
func NewsMediums(editions []api.NewsEdition) []string {
	return taxonomyNames(NewsMediumCounts(editions))
}

// NewsEditionCandidates returns exact slug match when present, otherwise all slugs containing wanted sorted ascending.
func NewsEditionCandidates(editions []api.NewsEdition, wanted string) []string {
	return matchSlugCandidates(editions, wanted, func(ed api.NewsEdition) string { return ed.Slug })
}

// NewsEditionBySlug returns the news edition matching slug, if present.
func NewsEditionBySlug(editions []api.NewsEdition, slug string) (api.NewsEdition, bool) {
	return findBySlug(editions, slug, func(ed api.NewsEdition) string { return ed.Slug })
}
