package pageverify

import (
	"math"
	"slices"
	"strings"
)

// Parts over and under each other. The room between two signs of such parts depends on the widths of the other parts, and those on the letters of the
// fonts: what stands in place is told by the parts that begin the stack or by the sign between the stacks.

// startsInPlace is whether the second sign stands over or under a wider part that begins before it, a denominator under a long numerator or a
// part over the label of its brace, and that part is as far from the first sign as printed (papers5/1438, papers4/1090).
func startsInPlace(gap gapOf, pairs []pair, lines []Line) bool {
	const apart, most = 0.7, 0.6
	begin := [2]float64{math.Inf(1), math.Inf(1)}
	for _, own := range pairs {
		if own[0].Row != gap.one[0].Row || math.Abs(own[0].middle()-gap.other[0].middle()) <= apart || own[0].Left <= gap.one[0].centre() || own[0].Left >= gap.other[0].Left || !partedByLine(own[0], gap.other[0], pairs, lines) {
			continue
		}
		begin = [2]float64{min(begin[0], own[0].Left), min(begin[1], own[1].Left)}
	}
	return !math.IsInf(begin[0], 0) && math.Abs(gap.wider) <= most && math.Abs(begin[1]-gap.one[1].Right-(begin[0]-gap.one[0].Right)) <= gapSigns
}

// partedByLine is whether the line of a fraction or a brace lies between two signs in print: one row over another has none.
func partedByLine(one, other *Sign, pairs []pair, lines []Line) bool {
	between := func(left, right, height float64) bool {
		return left <= one.centre() && other.centre() <= right && (height-one.middle())*(height-other.middle()) < 0
	}
	return slices.ContainsFunc(lines, func(line Line) bool {
		return line.across() && line.Row == one.Row && between(line.Left, line.Right, line.y())
	}) || slices.ContainsFunc(pairs, func(own pair) bool {
		return own[0].Char == brace && own[0].Row == one.Row && between(own[0].Left, own[0].Right, own[0].middle())
	})
}

// squeezedBetween is whether a binary sign between two fractions has lost its spaces in print, on a line that TeX squeezed: the page keeps them, and
// has more room between the parts of the fractions (papers6/0538).
func squeezedBetween(gap gapOf, pairs []pair, display bool) bool {
	const spaces = 0.45 // both \medmuskips
	for _, own := range pairs {
		between := own[0].Row == gap.one[0].Row && own[0].Left >= gap.one[0].Right && own[0].Right <= gap.other[0].Left
		if between && strings.Contains(shrinking, own[0].Char) && (own[0].Squeezed&nearWords != 0 || display && own[0].Squeezed&wholeWidth != 0) {
			return gap.wider > 0 && gap.wider <= spaces+gapSigns
		}
	}
	return false
}
