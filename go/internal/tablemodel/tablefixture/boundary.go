package tablefixture

// Grid builds a rich grid of rows of cells with the rules given as a legacy map[string]any.
func Grid(rows [][]Cell, rules []Rule) map[string]any {
	return fixtureGridToMap(BuildGrid(rows, rules))
}

// Span is a table_grid span holding the grid, as a paragraph's content lists it.
func Span(id string, grid map[string]any) map[string]any {
	return map[string]any{"type": "table_grid", "id": id, "grid": grid}
}

func fixtureGridToMap(grid *FixtureGrid) map[string]any {
	widths := make([]any, len(grid.ColumnWidthsSP))
	for index, w := range grid.ColumnWidthsSP {
		widths[index] = w
	}
	cells := make([]any, len(grid.Cells))
	for index, cell := range grid.Cells {
		cells[index] = fixtureCellToMap(cell)
	}
	fragments := make([]any, len(grid.NativeFragments))
	for index, frag := range grid.NativeFragments {
		fragments[index] = fixtureFragmentToMap(frag)
	}
	return map[string]any{
		"schema_version":   grid.SchemaVersion,
		"row_count":        grid.RowCount,
		"column_count":     grid.ColumnCount,
		"column_widths_sp": widths,
		"width_sp":         grid.WidthSP,
		"cells":            cells,
		"native_fragments": fragments,
	}
}

func fixtureCellToMap(cell FixtureCell) map[string]any {
	content := make([]any, len(cell.Content))
	for index, span := range cell.Content {
		if span.Type == "table_grid" {
			content[index] = Span(span.Node, fixtureGridToMap(span.Grid))
			continue
		}
		if span.Type == "math" {
			content[index] = map[string]any{"type": "math", "node": span.Node}
			continue
		}
		item := map[string]any{"type": span.Type, "text": span.Text}
		if span.Style != nil {
			item["style"] = map[string]any{
				"source":    span.Style.Source,
				"font_id":   span.Style.FontID,
				"font_name": span.Style.FontName,
				"size_sp":   span.Style.SizeSP,
				"encoding":  span.Style.Encoding,
				"family":    span.Style.Family,
				"series":    span.Style.Series,
				"shape":     span.Style.Shape,
				"generic":   span.Style.Generic,
			}
		}
		content[index] = item
	}
	return map[string]any{
		"id":             cell.ID,
		"row":            cell.Row,
		"column":         cell.Column,
		"rowspan":        cell.Rowspan,
		"colspan":        cell.Colspan,
		"content":        content,
		"role":           cell.Role,
		"alignment":      cell.Alignment,
		"vertical_align": cell.VerticalAlign,
		"padding_sp":     cell.PaddingSP,
		"wrap":           cell.Wrap,
		"source_cell":    cell.SourceCell,
		"width_sp":       cell.WidthSP,
		"height_sp":      cell.HeightSP,
		"depth_sp":       cell.DepthSP,
	}
}

func fixtureFragmentToMap(frag FixtureFragment) map[string]any {
	rows := make([]any, len(frag.Rows))
	for index, row := range frag.Rows {
		entries := make([]any, len(row.Cells))
		for cIdx, entry := range row.Cells {
			entries[cIdx] = map[string]any{"cell": entry.Cell, "left": entry.Left}
		}
		rows[index] = map[string]any{
			"row":       row.Row,
			"origin_sp": []any{row.OriginSP[0], row.OriginSP[1]},
			"height":    row.Height,
			"depth":     row.Depth,
			"cells":     entries,
		}
	}
	rules := make([]any, len(frag.Rules))
	for index, rule := range frag.Rules {
		rules[index] = map[string]any{
			"rect_sp": []any{rule.RectX, rule.RectY, rule.Width, rule.Height},
			"math":    rule.Math,
			"in_row":  rule.InRow,
		}
	}
	return map[string]any{"page": frag.Page, "rows": rows, "rules": rules}
}
