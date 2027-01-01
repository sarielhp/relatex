package pageverify

import (
	"math"
	"slices"
)

// The lines of a grid, a Young diagram or an array with lines on all sides: those that stand far from every sign
// are the formula's by the lines they touch.

// gridJoin is how far apart, in bp, two lines of a grid that touch are at most.
const gridJoin = 0.6

// leastGrid: a drawing of fewer lines has no closed cell.
const leastGrid = 4

// gridLines adds to the lines that have an owner those of the same drawing that have none. A drawing with a line of
// two formulas, or with a sign of something else inside, is a table's or a figure's and adds none.
// A line with the ends of one of the formula's is the other side of a cell when only the formula stands between them.
func gridLines(found []ownedRule, rules []PageRule, formulas formulaGlyphs, loose []glyph) []ownedRule {
	owner := map[PageRule]int{}
	for _, own := range found {
		owner[own.rule] = own.number
	}
	if len(owner) == 0 || len(owner) == len(rules) {
		return found
	}
	found = otherSides(found, rules, owner, formulas, loose)
	seen := map[PageRule]bool{}
	for _, own := range slices.Clone(found) {
		if seen[own.rule] {
			continue
		}
		drawing := drawingOf(own.rule, rules)
		alone := true
		for _, rule := range drawing {
			seen[rule] = true
			number, owned := owner[rule]
			alone = alone && (!owned || number == own.number)
		}
		if !alone || len(drawing) < leastGrid || holdsOther(around(drawing), own.number, formulas, loose) {
			continue
		}
		for _, rule := range drawing {
			if _, owned := owner[rule]; !owned {
				owner[rule] = own.number
				found = append(found, ownedRule{own.number, rule})
			}
		}
	}
	return found
}

// otherSides adds the other side of each cell of which one side has an owner.
func otherSides(found []ownedRule, rules []PageRule, owner map[PageRule]int, formulas formulaGlyphs, loose []glyph) []ownedRule {
	for at := 0; at < len(found); at++ {
		own := found[at]
		for _, rule := range rules {
			if _, owned := owner[rule]; !owned && sameEnds(own.rule, rule) && holdsOnly(around([]PageRule{own.rule, rule}), own.number, formulas, loose) {
				owner[rule] = own.number
				found = append(found, ownedRule{own.number, rule})
			}
		}
	}
	return found
}

// drawingOf is the lines reached from this one over lines that touch.
func drawingOf(first PageRule, rules []PageRule) []PageRule {
	drawing := []PageRule{first}
	in := map[PageRule]bool{first: true}
	for at := 0; at < len(drawing); at++ {
		one := drawing[at]
		for _, other := range rules {
			if !in[other] && one.Left <= other.Right+gridJoin && other.Left <= one.Right+gridJoin &&
				one.Top <= other.Bottom+gridJoin && other.Top <= one.Bottom+gridJoin {
				in[other] = true
				drawing = append(drawing, other)
			}
		}
	}
	return drawing
}

func around(drawing []PageRule) box {
	found := box{left: math.Inf(1), top: math.Inf(1), right: math.Inf(-1), bottom: math.Inf(-1)}
	for _, rule := range drawing {
		found.left, found.top = math.Min(found.left, rule.Left), math.Min(found.top, rule.Top)
		found.right, found.bottom = math.Max(found.right, rule.Right), math.Max(found.bottom, rule.Bottom)
	}
	return found
}

// sameEnds is whether two lines across are the upper and the lower side of one cell.
func sameEnds(one, other PageRule) bool {
	return one.Right-one.Left > one.Bottom-one.Top && other.Right-other.Left > other.Bottom-other.Top &&
		math.Abs(one.Left-other.Left) < gridJoin && math.Abs(one.Right-other.Right) < gridJoin
}

// holdsOnly is whether signs of the formula stand in the box, and nothing else.
func holdsOnly(cell box, number int, formulas formulaGlyphs, loose []glyph) bool {
	return slices.ContainsFunc(formulas.own[number], cell.holds) && !holdsOther(cell, number, formulas, loose)
}

func (b box) holds(sign glyph) bool {
	across, down := sign.Left+sign.Right, sign.Top+sign.Bottom
	return across > 2*b.left && across < 2*b.right && down > 2*b.top && down < 2*b.bottom
}

func holdsOther(drawing box, number int, formulas formulaGlyphs, loose []glyph) bool {
	if slices.ContainsFunc(loose, drawing.holds) {
		return true
	}
	for other, signs := range formulas.own {
		if other != number && slices.ContainsFunc(signs, drawing.holds) {
			return true
		}
	}
	return false
}
