package tablemodel

import (
	"slices"
	"strings"
	"testing"
)

// printedOn is a display of one-row tables: row r printed on each of its pages.
func printedOn(pages ...[]int64) []DisplayRow {
	display := []DisplayRow{}
	for row, list := range pages {
		for occurrence, page := range list {
			display = append(display, DisplayRow{Row: row, Page: page, Occurrence: occurrence})
		}
	}
	return display
}

func TestRowPrintShowsItsOwnRowsOfANestedTable(t *testing.T) {
	outer := printedOn([]int64{1, 2}, []int64{1})
	second := RowPrint{}.Within(outer, outer[1])
	if second.Index != 1 || second.Copies() != 1 {
		t.Fatalf("print = %+v", second)
	}
	if inherited := second.Within(outer, outer[2]); inherited.Index != 1 || inherited.Copies() != 1 {
		t.Errorf("a row printed once lost the enclosing print: %+v", inherited)
	}
	cases := []struct {
		name    string
		print   RowPrint
		display []DisplayRow
		pages   []any
		once    bool
	}{
		{"outside repeated rows", RowPrint{}, printedOn([]int64{1, 2}), []any{int64(1), int64(2)}, false},
		{"its own print", second, printedOn([]int64{1, 2}, []int64{1, 2}), []any{int64(2), int64(2)}, false},
		{"recorded once", second, printedOn([]int64{1}, []int64{1}), []any{int64(1), int64(1)}, false},
		{"a row short of a print", second, printedOn([]int64{1, 2}, []int64{1}), []any{}, true},
		{"a row on another page", second, printedOn([]int64{1, 3}), []any{}, true},
		{"a row printed too often", second, printedOn([]int64{1, 2, 3}), []any{}, true},
		{"the first print of a short record", RowPrint{Pages: second.Pages}, printedOn([]int64{1, 2}, []int64{1}), []any{int64(1), int64(1)}, true},
	}
	for _, test := range cases {
		own := test.print.Of(test.display)
		pages := []any{}
		for _, entry := range own.Rows(test.display) {
			pages = append(pages, entry.Page)
		}
		if own.Once != test.once || !slices.Equal(pages, test.pages) {
			t.Errorf("%s: rows on %v, once %v", test.name, pages, own.Once)
		}
		if own.Once && (own.Copies() != 0 || own.Written() != (own.Index == 0)) {
			t.Errorf("%s: a table written once has copies", test.name)
		}
	}
}

func TestDisplayRowsRefusesARowOutOfRange(t *testing.T) {
	table := &Table{Data: &Grid{NativeFragments: []*NativeFragment{{Rows: []*NativeRow{{Row: 5}}}}}}
	if _, _, err := (RowPrint{}).ShownRows(table, true); err == nil || !strings.Contains(err.Error(), "outside of array bounds") {
		t.Errorf("error = %v", err)
	}
}
