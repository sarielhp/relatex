package browser

import (
	"math"

	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A column has its printed width, or, where the page's letters need more, exactly the width of its widest entry that does not break
// with the printed space beside it. A cell across several columns widens them only as far as it needs.

// roomNeed is what a cell needs of the columns it stands in, in pixels.
type roomNeed struct {
	first, count int
	width        float64
}

// roomNeeds are the needs of the shown cells: none of a cell whose text stands out of it in print.
func (r *richCheck) roomNeeds(rows []any, shown []tablemodel.DisplayRow) []roomNeed {
	var needs []roomNeed
	for index, value := range rows {
		cells := readRow(value).cells.list()
		rejectIf(len(cells) != len(shown[index].Cells), "Browser changed rich table cell count")
		for place, placed := range shown[index].Cells {
			if r.records.StandsOut(r.records.CellRecord(placed.ID)) {
				continue
			}
			width := number(readCellStyle(readCell(cells[place]).rich.required()).needs.required())
			needs = append(needs, roomNeed{int(placed.Column), int(placed.Colspan), width})
		}
	}
	return needs
}

// verifyColumns checks the columns' widths, which the cells and the table are measured against.
func (r *richCheck) verifyColumns(columns []any, needs []roomNeed) {
	rejectIf(len(columns) != len(r.layout.ColumnWidths), "Browser changed rich table columns")
	r.widths = make([]float64, len(columns))
	least := make([]float64, len(columns))
	for index, value := range columns {
		column, width := asMap(value), r.layout.ColumnWidths[index]
		expectEqual(fetch(column, "width_sp"), width, "Browser changed declared column width")
		r.widths[index], least[index] = number(readField(column, "width").required()), r.shownWidth(width)
	}
	if r.listWidth == 0 {
		for _, need := range needs {
			if need.count == 1 {
				least[need.first] = math.Max(least[need.first], need.width)
			}
		}
	}
	for index, value := range columns {
		expected := least[index]
		if r.widths[index] > expected && r.heldBySpan(needs, index) {
			expected = r.widths[index]
		}
		richMeasure(readField(asMap(value), "width"), expected, tolerance)
	}
	for _, need := range needs {
		if r.listWidth == 0 && r.across(need.first, need.count)+tolerance < need.width {
			fail("Browser cut a rich table cell (%s px for %s)", toS(roundFloat(r.across(need.first, need.count), 4)), toS(roundFloat(need.width, 4)))
		}
	}
}

// heldBySpan is whether a column is as wide as a cell across several columns needs it, and no wider.
func (r *richCheck) heldBySpan(needs []roomNeed, column int) bool {
	for _, need := range needs {
		if need.count > 1 && need.first <= column && column < need.first+need.count &&
			math.Abs(r.across(need.first, need.count)-need.width) <= tolerance {
			return true
		}
	}
	return false
}

// across is the width of columns side by side; a list of text has the page's.
func (r *richCheck) across(first, count int) float64 {
	if r.listWidth > 0 {
		return r.listWidth
	}
	total := 0.0
	for _, width := range r.widths[first : first+count] {
		total += width
	}
	return total
}

// verifyWidth: a table is as wide as its columns; a list of text has the page's width at most, and its column and cells have the table's.
func (r *richCheck) verifyWidth(table tableObservation, flowing bool) {
	if !flowing {
		return
	}
	r.listWidth = number(table.width.required())
	rejectIf(r.listWidth <= 0 || r.listWidth > pagePixels+tolerance, "Browser shows a list of text wider than the page")
}

// verifyPlace checks where a cell's content stands in its row, as the print has it.
func (r *richCheck) verifyPlace(rich cellStyleObservation, cell map[string]any) {
	place, vertical, lead := r.records.PlaceOf(cell), fetchOr(cell, "vertical_align", "top"), 0.0
	switch {
	case place.Middle:
		vertical = "middle"
	case place.LeadSP > 0 && tablemodel.LeadIn(cell, r.cellPart) != "":
		lead = r.scale.pixels(place.LeadSP)
	}
	if !equalValues(rich.verticalAlign.raw, vertical) {
		fail("Browser changed rich cell alignment: %v, expected %v", rich.verticalAlign.raw, vertical)
	}
	richMeasure(rich.lead, lead, tolerance)
}

// cellPart is the type of a block of a cell and the span it starts with.
func (r *richCheck) cellPart(id string) (kind string, start int64) {
	node := asMap(r.nodes[id])
	kind, _ = node["type"].(string)
	if places := asList(node["range"]); len(places) > 0 {
		start = int64(number(places[0]))
	}
	return kind, start
}

func (r *richCheck) printedWidth() float64 { return r.scale.pixels(rubynum.Sum(r.layout.ColumnWidths)) }
