package browser

import (
	"errors"
	"fmt"

	"github.com/sarielhp/relatex/internal/ojson"
)

// heldIDs are the ids an inventory's page holds: its anchors, its page markers and its citation
// link anchors.
func heldIDs(inventory ojson.Object) map[string]bool {
	held := map[string]bool{}
	for _, id := range asList(inventory.Get("ids")) {
		held[toS(id)] = true
	}
	for _, row := range asList(inventory.Get("pageBreaks")) {
		if object, ok := row.(ojson.Object); ok {
			held[toS(object.Get("id"))] = true
		}
	}
	for _, row := range asList(inventory.Get("citationAnchors")) {
		if object, ok := row.(ojson.Object); ok {
			held[toS(object.Get("id"))] = true
		}
	}
	return held
}

// unresolved counts the links whose address is no #id held.
func unresolved(links []any, held map[string]bool) int64 {
	count := int64(0)
	for _, value := range links {
		href, _ := value.(string)
		if len(href) == 0 || href[0] != '#' || !held[href[1:]] {
			count++
		}
	}
	return count
}

// brokenLinks is the number of links no check page resolves: an address that is no #id, or one
// whose id no page holds. On each page the links it cannot resolve by itself must be the ones its
// inventory counts, so the marks read the same links as the inventory.
func brokenLinks(pages []pageInventory, merged ojson.Object) (int64, error) {
	column := make([]any, len(pages))
	for index, page := range pages {
		links := asList(page.marks.Get("links"))
		counted, _ := page.inventory.Get("brokenLinks").(int64)
		if own := unresolved(links, heldIDs(page.inventory)); own != counted {
			return 0, fmt.Errorf("%s: %d links the page cannot resolve, but the inventory counts %d", page.name, own, counted)
		}
		column[index] = links
	}
	links, err := mergeLists(asList(column[0]), column)
	if err != nil {
		return 0, fmt.Errorf("brokenLinks: %w", err)
	}
	mergedLinks, ok := links.([]any)
	if !ok {
		return 0, errors.New("brokenLinks: the merged links are not a list")
	}
	return unresolved(mergedLinks, heldIDs(merged)), nil
}
