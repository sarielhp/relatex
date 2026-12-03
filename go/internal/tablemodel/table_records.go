package tablemodel

import stdmaps "maps"

// ReadDisplayedTable validates the grid as shown on the page, splitting cells at printed row breaks.
func ReadDisplayedTable(root string, raw, nodes map[string]any) (*Table, *TableRecords, error) {
	grid, err := displayedGridRecord(raw)
	if err != nil {
		return nil, nil, err
	}
	return ReadTable(root, grid, nodes)
}

func displayedGridRecord(grid map[string]any) (map[string]any, error) {
	parsed, err := DecodeGrid(grid)
	if err != nil {
		return nil, err
	}
	shown, cut := DisplayGrid(parsed)
	if !cut {
		return grid, nil
	}
	records := newTableRecords(parsed, grid)
	cells := make([]any, 0, len(shown.Cells))
	for _, cell := range shown.Cells {
		if cell.ContinuedFrom != "" {
			filler := stdmaps.Clone(records.CellRecord(cell.ContinuedFrom))
			filler["id"] = cell.ID
			filler["row"] = cell.Row
			filler["rowspan"] = cell.Rowspan
			filler["content"] = []any{}
			cells = append(cells, filler)
			continue
		}
		orig := records.CellRecord(cell.ID)
		if orig["rowspan"] != cell.Rowspan {
			cloned := stdmaps.Clone(orig)
			cloned["rowspan"] = cell.Rowspan
			cells = append(cells, cloned)
			continue
		}
		cells = append(cells, orig)
	}
	out := stdmaps.Clone(grid)
	out["cells"] = cells
	return out, nil
}

// Record encodes a classic grid for document and browser records.
func (g *ClassicGrid) Record() map[string]any {
	rows := make([]any, len(g.Rows))
	for y, row := range g.Rows {
		line := make([]any, len(row))
		for x, cell := range row {
			cm := map[string]any{
				"text":         cell.Text,
				"width_sp":     cell.WidthSP,
				"height_sp":    cell.HeightSP,
				"depth_sp":     cell.DepthSP,
				"font_size_sp": cell.FontSizeSP,
				"borders":      borderRecords(cell.Borders, verticalBorderRecord),
			}
			if cell.HasRuns {
				runs := make([]any, len(cell.Runs))
				for rIdx, run := range cell.Runs {
					rm := map[string]any{"text": run.Text}
					if run.HasStyle {
						rm["style"] = run.Style
					}
					runs[rIdx] = rm
				}
				cm["runs"] = runs
			}
			line[x] = cm
		}
		rows[y] = line
	}
	return map[string]any{
		"preamble":           g.Preamble,
		"width_sp":           g.WidthSP,
		"rows":               rows,
		"horizontal_borders": borderRecords(g.HorizontalBorders, horizontalBorderRecord),
	}
}

func borderRecords[B any](borders []B, encode func(B) map[string]any) []any {
	out := make([]any, len(borders))
	for index, border := range borders {
		out[index] = encode(border)
	}
	return out
}

func verticalBorderRecord(b VerticalBorder) map[string]any {
	return map[string]any{"x": b.X, "width": b.Width, "height": b.Height, "depth": b.Depth}
}

func horizontalBorderRecord(b HorizontalBorder) map[string]any {
	return map[string]any{"after_row": b.AfterRow, "width": b.Width, "height": b.Height, "depth": b.Depth}
}

func normalizedTableRecord(grid *Grid, published *ClassicGrid, raw map[string]any) map[string]any {
	cells := make([]any, 0, len(grid.Cells))
	index := 0
	for _, row := range published.Rows {
		for _, classic := range row {
			cell := grid.Cells[index]
			index++
			fields := map[string]any{
				"id": cell.ID, "row": cell.Row, "column": cell.Column,
				"rowspan": cell.Rowspan, "colspan": cell.Colspan,
				"alignment": cell.Alignment, "vertical_align": cell.VerticalAlign,
				"width_sp": classic.WidthSP, "height_sp": classic.HeightSP, "depth_sp": classic.DepthSP,
				"font_size_sp": classic.FontSizeSP, "borders": borderRecords(classic.Borders, verticalBorderRecord),
				"content": textSpansRecord(cell.Content),
			}
			cells = append(cells, fields)
		}
	}
	return map[string]any{
		"schema_version": Version, "source_version": grid.SourceVersion,
		"row_count": grid.RowCount, "column_count": grid.ColumnCount, "width_sp": grid.WidthSP,
		"cells": cells, "horizontal_borders": raw["horizontal_borders"],
	}
}

func textSpansRecord(spans []InlineSpan) []any {
	content := make([]any, 0, len(spans))
	for _, span := range spans {
		fields := map[string]any{"type": span.Type, "text": span.Text}
		if span.HasStyle {
			fields["style"] = span.Style
		}
		content = append(content, fields)
	}
	return content
}

func headerIndexRecord(indices []int64) []any {
	record := make([]any, len(indices))
	for i, index := range indices {
		record[i] = index
	}
	return record
}
