package pageverify

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Signs of different rows that stand apart in print and over each other on the page, as when the rows of an
// array need more room than the page gives them (overlaps.rb). Signs next to each other on one line are
// checked with their places (places.go).

const (
	// How much of the smaller of two signs the other covers on the page, and in print at most, across times down.
	coveredPage  = 0.3
	coveredPrint = 0.05
	// Only signs whose lines are this far apart in print, in em, are of different rows.
	rowsApart = 0.6
)

// slanted are the signs whose box holds much more than their ink.
var slanted = set("∫", "∮", "√", brace)

// overlapFindings gives one finding for a formula: how many signs are covered, and the first two.
func overlapFindings(pairs []pair) []fault {
	var sorted []pair
	for _, own := range pairs {
		if !own[0].accent() && !slanted[own[0].Char] {
			sorted = append(sorted, own)
		}
	}
	slices.SortStableFunc(sorted, func(a, b pair) int { return cmp.Compare(a[1].Left, b[1].Left) })
	var open []pair
	var first [2]pair
	count := 0
	for _, one := range sorted {
		open = slices.DeleteFunc(open, func(other pair) bool { return other[1].Right <= one[1].Left })
		for _, other := range open {
			if !overEachOther(other, one) {
				continue
			}
			if count == 0 {
				first = [2]pair{other, one}
			}
			count++
		}
		open = append(open, one)
	}
	if count == 0 {
		return nil
	}
	more := ""
	if count > 1 {
		more = fmt.Sprintf(" and %d more", count-1)
	}
	return []fault{{kind: "overlap", text: "«" + first[0][0].Char + "» and «" + first[1][0].Char +
		"» are printed in different rows, on the page over each other" + more}}
}

// overEachOther is whether two signs are over each other on the page alone.
func overEachOther(one, other pair) bool {
	return coveredPart(one[1], other[1]) > coveredPage && one[0].Row == other[0].Row &&
		math.Abs(one[0].middle()-other[0].middle()) > rowsApart && coveredPart(one[0], other[0]) < coveredPrint
}

func coveredPart(one, other *Sign) float64 {
	part := func(from, to, otherFrom, otherTo float64) float64 {
		size := math.Min(to-from, otherTo-otherFrom)
		if size <= 0 {
			return 0
		}
		return math.Max((math.Min(to, otherTo)-math.Max(from, otherFrom))/size, 0)
	}
	return part(one.Left, one.Right, other.Left, other.Right) * part(one.Top, one.Bottom, other.Top, other.Bottom)
}
