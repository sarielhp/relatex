package htmlkit

import (
	"slices"
	"strconv"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

const (
	rowHeight = 700_000
	lineWidth = 26_214
)

// gapTable is a table of one column whose rows stand at the origins, with full-width rules at the
// given tops and heights.
func gapTable(t *testing.T, pages []any, origins []int64, rules ...[2]int64) *tablemodel.Layout {
	t.Helper()
	cells := []any{}
	fragments := []any{}
	byPage := map[any]map[string]any{}
	for row, origin := range origins {
		cells = append(cells, map[string]any{"id": "c" + strconv.Itoa(row), "row": int64(row), "column": int64(0),
			"rowspan": int64(1), "colspan": int64(1), "width_sp": int64(2_000_000), "height_sp": int64(rowHeight), "depth_sp": int64(0),
			"source_cell": int64(row + 1), "content": []any{}})
		fragment := byPage[pages[row]]
		if fragment == nil {
			fragment = map[string]any{"page": pages[row], "rows": []any{}, "rules": []any{}}
			byPage[pages[row]] = fragment
			fragments = append(fragments, fragment)
			if len(fragments) == 1 {
				painted := []any{}
				for _, rule := range rules {
					painted = append(painted, map[string]any{"rect_sp": []any{int64(0), rule[0], int64(2_000_000), rule[1]}, "math": false, "in_row": false})
				}
				fragment["rules"] = painted
			}
		}
		fragment["rows"] = append(fragment["rows"].([]any), map[string]any{"row": int64(row), "origin_sp": []any{int64(0), origin},
			"height": int64(rowHeight), "depth": int64(0), "cells": []any{map[string]any{"cell": int64(row + 1), "left": int64(0)}}})
	}
	table, _, err := tablemodel.ReadTable("../../..", map[string]any{"schema_version": tablemodel.Version, "row_count": int64(len(origins)),
		"column_count": int64(1), "width_sp": int64(2_000_000), "column_widths_sp": []any{int64(2_000_000)}, "cells": cells, "native_fragments": fragments}, nil)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := tablemodel.NewLayout(table)
	if err != nil {
		t.Fatal(err)
	}
	return layout
}

// The rows keep the PDF's space for a rule that stands clear of them (booktabs), and only there.
func TestRowGaps(t *testing.T) {
	one := []any{int64(1), int64(1), int64(1)}
	apart := []int64{0, rowHeight + 300_000, 2*rowHeight + 300_000}
	for _, test := range []struct {
		name    string
		pages   []any
		origins []int64
		rules   [][2]int64
		want    []float64
	}{
		{"a rule clear of both rows", one, apart, [][2]int64{{rowHeight + 100_000, lineWidth}}, []float64{300_000, 0, 0}},
		{"nearer to the row below", one, apart, [][2]int64{{rowHeight + 200_000, lineWidth}}, []float64{300_000, 0, 0}},
		{"no rule: print sets the rows apart", one, apart, nil, []float64{300_000, 0, 0}},
		{"less than a reader sees", one, []int64{0, rowHeight + 40_000, 2*rowHeight + 40_000}, nil, []float64{0, 0, 0}},
		{"a line along the row above", one, apart, [][2]int64{{rowHeight, lineWidth}}, []float64{0, 0, 0}},
		{"rules outside the table", one, apart, [][2]int64{{-100_000, lineWidth}, {3*rowHeight + 400_000, lineWidth}}, []float64{300_000, 0, 0}},
		{"a bar between the rows", one, apart, [][2]int64{{rowHeight, 200_000}}, []float64{300_000, 0, 0}},
		{"a page break", []any{int64(1), int64(2), int64(2)}, []int64{0, 0, rowHeight}, [][2]int64{{rowHeight + 100_000, lineWidth}},
			[]float64{100_000 + lineWidth, 0, 0}},
	} {
		layout := gapTable(t, test.pages, test.origins, test.rules...)
		shown, err := layout.DisplayRows()
		if err != nil {
			t.Fatal(err)
		}
		if got := RowGaps(layout, shown); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}

// A cell that spans rows ends at its last row: the gap below it is that row's.
func TestGapBelow(t *testing.T) {
	gaps := []float64{5, 7, 0}
	for _, test := range []struct {
		index   int
		rowspan int64
		want    float64
	}{{0, 1, 5}, {0, 2, 7}, {1, 1, 7}, {1, 3, 0}} {
		if got := GapBelow(gaps, test.index, &tablemodel.Cell{Rowspan: test.rowspan}); got != test.want {
			t.Errorf("row %d spanning %d: %v, want %v", test.index, test.rowspan, got, test.want)
		}
	}
}
