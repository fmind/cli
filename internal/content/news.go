package content

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/fmind/cli/v6/internal/api"
)

func editionText(ed api.NewsEdition) string {
	return strings.ToLower(ed.Slug + " " + ed.Title)
}

func itemText(item api.NewsItem) string {
	return strings.ToLower(strings.Join([]string{item.Title, item.Domain, item.Description, item.URL}, " "))
}

// SearchNews returns newest-first editions containing only links matching every term in query,
// plus the total matching edition count before limit truncation.
// When filtered, both typed Items and Raw["items"] reflect the matched slice.
func SearchNews(editions []api.NewsEdition, query string, limit int) (shown []api.NewsEdition, total int) {
	if limit <= 0 || len(editions) == 0 {
		return []api.NewsEdition{}, 0
	}
	sorted := slices.Clone(editions)
	slices.SortStableFunc(sorted, func(a, b api.NewsEdition) int {
		if d := cmp.Compare(b.Date, a.Date); d != 0 {
			return d
		}
		return cmp.Compare(b.Slug, a.Slug)
	})
	terms := strings.Fields(strings.ToLower(query))
	found := make([]api.NewsEdition, 0, min(limit, len(sorted)))
	for _, ed := range sorted {
		matched, ok := filterEditionItems(ed, terms)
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

func filterEditionItems(ed api.NewsEdition, terms []string) (api.NewsEdition, bool) {
	items := ed.Items
	if len(terms) > 0 {
		header := editionText(ed)
		filtered := make([]api.NewsItem, 0, len(ed.Items))
		for _, item := range ed.Items {
			if matchesAllTerms(header+" "+itemText(item), terms) {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	if len(items) == 0 {
		return api.NewsEdition{}, false
	}
	if len(items) != len(ed.Items) {
		rawCopy := maps.Clone(ed.Raw)
		if rawCopy == nil {
			rawCopy = make(map[string]any)
		}
		rawItems := make([]any, len(items))
		for i, it := range items {
			rawItems[i] = it.Raw
		}
		rawCopy["items"] = rawItems
		ed.Items = items
		ed.Raw = rawCopy
	}
	return ed, true
}
