package html

import (
	"slices"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A line between two rows (\hline) belongs to the upper one and lies below its edge, where the ground of a cell in the next row, painted
// later, would cover it (papers4/1086, Table 1). A line between two cells ends at the edge of the left one, half a pixel wide, and the ground
// of the right one covers it at some widths. Such a row is painted over the next one, and such a cell over its right neighbour; all others
// stand in the order of the page.

// paintOrder is the style that puts each row of a table and each of its cells over or under its neighbours.
type paintOrder struct {
	rows  []string
	cells map[string]string
	// table keeps the order inside the table, so that no row is painted over the buttons of the page.
	table string
}

func paintOrderOf(layout *tablemodel.Layout, shown []tablemodel.DisplayRow) paintOrder {
	order := paintOrder{rows: make([]string, len(shown)), cells: map[string]string{}}
	reaching, grounds := htmlkit.RulesBelow(layout), make([]bool, len(layout.RowHeights))
	for _, cell := range layout.Model.Data.Cells {
		grounds[cell.Row] = grounds[cell.Row] || hasGround(layout, cell)
	}
	levels := paintLevels(len(shown), func(index int) bool { return reaching[shown[index].Row] && grounds[shown[index+1].Row] })
	for _, entry := range shown {
		order.addCells(layout, entry.Cells)
	}
	if len(order.cells) == 0 && slices.Max(append(levels, 0)) == 0 {
		return order
	}
	for index, level := range levels {
		order.rows[index] = ";position:relative;z-index:" + itoa(level) // a row without a level would mix its cells with those of the others
	}
	order.table = "isolation:isolate;"
	return order
}

// addCells orders the cells of one row.
func (o *paintOrder) addCells(layout *tablemodel.Layout, cells []*tablemodel.Cell) {
	levels := paintLevels(len(cells), func(index int) bool {
		ruled := slices.ContainsFunc(layout.RulesFor(cells[index]), func(rule tablemodel.RuleSegment) bool {
			return !rule.AreaFill && rule.Axis == "vertical" && rule.Side == "right"
		})
		return ruled && hasGround(layout, cells[index+1])
	})
	for index, level := range levels {
		if level > 0 {
			o.cells[cells[index].ID] = "z-index:" + itoa(level) + ";"
		}
	}
}

// paintLevels are the levels of count neighbours, where over tells which of them is painted over the next one.
func paintLevels(count int, over func(index int) bool) []int {
	levels := make([]int, count)
	for index := count - 2; index >= 0; index-- {
		levels[index] = levels[index+1]
		if over(index) {
			levels[index]++
		}
	}
	return levels
}

// hasGround is whether a cell is painted: by \cellcolor and its like, or by a rule that fills an area.
func hasGround(layout *tablemodel.Layout, cell *tablemodel.Cell) bool {
	return cell.FillValid || slices.ContainsFunc(layout.RulesFor(cell), func(rule tablemodel.RuleSegment) bool { return rule.AreaFill })
}
