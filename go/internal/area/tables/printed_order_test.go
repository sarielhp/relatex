package tables

import (
	"slices"
	"testing"
)

// printedSectionRow is a native row of one printed instance: logical row, page and top.
func printedSectionRow(logical, cell, page, top int64) *NativeRow {
	return &NativeRow{
		Table: int64(1), Page: page, LogicalRow: logical,
		OriginSP: []any{int64(100), top}, Width: int64(400), Height: int64(100), Depth: int64(20),
		Cells: []*NativeRowCell{{Cell: cell}},
	}
}

func printedSectionRich(roles map[int64]string, rowspans map[int64]int64) *rich {
	e := &rich{roles: map[string]string{}, cells: map[string]*CellDecl{}}
	for cell, role := range roles {
		e.roles[key(cell)] = role
	}
	for cell, span := range rowspans {
		e.cells[key(cell)] = &CellDecl{ID: cell, Table: int64(1), Row: cell, Rowspan: span}
		// The guarded cell starts in the row its own id names in these fixtures.
	}
	return e
}

func sectionRowNums(rows []*NativeRow, e *rich) []any { return e.logicalRows(rows) }

func equalRows(t *testing.T, got []any, want ...int64) {
	t.Helper()
	expect := make([]any, len(want))
	for index, num := range want {
		expect[index] = num
	}
	if !slices.EqualFunc(got, expect, equalValues) {
		t.Fatalf("logicalRows = %v, want %v", got, expect)
	}
}

// A longtable's repeated head prints at the top of its page, between the body rows of the
// pages it joins: its grid row stands there, not right after the first head.
func TestRepeatedHeadRowPrintedBetweenBodyRows(t *testing.T) {
	// Logical rows: 1 caption, 2 first head, 3 repeated head, 4-6 body. The repeated head
	// prints on page 2, after the body rows 4 and 5 of page 1.
	e := printedSectionRich(map[int64]string{1: "caption", 2: "first_head", 3: "repeat_head"}, nil)
	rows := []*NativeRow{
		printedSectionRow(1, 1, 1, 0),
		printedSectionRow(2, 2, 1, 100),
		printedSectionRow(3, 3, 2, 0),
		printedSectionRow(4, 4, 1, 200),
		printedSectionRow(5, 5, 1, 300),
		printedSectionRow(6, 6, 2, 100),
	}
	equalRows(t, sectionRowNums(rows, e), 1, 2, 4, 5, 3, 6)
}

// A caption written after the rows prints after them: its grid row stands last, not first.
func TestEndCaptionRowPrintedAfterBodyRows(t *testing.T) {
	e := printedSectionRich(map[int64]string{4: "caption"}, nil)
	rows := []*NativeRow{
		printedSectionRow(1, 1, 1, 0),
		printedSectionRow(2, 2, 1, 100),
		printedSectionRow(3, 3, 1, 200),
		printedSectionRow(4, 4, 1, 300),
	}
	equalRows(t, sectionRowNums(rows, e), 1, 2, 3, 4)
}

// A caption that prints at the top stays at the top.
func TestTopCaptionRowStaysFirst(t *testing.T) {
	e := printedSectionRich(map[int64]string{1: "caption"}, nil)
	rows := []*NativeRow{
		printedSectionRow(1, 1, 1, 0),
		printedSectionRow(2, 2, 1, 100),
		printedSectionRow(3, 3, 1, 200),
	}
	equalRows(t, sectionRowNums(rows, e), 1, 2, 3)
}

// A repeated foot prints under its page's last body row, before the next page's rows.
func TestRepeatedFootRowPrintedBetweenBodyRows(t *testing.T) {
	// Logical rows: 1 first head, 2-4 body, 5 repeated foot (printed page 1), 6 body page 2.
	e := printedSectionRich(map[int64]string{1: "first_head", 5: "repeat_foot"}, nil)
	rows := []*NativeRow{
		printedSectionRow(1, 1, 1, 0),
		printedSectionRow(2, 2, 1, 100),
		printedSectionRow(3, 3, 1, 200),
		printedSectionRow(4, 4, 1, 300),
		printedSectionRow(5, 5, 1, 400),
		printedSectionRow(6, 6, 2, 100),
	}
	equalRows(t, sectionRowNums(rows, e), 1, 2, 3, 4, 5, 6)
}

// A body cell spanning the rows on both sides of the page break keeps the logical order:
// the repeated head is not inserted inside its span.
func TestRepeatedHeadNotSplitThroughBodySpan(t *testing.T) {
	// Body cell 5 (starting in logical row 5) spans rows 5 and 6; the repeated head prints
	// between them, so moving it would split the span and the move is not made.
	e := printedSectionRich(map[int64]string{1: "caption", 2: "first_head", 3: "repeat_head"}, map[int64]int64{5: 2})
	rows := []*NativeRow{
		printedSectionRow(1, 1, 1, 0),
		printedSectionRow(2, 2, 1, 100),
		printedSectionRow(3, 3, 2, 0),
		printedSectionRow(4, 4, 1, 200),
		printedSectionRow(5, 5, 1, 300),
		printedSectionRow(6, 6, 2, 100),
	}
	equalRows(t, sectionRowNums(rows, e), 1, 2, 3, 4, 5, 6)
}

// inColumn sets a native row at the left edge x.
func inColumn(row *NativeRow, x int64) *NativeRow {
	row.OriginSP = []any{x, row.OriginSP[1]}
	return row
}

// A longtable that breaks at the foot of a page's left column goes on at the head of the right
// one: its repeated head prints higher on the page than the first head, and after its rows.
func TestRepeatedHeadRowPrintedInTheNextColumn(t *testing.T) {
	e := printedSectionRich(map[int64]string{1: "caption", 2: "first_head", 3: "repeat_head"}, nil)
	rows := []*NativeRow{
		inColumn(printedSectionRow(3, 3, 1, 0), 600),
		inColumn(printedSectionRow(6, 6, 1, 100), 600),
		printedSectionRow(1, 1, 1, 500),
		printedSectionRow(2, 2, 1, 600),
		printedSectionRow(4, 4, 1, 700),
		printedSectionRow(5, 5, 1, 800),
	}
	equalRows(t, sectionRowNums(rows, e), 1, 2, 4, 5, 3, 6)
}

// Rows that share a part of the page's width are in one column, whatever their left edges: a
// caption narrower than the table and indented stands where its height puts it.
func TestIndentedCaptionStaysInItsColumn(t *testing.T) {
	e := printedSectionRich(map[int64]string{1: "caption", 2: "first_head"}, nil)
	caption := inColumn(printedSectionRow(1, 1, 1, 0), 200)
	caption.Width = int64(50)
	rows := []*NativeRow{
		caption,
		printedSectionRow(2, 2, 1, 100),
		printedSectionRow(3, 3, 1, 200),
	}
	equalRows(t, sectionRowNums(rows, e), 1, 2, 3)
}
