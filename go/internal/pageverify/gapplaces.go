package pageverify

import (
	"math"
	"slices"
	"strings"
)

// opening are the signs after which a binary sign joins nothing to its left and has no room in print.
const opening = "([{⟨⌊⌈,;:=<>≤≥≠∈→←≡≈∼⊂⊆"

// joinsNothing is whether the sign at a place has no room in print for another reason than a line that TeX shrank: it is the sign of a number, or
// it ends the formula.
func joinsNothing(line []pair, at int, pairs []pair) bool {
	if at == 0 {
		return !slices.ContainsFunc(pairs, func(own pair) bool {
			return own[0].Row < line[0][0].Row || own[0].Row == line[0][0].Row && own[0].Right < line[0][0].Left+0.05
		})
	}
	if before := line[at-1][0]; (strings.Contains(opening, before.Char) || strings.Contains(shrinking, before.Char) && !dotsBefore(line, at)) && !fractionBetween(before, line[at][0], pairs) {
		return true
	}
	sign := line[at]
	after := func(own pair) bool {
		return own[0].Row > sign[0].Row || own[0].Row == sign[0].Row && (own[0].Top > sign[0].Bottom+0.5 || own[0].Left >= sign[0].Right-0.05)
	}
	return at+1 == len(line) && !slices.ContainsFunc(pairs, after)
}

// fractionBetween is whether a fraction of small signs stands between two signs in print: some are above their middle and some below it.
func fractionBetween(one, other *Sign, pairs []pair) bool {
	above, below := false, false
	for _, own := range pairs {
		if own[0].Size < 0.9*one.Size && own[0].Row == one.Row && own[0].Left >= one.Right && own[0].Right <= other.Left {
			above = above || own[0].Bottom <= one.middle()+0.1
			below = below || own[0].Top >= one.middle()-0.1
		}
	}
	return above && below
}

// keepsRoom is whether a binary sign of the line other than the one at a place has room after it in print, for TeX shrinks all of them alike. A dot may stand for an argument, in a
// group of its own whose spaces do not shrink: {\|\cdot\|} (papers5/1463).
func keepsRoom(line []pair, at int) bool {
	const most, dots = 0.28, "⋅·"
	for place := 1; place+1 < len(line); place++ {
		room := line[place+1][0].Left - line[place][0].Right
		if place != at && !strings.Contains(dots, line[place][0].Char) && strings.Contains(shrinking, line[place][0].Char) && room > gapTouching && room < most {
			return true
		}
	}
	return false
}

// labelReach is how far the letters of the label under or over a sign reach to the left and to the right, in print and on the page.
func labelReach(gap gapOf, pairs []pair) (left, right [2]float64) {
	const apart, small = 0.9, 0.9
	left, right = [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, own := range pairs {
		if own[0].Row != gap.one[0].Row || own[0].Size > small || math.Abs(own[0].middle()-gap.one[0].middle()) <= apart || own[0].Right > gap.other[0].Left+0.05 {
			continue
		}
		for side := range own {
			left[side], right[side] = min(left[side], own[side].Left), max(right[side], own[side].Right)
		}
	}
	return left, right
}

// labelInPlace is whether a label stands where print has it: as far from the middle of the sign, but for the widths of its letters.
func labelInPlace(gap gapOf, left, right [2]float64) bool {
	const moved, share = 0.3, 0.1
	centre := func(side int) float64 { return float64((left[side]+right[side])/2) - gap.one[side].centre() }
	return math.Abs(centre(1)-centre(0)) <= max(moved, share*(right[0]-left[0]))
}

// entriesAgree is whether the entries before a column in two lines stand to each other on the page as in print, but for the widths of their
// letters: their left sides, their middles or their right sides are as far apart, for a column is set left, centred or right.
func entriesAgree(gap gapOf, lines [][]pair, line, pairs []pair) bool {
	const share = 0.15
	for _, own := range lines {
		at := slices.Index(own, gap.one)
		if at < 0 {
			continue
		}
		one, other := entryStart(own, at), entryStart(line, len(line)-1)
		last := line[len(line)-1]
		starts := [2]float64{printedReach(one, pairs)[0], printedReach(other, pairs)[0]}
		ends := [2]float64{printedReach(gap.one, pairs)[1], printedReach(last, pairs)[1]}
		left := one[1].Start - other[1].Start - (starts[0] - starts[1])
		right := gap.one[1].End - last[1].End - (ends[0] - ends[1])
		width := max(ends[0]-starts[0], ends[1]-starts[1])
		return min(math.Abs(left), math.Abs(right), math.Abs(left+right)/2) <= max(gapSigns, share*width)
	}
	return false
}

// entryStart is the first sign of the entry that the sign at a place belongs to: no room as wide as that between columns is in it.
func entryStart(line []pair, at int) pair {
	const columns = 0.9
	for at > 0 && line[at][0].Left-line[at-1][0].Right < columns {
		at--
	}
	return line[at]
}
