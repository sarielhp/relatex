package typsttables

import (
	"fmt"
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// rowGaps is the space LaTeX left between a row and the row before it on the same page, in points, by the lower row.
func rowGaps(grid *paperdoc.Grid) map[int]float64 {
	gaps := map[int]float64{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		rows := printedRows(fragment)
		for index := 1; index < len(rows); index++ {
			upper, lower := rows[index-1], rows[index]
			gap := lower.top - upper.bottom
			if _, known := gaps[lower.row]; !known && lower.row == upper.row+1 && gap >= 0 {
				gaps[lower.row] = gap
			}
		}
	}
	return gaps
}

// onUpperRow measures the lines between two rows from one edge, the lower one of the upper row. The layout gives a line to the
// row that is nearer, so that two lines of one stack (\hline\noalign{\hrule height 1pt}) could be measured from two edges, and
// how far they stand apart was lost.
func onUpperRow(rules []tableRule, gaps map[int]float64) []tableRule {
	for index := range rules {
		rule := &rules[index]
		gap, known := gaps[rule.y]
		if !known || rule.axis != "horizontal" || rule.side != "top" {
			continue
		}
		rule.side = "bottom"
		rule.offset = round2(rule.offset + gap)
	}
	return rules
}

// contentWidths is how wide each cell is without the space \extracolsep puts after it, in points, by its source cell.
func contentWidths(grid *paperdoc.Grid) map[string]float64 {
	widths := map[string]float64{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		rows, _ := fragment["rows"].([]any)
		for _, entry := range rows {
			row, _ := entry.(map[string]any)
			cells, _ := row["cells"].([]any)
			for _, item := range cells {
				if cell, _ := item.(map[string]any); cell["cell"] != nil && cell["width"] != nil {
					widths[fmt.Sprint(cell["cell"])] = spPoints(cell["width"])
				}
			}
		}
	}
	return widths
}

// cellWidth is the width of the columns of a cell in the layout, in points; 0 where it has none.
func cellWidth(cell *paperdoc.Cell, layout *tablemodel.Layout) float64 {
	column, width := ReqInt(cell.Column, "column"), 0.0
	last := column + ReqInt(cell.Colspan, "colspan")
	if layout == nil || last > len(layout.ColumnWidths) {
		return 0
	}
	for _, own := range layout.ColumnWidths[column:last] {
		width += spPoints(own)
	}
	return width
}

// afterCells puts a vertical line at the end of a cell on the edge after it. In a tabular* the space of \extracolsep comes
// after the line, and the layout, which measures from the nearest edge of the stretched columns, has the line after a narrow
// column at its left (c|cccccc, papers3/0564).
func afterCells(rules []tableRule, grid *paperdoc.Grid, cells []*paperdoc.Cell, layout *tablemodel.Layout) []tableRule {
	widths := contentWidths(grid)
	for index := range rules {
		rule := &rules[index]
		if rule.axis != "vertical" || rule.side != "left" || rule.offset <= 0 || rule.bars != nil {
			continue
		}
		at := slices.IndexFunc(cells, func(cell *paperdoc.Cell) bool {
			row := ReqInt(cell.Row, "row")
			return ReqInt(cell.Column, "column") == rule.y && row <= rule.start && rule.start < row+ReqInt(cell.Rowspan, "rowspan")
		})
		if at < 0 {
			continue
		}
		cell := cells[at]
		if width := widths[fmt.Sprint(cell.Extra["source_cell"])]; width > 0 && math.Abs(width-rule.offset) < rule.offset {
			rule.y += ReqInt(cell.Colspan, "colspan")
			rule.side = "right"
			rule.offset = round2(rule.offset - cellWidth(cell, layout))
		}
	}
	return rules
}
