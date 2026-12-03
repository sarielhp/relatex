package tables

import "testing"

// printedRow is a native row of a fragment: its logical row index and its top on the page.
func printedRow(logical int64, top float64) *NativeRow {
	idx := logical
	return &NativeRow{RowIndex: &idx, OriginSP: []any{100.0, top}, Height: 700.0, Depth: 300.0,
		Cells: []*NativeRowCell{{Left: int64(0), HasLeft: true}}}
}

// A longtable prints its foot (logical row 5) under its last body row on a page, and the repeated head (row 0)
// above the next page's first body row. The grid is logical: a \multirow over body rows 1-4 spans them across the
// break, so the rules printed at the break end no cell; a rule between two consecutive body rows still does
// (papers/0161: \multirow{18} cut to its first page's rows).
func TestMultirowSpansAPageBreakInterruption(t *testing.T) {
	first := &NativeFragment{Rows: []*NativeRow{printedRow(0, 0), printedRow(1, 1000), printedRow(2, 2000), printedRow(5, 3000)},
		Rules: []*NativeRule{{RectSP: []any{100.0, 2995.0, 300.0, 10.0}, InRow: false, HasInRow: true}}}
	second := &NativeFragment{Rows: []*NativeRow{printedRow(0, 0), printedRow(3, 1000), printedRow(4, 2000)},
		Rules: []*NativeRule{{RectSP: []any{100.0, 995.0, 300.0, 10.0}, InRow: false, HasInRow: true}}}
	boundaries := []int64{0, 100, 300}
	group := &GridCell{Row: 1, Column: 0, Colspan: 1, Rowspan: 4}
	cutAtCrossingRules([]*GridCell{group}, []*NativeFragment{first, second}, boundaries)
	if group.Rowspan != 4 {
		t.Fatalf("rowspan %d, want 4 (TeX's span across the page break)", group.Rowspan)
	}
	inside := &NativeFragment{Rows: []*NativeRow{printedRow(1, 1000), printedRow(2, 2000)},
		Rules: []*NativeRule{{RectSP: []any{100.0, 1995.0, 300.0, 10.0}, InRow: false, HasInRow: true}}}
	cuts := cutAtCrossingRules([]*GridCell{group}, []*NativeFragment{inside}, boundaries)
	if len(cuts) != 1 || cuts[0].before != 4 || cuts[0].after != 1 {
		t.Fatalf("cuts %+v, want one: from 4 rows, ending at logical row 1", cuts)
	}
	if group.Rowspan != 1 {
		t.Fatalf("rowspan %d, want 1 (a full rule between consecutive rows ends it)", group.Rowspan)
	}
}

// edgeLayout is a two-column table whose second column is one \multirow cell over both rows.
func edgeLayout() *layout {
	cell := func(id string, row, column, rowspan int64) *GridCell {
		return &GridCell{ID: id, Row: row, Column: column, Rowspan: rowspan, Colspan: 1}
	}
	cells := map[string]*GridCell{"a": cell("a", 0, 0, 1), "m": cell("m", 0, 1, 2), "b": cell("b", 1, 0, 1)}
	return &layout{occupancy: [][]string{{"a", "m"}, {"b", "m"}}, cells: cells,
		columnWidths: []any{int64(100), int64(100)}}
}

// A longtable foot rule below the last row of a page spans a \multirow cell that continues on the
// next page; the same rule mid-page, with the next row on the page, still cuts the cell.
func TestHorizontalRuleAtPageEdgeSpansContinuedMultirow(t *testing.T) {
	pageEnd := &NativeFragment{Rows: []*NativeRow{printedRow(0, 0)}}
	if message, failed := rescue(func() { edgeLayout().horizontal(pageEnd, 100.0, 995.0, 200.0, 10.0) }); failed {
		t.Fatalf("rule at the page edge rejected: %s", message)
	}
	midPage := &NativeFragment{Rows: []*NativeRow{printedRow(0, 0), printedRow(1, 1000)}}
	if _, failed := rescue(func() { edgeLayout().horizontal(midPage, 100.0, 995.0, 200.0, 10.0) }); !failed {
		t.Fatal("rule through a multirow mid-page was accepted")
	}
}

func occupiedCell(row, rowspan int64, text string) *GridCell {
	return &GridCell{Row: row, Column: 0, Rowspan: rowspan, Colspan: 1,
		Content: []*Span{{Type: "text", Text: text, HasText: true}}}
}

// \multirow reserves nothing: a \multirow{2}{*}{} header above a body row whose first cell has
// text, or a \multirow{3} in a two-row section, ends before the row that fills its column
// (papers 624, 698).
func TestMultirowEndsBeforeAnOccupiedRow(t *testing.T) {
	header := occupiedCell(0, 2, "")
	below := occupiedCell(1, 1, "Obj. 1")
	group := occupiedCell(2, 3, "Verification")
	free := occupiedCell(3, 1, " ")
	next := occupiedCell(4, 1, "Translation")
	cells := []*GridCell{header, below, group, free, next}
	cuts := cutAtOccupiedRows(cells)
	if len(cuts) != 2 || cuts[0].occupant != below || cuts[0].before != 2 ||
		cuts[1].cell != group || cuts[1].before != 3 {
		t.Fatalf("cuts %v", cuts)
	}
	if header.Rowspan != 1 {
		t.Fatalf("header rowspan %d, want 1", header.Rowspan)
	}
	if group.Rowspan != 2 {
		t.Fatalf("group rowspan %d, want 2", group.Rowspan)
	}
	if got := len(collapseCoveredCells(cells)); got != 4 {
		t.Fatalf("%d cells after collapsing, want 4", got)
	}
}

// A span no row fills is not cut, and nothing is declared for it.
func TestMultirowOverFreeRowsIsNotCut(t *testing.T) {
	group := occupiedCell(0, 2, "Verification")
	if cuts := cutAtOccupiedRows([]*GridCell{group, occupiedCell(1, 1, " ")}); len(cuts) != 0 || group.Rowspan != 2 {
		t.Fatalf("cuts %v, rowspan %d", cuts, group.Rowspan)
	}
}
