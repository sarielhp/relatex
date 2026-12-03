package browser

import (
	"slices"

	"github.com/sarielhp/relatex/internal/ojson"
)

// withoutShells is the structure without the children its page shows as continued copies (they have
// no id of their own, so the inventory reads them as ""): count of them, each joined to the element it
// continues. Only that many are dropped: a real child without an id stays and fails the check.
func withoutShells(entry ojson.Object, count any) ojson.Object {
	left, _ := count.(int64)
	kept := []any{}
	for _, child := range asList(entry.Get("children")) {
		if left > 0 && child == "" {
			left--
			continue
		}
		kept = append(kept, child)
	}
	return slices.Clone(entry).Set("children", kept)
}

// joinedFonts is the pages' faces in order, or none when no page uses a linked family (the whole page
// reads none then).
func joinedFonts(pages []pageInventory, column []any) (any, error) {
	for _, page := range pages {
		if used, _ := page.marks.Get("fonts").(bool); used {
			return mergeLists(asList(column[0]), column)
		}
	}
	return []any{}, nil
}
