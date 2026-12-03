package paintmodel

import "github.com/sarielhp/relatex/internal/tablemodel"

// GridInk holds the collector's text inks for a table.
type GridInk struct {
	table string
	cells []gridInkCell
}

// Table returns the grid's sole text ink, or an empty string for the default.
func (g GridInk) Table() string { return g.table }

// Color returns the table's ink as a browser computed color.
func (g GridInk) Color() (string, error) { return tableColorFromInk(g.table) }

// Inks returns the grid's table and per-cell inks for PDF atom matching.
func (g GridInk) Inks() *Inks { return inksFromCells(g.table, g.cells) }

// RichGrid reports whether the grid carries the rich table version.
func RichGrid(grid any) bool {
	record, ok := grid.(map[string]any)
	return ok && record["schema_version"] == tablemodel.Version
}

// ReadGridInk decodes the printed text colors of a rich grid.
func ReadGridInk(grid any) (GridInk, error) {
	if !RichGrid(grid) {
		return GridInk{}, nil
	}
	record, ok := grid.(map[string]any)
	if !ok {
		return GridInk{}, nil
	}
	var read recordReader
	var cells []gridInkCell
	for _, value := range optionalList(&read, record["cells"]) {
		cell := recordValue(&read, value)
		number, numbered := cell["source_cell"].(int64)
		decoded := gridInkCell{sourceCell: number, numbered: numbered}
		for _, item := range optionalList(&read, cell["content"]) {
			span := recordValue(&read, item)
			if _, text := span["text"].(string); text {
				ink, _ := span["color"].(string)
				decoded.colors = append(decoded.colors, ink)
			}
		}
		cells = append(cells, decoded)
	}
	if read.err != nil {
		return GridInk{}, read.err
	}
	return GridInk{table: tableInkOfCells(cells), cells: cells}, nil
}

func optionalList(read *recordReader, value any) []any {
	if value == nil {
		return nil
	}
	if object, ok := value.(map[string]any); ok && len(object) == 0 {
		return nil
	}
	return readValue[[]any](read, value, "an array")
}
