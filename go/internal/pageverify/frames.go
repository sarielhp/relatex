package pageverify

import (
	"cmp"
	"math"
	"slices"
)

// The frames among the lines of a printed page (frames.rb): two upright sides joined by a line at their top
// and one at their bottom. All four belong to the formula inside, however close another one stands to one of
// them.

const (
	// cornerGap is how far the ends of two sides of a frame are apart at most, in bp.
	cornerGap = 0.6
	// sidePadding is how far a side stands from the signs at most, in bp: the lines of a table stand further
	// from what is in a cell.
	sidePadding = 7.0
	// A frame with no sign of a formula in it, nor this near beside it, in bp, is the square at the end of a
	// proof.
	frameAlone = 12.0
)

// framedLines gives each line of a frame the number of the formula inside it.
func framedLines(formulas formulaGlyphs, rules []PageRule) map[PageRule]int {
	found := map[PageRule]int{}
	for _, sides := range frames(rules) {
		number, ok := enclosed(formulas, sides[0], sides[1])
		if !ok {
			continue
		}
		for _, side := range sides {
			if _, taken := found[side]; !taken {
				found[side] = number
			}
		}
	}
	return found
}

// cellLines tells the lines of a table whose cells hold formulas, a Young tableau or a small matrix of numbers: its frames touch,
// and different formulas stand in them. They are the table's, not those of the formula in a cell.
func cellLines(formulas formulaGlyphs, rules []PageRule) map[PageRule]bool {
	found, inside := map[PageRule]bool{}, map[PageRule]int{}
	var starts []PageRule
	for _, sides := range frames(rules) {
		if number, ok := enclosed(formulas, sides[0], sides[1]); ok {
			inside[sides[0]] = number
			starts = append(starts, sides[0])
		}
	}
	for _, start := range starts {
		if found[start] {
			continue
		}
		drawing := drawingOf(start, rules)
		if slices.ContainsFunc(drawing, func(rule PageRule) bool {
			number, framed := inside[rule]
			return framed && number != inside[start]
		}) {
			for _, rule := range drawing {
				found[rule] = true
			}
		}
	}
	return found
}

// standingAlone tells the sides of the frames that belong to no formula: the square at the end of a proof
// stands apart from all signs on its height.
func standingAlone(formulas formulaGlyphs, rules []PageRule) func(PageRule) bool {
	alone := map[PageRule]bool{}
	for _, sides := range frames(rules) {
		if !besideSigns(formulas, sides[0], sides[1]) {
			for _, side := range sides {
				alone[side] = true
			}
		}
	}
	return func(rule PageRule) bool { return alone[rule] }
}

func besideSigns(formulas formulaGlyphs, left, right PageRule) bool {
	for _, number := range formulas.order {
		if slices.ContainsFunc(formulas.own[number], func(sign glyph) bool {
			return sign.Line >= left.Top && sign.Line <= left.Bottom+cornerGap && sign.Right > left.Left-frameAlone && sign.Left < right.Right+frameAlone
		}) {
			return true
		}
	}
	return false
}

// frames are the left, right, upper and lower side of each.
func frames(rules []PageRule) [][4]PageRule {
	var upright, across []PageRule
	for _, rule := range rules {
		if rule.Bottom-rule.Top > rule.Right-rule.Left {
			upright = append(upright, rule)
		} else {
			across = append(across, rule)
		}
	}
	slices.SortStableFunc(upright, func(a, b PageRule) int {
		return cmp.Or(cmp.Compare(math.Round(a.Top), math.Round(b.Top)), cmp.Compare(a.Left, b.Left))
	})
	var found [][4]PageRule
	for index := 0; index+1 < len(upright); index++ {
		left, right := upright[index], upright[index+1]
		if math.Abs(left.Top-right.Top) > cornerGap || math.Abs(left.Bottom-right.Bottom) > cornerGap {
			continue
		}
		upper := slices.IndexFunc(across, func(line PageRule) bool { return joinsSides(line, left, right, left.Top) })
		lower := slices.IndexFunc(across, func(line PageRule) bool { return joinsSides(line, left, right, left.Bottom) })
		if upper >= 0 && lower >= 0 {
			found = append(found, [4]PageRule{left, right, across[upper], across[lower]})
		}
	}
	return found
}

func joinsSides(line, left, right PageRule, end float64) bool {
	return math.Abs(line.Left-left.Left) < cornerGap && math.Abs(line.Right-right.Right) < cornerGap &&
		end >= line.Top-cornerGap && end <= line.Bottom+cornerGap
}

// enclosed is the formula with the most signs between two sides.
func enclosed(formulas formulaGlyphs, left, right PageRule) (int, bool) {
	best, most, least, greatest := 0, 0, 0.0, 0.0
	for _, number := range formulas.order {
		count, first, last := 0, math.Inf(1), math.Inf(-1)
		for _, sign := range formulas.own[number] {
			middle := sign.Left + sign.Right
			if middle >= 2*left.Left && middle <= 2*right.Right && sign.Line >= left.Top && sign.Line <= left.Bottom {
				count, first, last = count+1, math.Min(first, sign.Left), math.Max(last, sign.Right)
			}
		}
		if count > most {
			best, most, least, greatest = number, count, first, last
		}
	}
	return best, most > 0 && least-left.Left < sidePadding && right.Right-greatest < sidePadding
}
