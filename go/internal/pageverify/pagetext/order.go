package pagetext

import "sort"

// The printed atoms that stand on the page out of the printed order (order.rb): those outside the longest run of
// the page's atoms whose printed places grow. Floats and notes are read by themselves: TeX places them where it
// has room, the page where they are set.

// place is a page atom and the printed atom it is.
type place struct{ page, printed int }

// moved gives the places, in page order, outside the longest growing run.
func moved(places []place) []place {
	var tails []int
	back := make([]int, len(places))
	for at, own := range places {
		slot := sort.Search(len(tails), func(i int) bool { return places[tails[i]].printed > own.printed })
		back[at] = -1
		if slot > 0 {
			back[at] = tails[slot-1]
		}
		if slot == len(tails) {
			tails = append(tails, at)
		} else {
			tails[slot] = at
		}
	}
	kept := make([]bool, len(places))
	if len(tails) > 0 {
		for at := tails[len(tails)-1]; at >= 0; at = back[at] {
			kept[at] = true
		}
	}
	var found []place
	for at, own := range places {
		if !kept[at] {
			found = append(found, own)
		}
	}
	return found
}
