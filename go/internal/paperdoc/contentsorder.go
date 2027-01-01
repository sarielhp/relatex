package paperdoc

import "slices"

// The entries of a printed contents list are matched with their headings by their words. The short title of one heading may be the title
// of another, \section[Results]{Preliminary results}, and the entry then names the wrong heading. A list has its entries in the order of
// the headings: an entry whose heading stands out of that order names another one.

// OutOfOrder tells which of the entries of one list name a heading out of the order of the others, by the places of their headings in the
// document: of two that stand crosswise the one that crosses more of the others, and both where neither does.
func OutOfOrder(places []int) []bool {
	out := make([]bool, len(places))
	if slices.IsSorted(places) {
		return out
	}
	for {
		crossed, most := make([]int, len(places)), 0
		for i, place := range places {
			for j := i + 1; j < len(places); j++ {
				if !out[i] && !out[j] && place > places[j] {
					crossed[i]++
					crossed[j]++
					most = max(most, crossed[i], crossed[j])
				}
			}
		}
		if most == 0 {
			return out
		}
		for i, count := range crossed {
			out[i] = out[i] || count == most
		}
	}
}
