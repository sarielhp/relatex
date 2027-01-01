package bookindex

import "strings"

// The .ind parts a term from its pages by ", ", and a term may end with a number itself: "Part, 1, 1" is the entry "Part, 1" on page 1
// or "Part" on the pages 1 and 1. The keys the paper wrote tell them apart.

// issued are the entries the paper wrote: each path with the pages and index names of its anchors, and the paths that have entries below.
type issued struct {
	pages   map[string][]anchor
	parents map[string]bool
}

func (w *issued) add(a anchor) {
	if w.pages == nil {
		w.pages, w.parents = map[string][]anchor{}, map[string]bool{}
	}
	w.pages[a.path] = append(w.pages[a.path], a)
	for at := range len(a.path) {
		if a.path[at] == 0 {
			w.parents[a.path[:at]] = true
		}
	}
}

// split is the entry with its first parts as the term and the others as its locators; they are locators from entry.first on.
func (entry Entry) split(first int) Entry {
	found := entry
	found.first, found.Term, found.Locators = first, strings.Join(entry.parts[:first], ", "), []Locator{}
	for _, part := range entry.parts[first:] {
		locators, _ := parseLocator(part)
		found.Locators = append(found.Locators, locators...)
	}
	return found
}

// named is the entry with the longest term that the paper wrote for the pages after it; as parsed when no term fits.
func (w *issued) named(entry Entry, parent, name string) Entry {
	for first := len(entry.parts); first > entry.first; first-- {
		if own := entry.split(first); w.wrote(own, parent+Comparable(own.Term), name) {
			return own
		}
	}
	return entry
}

func (w *issued) wrote(entry Entry, path, name string) bool {
	if len(entry.Locators) == 0 {
		return w.parents[path]
	}
	pages := 0
	for _, locator := range entry.Locators {
		if locator.Kind != "page" {
			continue
		}
		pages++
		if len(onPage(w.pages[path], locator.Page, name)) == 0 {
			return false
		}
	}
	return pages > 0 || len(w.pages[path]) > 0
}

// onPage are the anchors of one page that belong to the index of this name.
func onPage(anchors []anchor, page, name string) []anchor {
	var found []anchor
	for _, a := range anchors {
		if a.page == page && (a.name == "" || a.name == name || strings.TrimSuffix(a.name, ".idx") == name) {
			found = append(found, a)
		}
	}
	return found
}
