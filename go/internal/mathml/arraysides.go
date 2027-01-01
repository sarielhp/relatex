package mathml

import (
	"math"
	"slices"
)

// The room at the sides of lines set over each other. TeX sets \arraycolsep, 5 pt, on both sides of an array of one column, and nothing beside the
// lines of a \substack or a gathered; the collector's MathML has the same table for both. What tells them apart in print is the sign after the lines.

// arraySides is less than TeX leaves beside an array, and more than the space before a relation, in bp.
const arraySides = 4.5

// nextReach is how far above the lines, in sizes of their letters, the line of the sign after them may be: they may stand under an operator.
const nextReach = 3

// closeSides is whether the next sign of the formula stands right behind the rows of an array of one column.
func (r *arrayReader) closeSides(array *Node, printed []printedRow) bool {
	rows := array.Elements()
	if slices.ContainsFunc(rows, func(row *Node) bool { return len(row.Elements()) != 1 }) {
		return false
	}
	if r.kerned(array) {
		return false
	}
	first, last := printed[0].first, printed[len(printed)-1].last
	right := math.Inf(-1)
	for _, glyph := range r.glyphs[first : last+1] {
		right = max(right, glyph.Right)
	}
	at := r.glyphAfter(rows)
	if at <= last {
		return false
	}
	next := r.glyphs[at]
	space := next.Left - right
	above := printed[0].y - float64(nextReach*printed[0].size)
	return next.Page == printed[0].page && next.Right > next.Left && next.Y > above && space > -sameLine && space < arraySides
}

// glyphAfter is the glyph of the first character of the formula behind the rows, -1 for none.
func (r *arrayReader) glyphAfter(rows []*Node) int {
	behind := false
	for index, character := range r.characters {
		within := slices.ContainsFunc(character.rows, func(row *Node) bool { return slices.Contains(rows, row) })
		if behind && !within {
			return r.matched[index]
		}
		behind = behind || within
	}
	return -1
}

// kerned is whether the formula takes the space of the column back itself, as a matrix does: it writes a negative space on both sides.
func (r *arrayReader) kerned(array *Node) bool {
	found := false
	eachPath(r.root, func(node *Node, _ string) {
		parts := node.Elements()
		at := slices.Index(parts, array)
		found = found || at >= 0 && at+1 < len(parts) && parts[at+1].Name == "mspace" && length(parts[at+1], "width") < 0
	})
	return found
}
