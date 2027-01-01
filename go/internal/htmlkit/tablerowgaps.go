package htmlkit

import (
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// RowGaps is the space in scaled points a rich table shows below each displayed row for the rules
// that stand clear of the rows, as booktabs sets them: the space the PDF leaves between the two
// rows, or, between the rows of two pages, what the rules around the break need. Without it a rule
// would run through the text of the next row. A single line along a row's edge needs none, and
// neither does the table's last row: rules outside the table are the scroll box's. Rows that print sets apart without any rule between
// them (\addlinespace, a \noalign{\vskip}) keep that space, unless one of them has a ground, which would be painted on.
func RowGaps(layout *tablemodel.Layout, shown []tablemodel.DisplayRow) []float64 {
	gaps := make([]float64, len(shown))
	printed := printedGaps(layout)
	below, above := ruleReaches(layout)
	for index := range max(len(shown)-1, 0) {
		row, next := shown[index].Row, shown[index+1].Row
		gap, same := printed[[2]int{row, next}]
		if below[row] == (ruleReach{}) && above[next] == (ruleReach{}) && gap >= leastRoom {
			gaps[index] = gap
			continue
		}
		if !below[row].clear && !above[next].clear {
			continue
		}
		if !same {
			gap = below[row].far + above[next].far
		}
		gaps[index] = max(gap, below[row].far, above[next].far)
	}
	return gaps
}

// RulesBelow tells the rows a rule at whose lower edge reaches out of them.
func RulesBelow(layout *tablemodel.Layout) []bool {
	below, _ := ruleReaches(layout)
	found := make([]bool, len(below))
	for row, reach := range below {
		found[row] = reach.far > 0
	}
	return found
}

// GapBelow is the gap below a cell of the displayed row at index: that of the last row it spans.
func GapBelow(gaps []float64, index int, cell *tablemodel.Cell) float64 {
	return gaps[min(index+int(cell.Rowspan), len(gaps))-1]
}

// printedGaps are the distances the PDF leaves between rows it prints one below the other.
func printedGaps(layout *tablemodel.Layout) map[[2]int]float64 {
	result := map[[2]int]float64{}
	for _, fragment := range layout.Model.Data.NativeFragments {
		if fragment == nil {
			continue
		}
		for index := 1; index < len(fragment.Rows); index++ {
			above, below := fragment.Rows[index-1], fragment.Rows[index]
			if len(above.OriginSP) == 0 || len(below.OriginSP) == 0 {
				continue
			}
			bottom := rubynum.Float(above.OriginSP[len(above.OriginSP)-1]) + rubynum.Float(above.Height) + rubynum.Float(above.Depth)
			key := [2]int{int(above.Row), int(below.Row)}
			result[key] = max(result[key], rubynum.Float(below.OriginSP[len(below.OriginSP)-1])-bottom)
		}
	}
	return result
}

// leastRoom is one point: the room between two rows that a reader sees.
const leastRoom = 65_536

// edgeSlack is the rounding of printed places in scaled points.
const edgeSlack = 2

// ruleReach is how far the horizontal rules at a row's edge reach out of it, and whether one of
// them needs room: it stands clear of the row, or is more than a single line.
type ruleReach struct {
	far   float64
	clear bool
	// ruled: any rule or ground is at the edge.
	ruled bool
}

// ruleReaches are the reaches below and above every row.
func ruleReaches(layout *tablemodel.Layout) (below, above []ruleReach) {
	below, above = make([]ruleReach, len(layout.RowHeights)), make([]ruleReach, len(layout.RowHeights))
	for _, cell := range layout.Model.Data.Cells {
		for _, rule := range layout.RulesFor(cell) {
			switch {
			case rule.AreaFill:
				below[cell.Row+cell.Rowspan-1].ruled, above[cell.Row].ruled = true, true
			case rule.Axis != "horizontal":
			case rule.Side == "bottom":
				below[cell.Row+cell.Rowspan-1].add(rubynum.Float(rule.OffsetSP), rule)
			default:
				above[cell.Row].add(-rubynum.Float(rule.OffsetSP), rule)
			}
		}
	}
	return below, above
}

// add counts a rule whose center line lies outward from the row's edge.
func (r *ruleReach) add(outward float64, rule tablemodel.RuleSegment) {
	r.ruled = true
	half := float64(rubynum.Float(rule.ThicknessSP) / 2)
	if outward+half <= edgeSlack {
		return
	}
	r.far = max(r.far, outward+half)
	r.clear = r.clear || outward-half > edgeSlack || rule.Look.Style == "double" || !RuleKeepsThickness(rule.ThicknessSP, rule.Look.Style)
}
