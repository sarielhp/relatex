package pageverify

import (
	"cmp"
	"slices"
)

// The signs of one formula in print and on the page, paired by their character and their order (pairing.rb):
// both sides come in the order TeX sets them. One that stands elsewhere in the order is paired with the next
// one of its character.

// different is the most places the two orders may differ in before the rest is paired by character alone.
const different = 400

// pairSigns returns the pairs in print's order, the signs only print has and those only the page has.
func pairSigns(printed, drawn []*Sign) (pairs []pair, lost, added []*Sign) {
	kept := commonPlaces(chars(printed), chars(drawn))
	takenPrint, takenDrawn := make([]bool, len(printed)), make([]bool, len(drawn))
	for _, own := range kept {
		takenPrint[own[0]], takenDrawn[own[1]] = true, true
	}
	rest := map[string][]int{}
	for index, sign := range drawn {
		if !takenDrawn[index] {
			rest[sign.Char] = append(rest[sign.Char], index)
		}
	}
	for index, sign := range printed {
		if takenPrint[index] {
			continue
		}
		others := rest[sign.Char]
		if len(others) == 0 {
			lost = append(lost, sign)
			continue
		}
		kept = append(kept, [2]int{index, others[0]})
		rest[sign.Char] = others[1:]
	}
	slices.SortFunc(kept, func(a, b [2]int) int { return cmp.Compare(a[0], b[0]) })
	for _, own := range kept {
		pairs = append(pairs, pair{printed[own[0]], drawn[own[1]]})
	}
	var alone []int
	for _, own := range rest {
		alone = append(alone, own...)
	}
	slices.Sort(alone)
	for _, index := range alone {
		added = append(added, drawn[index])
	}
	return pairs, lost, added
}

func chars(signs []*Sign) []string {
	found := make([]string, len(signs))
	for index, sign := range signs {
		found[index] = sign.Char
	}
	return found
}

// commonPlaces is the places of a longest common sequence of two lists (Myers' greedy one: its work grows
// with their length and the square of their difference, which different bounds).
func commonPlaces(one, other []string) [][2]int {
	first := 0
	for first < len(one) && first < len(other) && one[first] == other[first] {
		first++
	}
	last := 0
	for last < len(one)-first && last < len(other)-first && one[len(one)-1-last] == other[len(other)-1-last] {
		last++
	}
	var found [][2]int
	for index := range first {
		found = append(found, [2]int{index, index})
	}
	for _, own := range greedy(one[first:len(one)-last], other[first:len(other)-last]) {
		found = append(found, [2]int{first + own[0], first + own[1]})
	}
	for index := range last {
		found = append(found, [2]int{len(one) - last + index, len(other) - last + index})
	}
	return found
}

// reached is how far each diagonal of the search has got; a diagonal is kept at offset + its number.
type reached struct {
	places []int
	offset int
}

func (r reached) at(diagonal int) int { return r.places[r.offset+diagonal] }

func greedy(one, other []string) [][2]int {
	if len(one) == 0 || len(other) == 0 {
		return nil
	}
	limit := min(len(one)+len(other), different)
	reach := reached{make([]int, 2*limit+3), limit + 1}
	var trace []reached
	for steps := 0; steps <= limit; steps++ {
		// Only the diagonals of the steps so far have been set; a copy of those is all a step needs.
		low := reach.offset - steps - 1
		trace = append(trace, reached{slices.Clone(reach.places[low : reach.offset+steps+2]), steps + 1})
		for diagonal := -steps; diagonal <= steps; diagonal += 2 {
			if furthest(one, other, reach, diagonal, steps) {
				return path(trace, len(one), len(other))
			}
		}
	}
	return nil
}

// furthest moves one path along its diagonal as far as the lists agree; whether it is at the end of both.
func furthest(one, other []string, reach reached, diagonal, steps int) bool {
	var place int
	if downward(reach, diagonal, steps) {
		place = reach.at(diagonal + 1)
	} else {
		place = reach.at(diagonal-1) + 1
	}
	for place < len(one) && place-diagonal < len(other) && one[place] == other[place-diagonal] {
		place++
	}
	reach.places[reach.offset+diagonal] = place
	return place >= len(one) && place-diagonal >= len(other)
}

func downward(reach reached, diagonal, steps int) bool {
	return diagonal == -steps || (diagonal != steps && reach.at(diagonal-1) < reach.at(diagonal+1))
}

func path(trace []reached, one, other int) [][2]int {
	var found [][2]int
	for steps, row := range slices.Backward(trace) {
		diagonal := one - other
		before := diagonal - 1
		if downward(row, diagonal, steps) {
			before = diagonal + 1
		}
		start := row.at(before)
		for one > start && other > start-before && one > 0 && other > 0 {
			one--
			other--
			found = append(found, [2]int{one, other})
		}
		one, other = start, start-before
	}
	slices.Reverse(found)
	return found
}
