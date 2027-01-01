package pagetext

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Which atom of the page is which printed atom (tiling.rb). The longest common runs are taken first, wherever on
// the page they stand (a float or a note stands elsewhere than in print), then ever shorter ones near the place
// where the print before them went, and at last what is left of three atoms wherever it stands (a short note). Each atom is taken once, so a word printed once and shown twice leaves one
// over, and a removed one leaves a print atom over.

// rounds are the length of a run and how far from the expected place it is looked for, 0 for anywhere.
var rounds = [][2]int{{12, 0}, {6, 0}, {4, 0}, {3, 3000}, {2, 400}, {1, 400}, {leftOver, 0}}

// leftOver atoms with a word among them are looked for anywhere at last; numbers and signs alone are in many places.
const (
	leftOver    = 3
	wordLetters = 4
)

type tiling struct {
	printed, shown []string
	// pairs[i] is the page atom of printed atom i, or -1.
	pairs []int
	taken []bool
}

func newTiling(printed, shown []string) *tiling {
	pairs := make([]int, len(printed))
	for index := range pairs {
		pairs[index] = -1
	}
	return &tiling{printed, shown, pairs, make([]bool, len(shown))}
}

// match makes a pass over all rounds; usable says whether a page atom may be taken in it, nil for any.
func (t *tiling) match(usable func(int) bool) {
	for _, round := range rounds {
		t.round(round[0], round[1], usable)
	}
}

func (t *tiling) round(length, reach int, usable func(int) bool) {
	index := t.grams(length, usable)
	expected := 0
	for start := 0; start+length <= len(t.printed); start++ {
		if t.pairs[start] >= 0 {
			expected = t.pairs[start] + 1
			continue
		}
		if place, ok := t.nearest(index, start, length, expected, reach); ok {
			expected = t.take(start, place, usable)
		}
	}
}

// grams are the places of each run of free page atoms of a length.
func (t *tiling) grams(length int, usable func(int) bool) map[string][]int {
	index := map[string][]int{}
	lastTaken := -1
	for at := range t.shown {
		if !t.free(at, usable) {
			lastTaken = at
			continue
		}
		if start := at - length + 1; start > lastTaken {
			key := strings.Join(t.shown[start:at+1], "\x00")
			index[key] = append(index[key], start)
		}
	}
	return index
}

func (t *tiling) free(at int, usable func(int) bool) bool {
	return !t.taken[at] && (usable == nil || usable(at))
}

func (t *tiling) nearest(index map[string][]int, start, length, expected, reach int) (int, bool) {
	for at := start; at < start+length; at++ {
		if t.pairs[at] >= 0 {
			return 0, false
		}
	}
	if length == leftOver && reach == 0 && !slices.ContainsFunc(t.printed[start:start+length], isWord) {
		return 0, false
	}
	key := strings.Join(t.printed[start:start+length], "\x00")
	place, ok := t.closest(index, key, expected, length)
	return place, ok && (reach == 0 || distance(place, expected) <= reach)
}

// closest is the free run of a key closest to the expected place; taken ones are dropped from the list.
func (t *tiling) closest(index map[string][]int, key string, expected, length int) (int, bool) {
	for {
		places := index[key]
		after, _ := slices.BinarySearch(places, expected)
		at := -1
		for _, near := range []int{after - 1, after} {
			if near >= 0 && near < len(places) && (at < 0 || distance(places[near], expected) < distance(places[at], expected)) {
				at = near
			}
		}
		if at < 0 {
			return 0, false
		}
		if !slices.Contains(t.taken[places[at]:places[at]+length], true) {
			return places[at], true
		}
		index[key] = slices.Delete(places, at, at+1)
	}
}

// take takes the run, as far as it goes both ways, and gives the page place after it.
func (t *tiling) take(start, place int, usable func(int) bool) int {
	first, shown := start, place
	for first > 0 && shown > 0 && t.matches(first-1, shown-1, usable) {
		first, shown = first-1, shown-1
	}
	for first < len(t.printed) && shown < len(t.shown) && t.matches(first, shown, usable) {
		t.pairs[first], t.taken[shown] = shown, true
		first, shown = first+1, shown+1
	}
	return shown
}

func (t *tiling) matches(at, shown int, usable func(int) bool) bool {
	return t.pairs[at] < 0 && t.free(shown, usable) && t.printed[at] == t.shown[shown]
}

func isWord(atom string) bool { return utf8.RuneCountInString(atom) >= wordLetters }

func distance(one, other int) int { return max(one-other, other-one) }
