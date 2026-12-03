package typstsource

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func reqInt(value *int64, name string) int {
	if value == nil {
		lookupFail(fmt.Sprintf("key not found: %q", name))
	}
	return int(*value)
}

func (e *exporter) table(grid *paperdoc.Grid) string {
	if grid == nil {
		lookupFail(`key not found: "grid"`)
	}
	columns := reqInt(grid.ColumnCount, "column_count")
	cells := slices.Clone(grid.Cells)
	sort.SliceStable(cells, func(a, b int) bool {
		rowA, rowB := reqInt(cells[a].Row, "row"), reqInt(cells[b].Row, "row")
		if rowA != rowB {
			return rowA < rowB
		}
		return reqInt(cells[a].Column, "column") < reqInt(cells[b].Column, "column")
	})
	header := len(grid.HeaderRows)
	rows := e.tableRows(cells, columns, header)
	return fmt.Sprintf("#table(\n  columns: %d, align: (%s,), stroke: none,\n  table.hline(),\n  %s\n  table.hline(),\n)", columns,
		strings.Join(tableAlignments(cells, columns), ", "), strings.Join(rows, "\n  "))
}

func tableAlignments(cells []*paperdoc.Cell, columns int) []string {
	result := make([]string, columns)
	for column := range columns {
		var cell *paperdoc.Cell
		for _, item := range cells {
			if reqInt(item.Column, "column") == column && reqInt(item.Colspan, "colspan") == 1 && ptrText(item.Role) != "header" {
				cell = item
				break
			}
		}
		if cell == nil {
			for _, item := range cells {
				if reqInt(item.Column, "column") == column {
					cell = item
					break
				}
			}
		}
		alignment := ""
		if cell != nil {
			alignment = prefix(ptrText(cell.Alignment), 1)
		}
		found, ok := cellAlignments[alignment]
		if !ok {
			found = "left"
		}
		result[column] = found
	}
	return result
}

// tableRows: a short row is padded: Typst would flow the next row's cells into it.
func (e *exporter) tableRows(cells []*paperdoc.Cell, columns, header int) []string {
	covered := map[int]int{}
	groups := map[int][]*paperdoc.Cell{}
	order := []int{}
	for _, cell := range cells {
		row := reqInt(cell.Row, "row")
		if _, ok := groups[row]; !ok {
			order = append(order, row)
		}
		groups[row] = append(groups[row], cell)
	}
	sort.Ints(order)
	lines := []string{}
	for _, row := range order {
		used := covered[row]
		for _, cell := range groups[row] {
			used += reqInt(cell.Colspan, "colspan")
		}
		for _, cell := range groups[row] {
			for offset := 1; offset < reqInt(cell.Rowspan, "rowspan"); offset++ {
				covered[row+offset] += reqInt(cell.Colspan, "colspan")
			}
		}
		parts := []string{}
		for _, cell := range groups[row] {
			parts = append(parts, e.tableCell(cell))
		}
		for range max(columns-used, 0) {
			parts = append(parts, "[]")
		}
		line := strings.Join(parts, ", ")
		if row == header && header > 0 {
			lines = append(lines, "table.hline(),\n  "+line+",")
		} else {
			lines = append(lines, line+",")
		}
	}
	return lines
}

func (e *exporter) tableCell(cell *paperdoc.Cell) string {
	text := e.nested(func() string { return e.cellText(cell) })
	if cell.ID != nil {
		text = e.anchorsOf(e.labelsByTarget[*cell.ID], "") + text
	}
	spans := []string{}
	if colspan := reqInt(cell.Colspan, "colspan"); colspan > 1 {
		spans = append(spans, fmt.Sprintf("colspan: %d", colspan))
	}
	if rowspan := reqInt(cell.Rowspan, "rowspan"); rowspan > 1 {
		spans = append(spans, fmt.Sprintf("rowspan: %d", rowspan))
	}
	if len(spans) == 0 {
		return "[" + text + "]"
	}
	return "table.cell(" + strings.Join(spans, ", ") + ")[" + text + "]"
}
