package html

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func TestRichTableRuleSetsZIndexOnlyForAreaFill(t *testing.T) {
	border := map[string]any{
		"axis":         "horizontal",
		"side":         "top",
		"start":        0.0,
		"end":          1.0,
		"thickness_sp": int64(26_214),
		"offset_sp":    int64(0),
	}
	borderHTML := richTableRule(htmlkit.NewTableScale(0), border, "", ruleSetting{})
	if strings.Contains(borderHTML, "z-index:-1") {
		t.Errorf("border rule unexpectedly got z-index:-1: %s", borderHTML)
	}

	area := map[string]any{
		"axis":         "horizontal",
		"side":         "top",
		"start":        0.0,
		"end":          0.75,
		"thickness_sp": int64(400_000),
		"offset_sp":    int64(300_000),
		"color":        "#ffff00",
	}
	areaHTML := richTableRule(htmlkit.NewTableScale(0), area, "#ffff00", ruleSetting{areaFill: true})
	if !strings.Contains(areaHTML, "z-index:-1;") {
		t.Errorf("area fill rule missing z-index:-1: %s", areaHTML)
	}
}

func TestRichTableCellBordersLackZIndexWhileAreaFillsKeepIt(t *testing.T) {
	raw := map[string]any{
		"schema_version":   tablemodel.Version,
		"row_count":        int64(1),
		"column_count":     int64(1),
		"width_sp":         int64(2_000_000),
		"column_widths_sp": []any{int64(2_000_000)},
		"cells": []any{
			map[string]any{
				"id":             "c0-0",
				"row":            int64(0),
				"column":         int64(0),
				"rowspan":        int64(1),
				"colspan":        int64(1),
				"alignment":      "l",
				"vertical_align": "top",
				"padding_sp":     int64(0),
				"wrap":           true,
				"width_sp":       int64(2_000_000),
				"height_sp":      int64(500_000),
				"depth_sp":       int64(200_000),
				"source_cell":    int64(1),
				"content":        []any{map[string]any{"type": "text", "text": "hello"}},
			},
		},
		"native_fragments": []any{
			map[string]any{
				"page": int64(1),
				"rows": []any{
					map[string]any{
						"row":       int64(0),
						"origin_sp": []any{int64(1_000_000), int64(10_000_000)},
						"height":    int64(500_000),
						"depth":     int64(200_000),
						"cells":     []any{map[string]any{"cell": int64(1), "left": int64(0)}},
					},
				},
				"rules": []any{
					map[string]any{
						"rect_sp": []any{int64(1_000_000), int64(10_000_000 - 13_107), int64(2_000_000), int64(26_214)},
						"math":    false,
						"in_row":  false,
					},
					map[string]any{
						"rect_sp":       []any{int64(1_000_000), int64(10_100_000), int64(1_500_000), int64(400_000)},
						"math":          false,
						"in_row":        true,
						"native_leader": true,
						"height":        int64(400_000),
						"depth":         int64(100_000),
						"color":         "#ffff00",
					},
				},
			},
		},
	}
	root := filepath.Join("..", "..", "..")
	table, records, err := tablemodel.ReadTable(root, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := tablemodel.NewLayout(table)
	if err != nil {
		t.Fatal(err)
	}
	p := testPaper(nil, nil)
	p.root = root
	rendered := p.richTableCell(table.Data.Cells[0], nil, records, layout, nil, cellSetting{})
	parts := strings.Split(rendered, "<span data-rich-rule=")
	if len(parts) != 3 {
		t.Fatalf("expected 2 rich rule spans, got %d in %s", len(parts)-1, rendered)
	}
	borderSpan, areaSpan := parts[1], parts[2]
	if strings.Contains(borderSpan, "z-index:-1") {
		t.Errorf("border rule span should not have z-index:-1: %s", borderSpan)
	}
	if !strings.Contains(areaSpan, "z-index:-1") {
		t.Errorf("area fill rule span should have z-index:-1: %s", areaSpan)
	}
}

// An empty cell's content div is hidden from assistive technology: an empty generic block reads as
// an embedded object; a cell with text keeps its content exposed.
func TestEmptyCellContentIsHidden(t *testing.T) {
	grid := testGrid(1, 2, nil, nil)
	empty := asMap(fetchList(grid, "cells")[0])
	empty["content"] = []any{}
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", grid)))
	if got := strings.Count(page, `<div data-cell-content aria-hidden="true"`); got != 1 {
		t.Fatalf("hidden empty cell content count = %d, want 1: %s", got, page)
	}
	if got := strings.Count(page, `<div data-cell-content style=`); got != 1 {
		t.Fatalf("visible cell content count = %d, want 1: %s", got, page)
	}
}

func TestRichTableScrollWrapperAndSections(t *testing.T) {
	grid := testGrid(3, 2, []any{int64(0)}, nil)
	grid["footer_rows"] = []any{int64(2)}
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t1", grid)))
	for _, want := range []string{
		`<div class="table-scroll"><table`,
		`</table></div>`,
		`<thead><tr data-row="0"`,
		`</thead><tbody><tr data-row="1"`,
		`</tbody><tfoot><tr data-row="2"`,
		`</tfoot></table></div>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in %s", want, page)
		}
	}
}

func TestTableSectionBoundsKeepsRowspanIntact(t *testing.T) {
	display := []tablemodel.DisplayRow{
		{Row: 0, Cells: []*tablemodel.Cell{{Row: 0, Rowspan: 2}}},
		{Row: 1, Cells: []*tablemodel.Cell{{Row: 1, Rowspan: 1}}},
		{Row: 2, Cells: []*tablemodel.Cell{{Row: 2, Rowspan: 1}}},
	}
	headEnd, footStart := htmlkit.RichTableSectionBounds(display, []int{0}, nil, []any{int64(2)})
	if headEnd != 0 || footStart != 2 {
		t.Fatalf("got headEnd=%d footStart=%d, want 0, 2", headEnd, footStart)
	}
}

func TestTableRowOriginEmptyRowAndPreambleEscaping(t *testing.T) {
	grid := &tablemodel.ClassicGrid{
		Preamble: `|>{$}c<{$}|`,
		WidthSP:  int64(1_000_000),
		Rows:     [][]*tablemodel.ClassicCell{{}, {}},
	}
	if got := tableRowOrigin(grid, 2); got != int64(0) {
		t.Fatalf("tableRowOrigin with empty rows = %v, want 0", got)
	}
	if got := tableRowOrigin(grid, 99); got != int64(0) {
		t.Fatalf("tableRowOrigin past end = %v, want 0", got)
	}
	raw := map[string]any{
		"schema_version": "classic",
		"preamble":       `|>{$}c<{$}|`,
		"width_sp":       int64(1_000_000),
		"rows":           []any{},
	}
	if parsed, err := tablemodel.ReadClassicGrid(filepath.Join("..", "..", ".."), raw); err == nil && parsed != nil {
		span := testSpan(map[string]any{"id": `t"1`, "type": "table_grid", "grid": raw})
		page := testPaper(nil, nil).TableGridSpanTyped(span)
		if !strings.Contains(page, `<div class="table-scroll"><table`) || !strings.Contains(page, `data-preamble="|&gt;{$}c&lt;{$}|"`) {
			t.Fatalf("unexpected classic table HTML: %s", page)
		}
	}
}
