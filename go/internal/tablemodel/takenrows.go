package tablemodel

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// A class can print an empty row and take its height back with a negative space (AASTeX's \hline\hline\noalign{\vskip-9pt}, the
// \\[-1.8ex] of stargazer): the row holds only the room the print leaves of it, and lies between no two rules.

// markTakenRows sets the printed height of each row of the fragment without a sign in it whose height the row below takes back: the
// room from the row above, or from a rule printed over the row, to the row below.
func markTakenRows(fragment *NativeFragment, glyphs any) {
	inked := map[any]bool{}
	for glyph := range records(glyphs) {
		inked[glyph["cell"]] = true
	}
	if len(inked) == 0 {
		return // a record without signs tells of no row that it is empty
	}
	extents := rowExtents(fragment)
	for index, row := range fragment.Rows[:max(len(fragment.Rows)-1, 0)] {
		top, bottom, below := extents[index][0], extents[index][1], extents[index+1][0]
		if row.Noalign || below > bottom-pairQuantum || !emptyRow(row, inked) {
			continue
		}
		if index > 0 {
			above := extents[index-1][1]
			if fragment.Rows[index-1].TakenSP != nil {
				above = min(above, extents[index][0])
			}
			top = max(top, above)
		}
		below = aboveRules(fragment.Rules, top, below)
		for _, rule := range fragment.Rules {
			top = max(top, ruleOver(rule, extents[index][0], below))
		}
		row.TakenSP = new(max(below-top, 1))
	}
}

// aboveRules is where the room of an empty row ends that has a rule right on the row below it (\[-0.2cm] \hline): at the upper side of that
// rule, and of the one right on it.
func aboveRules(rules []*NativeRule, top, below float64) float64 {
	for _, rule := range slices.Backward(rules) {
		if len(rule.RectSP) != 4 {
			continue
		}
		from, thickness := rubynum.Float(rule.RectSP[1]), rubynum.Float(rule.RectSP[3])
		if from > top && thickness < rubynum.Float(rule.RectSP[2]) && math.Abs(from+thickness-below) <= pairQuantum {
			below = from
		}
	}
	return below
}

// ruleOver is the lower side of a horizontal rule printed between the heights top and below, or top.
func ruleOver(rule *NativeRule, top, below float64) float64 {
	if len(rule.RectSP) != 4 {
		return top
	}
	from, thickness := rubynum.Float(rule.RectSP[1]), rubynum.Float(rule.RectSP[3])
	if thickness >= rubynum.Float(rule.RectSP[2]) || from < top || from+thickness > below+pairQuantum {
		return top
	}
	return from + thickness
}

func emptyRow(row *NativeRow, inked map[any]bool) bool {
	for _, entry := range row.Cells {
		if inked[entry.Cell] {
			return false
		}
	}
	return len(row.Cells) > 0
}
