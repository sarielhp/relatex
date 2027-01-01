package tablemodel

import "github.com/sarielhp/relatex/internal/rubynum"

// TableRecords holds the document fields used when serializing a validated table.
type TableRecords struct {
	// sides are the printed rooms beside the cells' text, read when first asked for (sideroom.go).
	sides sideSpaces
	// turns are the turned texts of the cells, read when first asked for (cellturn.go).
	turns map[any]CellTurn
	// starts are the places where the cells' lines begin, read when first asked for (cellindent.go).
	starts map[any][]float64
	// places are the printed places of the cells in their rows, read when first asked for (printedplace.go).
	places map[any]PrintedPlace
	Grid   map[string]any
	cells  map[string]cellRecord
}

type cellRecord struct {
	model  *Cell
	fields map[string]any
}

// Cell IDs are local to a grid. Pair its decoded cells with their records in input order.
func newTableRecords(grid *Grid, raw map[string]any) *TableRecords {
	records := &TableRecords{Grid: raw, cells: make(map[string]cellRecord, len(grid.Cells))}
	for index, cell := range grid.Cells {
		if cell.ID == "" {
			continue
		}
		records.cells[cell.ID] = cellRecord{model: cell, fields: records.CellRecordAt(index)}
	}
	return records
}

// CellRecord returns the original fields associated with a cell id.
func (t *TableRecords) CellRecord(id string) map[string]any { return t.cells[id].fields }

// CellRecordAt returns the original record in grid order, for reporting on that record.
func (t *TableRecords) CellRecordAt(index int) map[string]any {
	cells, ok := t.Grid["cells"].([]any)
	if !ok || index < 0 || index >= len(cells) {
		return nil
	}
	record, _ := cells[index].(map[string]any)
	return record
}

// RecordCell returns the decoded cell corresponding to CellRecord.
func (t *TableRecords) RecordCell(id string) *Cell { return t.cells[id].model }

// BrowserGridRecord encodes the grid metadata carried by the HTML table.
func (t *TableRecords) BrowserGridRecord(layout *Layout) map[string]any {
	result := map[string]any{
		"schema_version":   Version,
		"row_count":        layout.Model.Data.RowCount,
		"column_count":     layout.Model.Data.ColumnCount,
		"width_sp":         rubynum.Sum(layout.ColumnWidths),
		"column_widths_sp": layout.ColumnWidths,
		"row_heights_sp":   layout.RowHeights,
	}
	for _, name := range []string{"sections", "body_rows", "header_rows", "footer_rows"} {
		if value, ok := t.Grid[name]; ok {
			result[name] = value
		}
	}
	return result
}

var browserCellFields = []string{"id", "row", "column", "rowspan", "colspan", "alignment", "vertical_align", "padding_sp", "wrap", "role"}

// BrowserCellRecord encodes the metadata carried by an HTML table cell.
func (t *TableRecords) BrowserCellRecord(cell *Cell) map[string]any {
	raw := t.CellRecord(cell.ID)
	result := map[string]any{}
	for _, name := range browserCellFields {
		if value, ok := raw[name]; ok {
			result[name] = value
		}
	}
	result["alignment"] = fetchOr(raw, "alignment", "l")
	result["vertical_align"] = fetchOr(raw, "vertical_align", "top")
	result["padding_sp"] = fetchOr(raw, "padding_sp", int64(0))
	result["wrap"] = fetchOr(raw, "wrap", true)
	return result
}

// BrowserRecord encodes the rule segment with the id used in the HTML inventory.
func (r RuleSegment) BrowserRecord() map[string]any {
	result := segmentDigestMap(r)
	result["id"] = r.ID
	return result
}
