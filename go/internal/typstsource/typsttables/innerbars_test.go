package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A bar within a cell is drawn there; one on the edge of a column and as high as its row is the line between two columns (books/0014).
func TestInnerBars(t *testing.T) {
	sp := func(points float64) int64 { return int64(points * 65536) }
	line := func(x, y, width, height float64) map[string]any {
		return map[string]any{"in_row": true, "rect_sp": []any{sp(x), sp(y), sp(width), sp(height)}}
	}
	cell := func(number, left, width float64, borders ...any) map[string]any {
		return map[string]any{"cell": int64(number), "left": sp(left), "width": sp(width), "borders": borders}
	}
	grid := func(rules ...any) *paperdoc.Grid {
		rows := []any{map[string]any{"row": int64(0), "origin_sp": []any{sp(100), sp(50)}, "height": sp(14), "depth": sp(6),
			"cells": []any{cell(1, 0, 20), cell(2, 20, 60, map[string]any{"x": sp(30), "width": sp(0.4)})}}}
		return &paperdoc.Grid{Extra: map[string]any{"native_fragments": []any{map[string]any{"rows": rows, "rules": rules}}}}
	}
	layout := &tablemodel.Layout{ColumnWidths: []any{sp(20), sp(60)}}
	for name, row := range map[string]struct {
		offset float64
		rules  []any
		want   int
	}{
		"on the edge, as high as the row": {0.3, []any{line(120, 50, 0.6, 20)}, 0},
		"on the edge, short":              {0.3, []any{line(120, 52, 0.6, 9)}, 1},
		"in the cell":                     {10.3, []any{line(130, 50, 0.6, 20)}, 1},
		"in the cell, with a line at it":  {10.3, []any{line(130, 50, 0.6, 20), line(130, 69, 25, 0.6), line(150, 69, 25, 0.6)}, 2},
		"a line of the preamble":          {30.2, []any{line(150, 50, 0.4, 20)}, 0},
		"another place":                   {10.3, []any{line(140, 50, 0.6, 20)}, 0},
	} {
		rules := markInnerBars([]tableRule{{axis: "vertical", y: 1, start: 0, end: 1, offset: row.offset}}, grid(row.rules...), layout)
		kept, bars := takeInnerBars(rules)
		if len(bars[2]) != row.want || len(kept) != 1-min(row.want, 1) {
			t.Errorf("%s: bars %+v, %d rules kept", name, bars, len(kept))
		}
	}
}

func TestPrintedSides(t *testing.T) {
	id, left, right, middle := func(name string) *string { return &name }, "l", "r", "c"
	at := func(column int64) (*int64, *int64) { one := int64(1); return &column, &one }
	own := func(name string, align *string, column int64, room sideInset) sideCell {
		place, one := at(column)
		return sideCell{&paperdoc.Cell{ID: id(name), Alignment: align, Column: place, Colspan: one, Row: one, Rowspan: one}, int(column), int(column), room}
	}
	geometry := &tableGeometry{scale: 1, defaultPadPT: 6, suppressLeft: []bool{false, true, false}, suppressRight: []bool{true, false, false}}
	sides := geometry.printedSides([]sideCell{
		own("plain", &left, 0, sideInset{6, 40}), own("indented", &left, 0, sideInset{26, 20}),
		own("number", &right, 1, sideInset{0.1, 6.2}), own("before space", &right, 1, sideInset{2, 11}),
		own("middle", &middle, 2, sideInset{9, 9}), own("shifted", &middle, 2, sideInset{16, 6}),
	})
	for name, want := range map[string]sideInset{"plain": {6, 20}, "indented": {26, 20}, "before space": {0, 11}, "shifted": {16, 6}} {
		if got := sides[name]; got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	if len(sides) != 4 {
		t.Errorf("cells with the padding of the preamble are named: %v", sides)
	}
}
