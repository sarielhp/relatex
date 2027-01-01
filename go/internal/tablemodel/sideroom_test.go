package tablemodel

import "testing"

const pt = int64(65536)

// roomGrid is a grid of one cell 40 pt wide with ink from start to end, in pt.
func roomGrid(cell map[string]any, start, end int64) map[string]any {
	cell["source_cell"], cell["padding_sp"] = int64(7), 6*pt
	if cell["wrap"] == nil {
		cell["wrap"] = false
	}
	return map[string]any{"cells": []any{cell}, "native_fragments": []any{map[string]any{
		"rows":   []any{map[string]any{"origin_sp": []any{100 * pt, pt}, "cells": []any{map[string]any{"cell": int64(7), "left": int64(0), "width": 40 * pt}}}},
		"glyphs": []any{map[string]any{"cell": int64(7), "baseline_sp": []any{(100 + start) * pt, pt}, "width_sp": (end - start) * pt}},
	}}}
}

func TestTheSpaceBesideACellIsNoMoreThanThePrintHas(t *testing.T) {
	words := func(alignment string) map[string]any {
		return map[string]any{"alignment": alignment, "content": []any{map[string]any{"type": "text"}}}
	}
	lines := func(alignment string) map[string]any {
		cell := words(alignment)
		cell["wrap"] = true
		return cell
	}
	table := map[string]any{"alignment": "c", "content": []any{map[string]any{"type": "table_grid", "grid": map[string]any{"native_fragments": []any{
		map[string]any{"rows": []any{map[string]any{"origin_sp": []any{106 * pt, pt}, "width": 34 * pt}}},
	}}}}}
	picture := map[string]any{"alignment": "l", "content": []any{map[string]any{"type": "image"}}}
	for _, test := range []struct {
		name                    string
		cell                    map[string]any
		start, end, left, right int64
	}{
		{"\\tabcolsep on both sides", words("l"), 6, 34, 6, 6},
		{"@{}l@{}", words("l"), 0, 40, 0, 0},
		{"@{}l@{} with a shorter word", words("l"), 0, 20, 0, 6},
		{"r@{}", words("r"), 12, 40, 6, 0},
		{"a centred word at @{} keeps its middle", words("c"), 2, 32, 0, 6},
		{"a nested table as wide as the cell", table, 10, 12, 6, 0},
		{"the lines of a \\makecell", lines("c"), 0, 40, 0, 0},
		{"a paragraph with a long line", lines("l"), 6, 40, 6, 6},
		{"a paragraph as wide as its cell", lines("l"), 0, 40, 6, 6},
		{"a centred paragraph with a long line", lines("c"), 0, 34, 6, 6},
		{"a picture", picture, 0, 40, 6, 6},
		{"text that stands out", words("l"), -9, 40, 6, 6},
		{"text about the middle of a narrower cell", words("c"), -50, 90, -50, -50},
	} {
		records := &TableRecords{Grid: roomGrid(test.cell, test.start, test.end)}
		left, right := records.SideSpace(test.cell)
		if left != float64(test.left*pt) || right != float64(test.right*pt) {
			t.Errorf("%s: %v and %v pt", test.name, left/float64(pt), right/float64(pt))
		}
	}
}

// A paragraph TeX broke in a cell over several columns keeps its printed width, wider than the cell or in its middle; in a table whose
// cells give way to the page it has the recorded space.
func TestParagraphOverSeveralColumnsKeepsItsPrintedWidth(t *testing.T) {
	for _, test := range []struct {
		name                    string
		alignment               string
		colspan                 int64
		start, end, left, right int64
	}{
		{"wider than the cell", "l", 3, -50, 90, -50, -50},
		{"wider, ragged at the right", "l", 3, -50, 80, -50, -40},
		{"in the middle of the cell", "l", 3, 10, 30, 10, 10},
		{"in one column", "l", 1, 10, 30, 6, 6},
		{"centred lines", "c", 3, 10, 30, 6, 6},
		{"off the middle", "l", 3, 10, 34, 6, 6},
	} {
		cell := map[string]any{"alignment": test.alignment, "colspan": test.colspan, "content": []any{map[string]any{"type": "text"}}}
		records := &TableRecords{Grid: roomGrid(cell, test.start, test.end)}
		cell["wrap"] = true
		left, right := records.SideSpace(cell)
		if left != float64(test.left*pt) || right != float64(test.right*pt) {
			t.Errorf("%s: %v and %v pt", test.name, left/float64(pt), right/float64(pt))
		}
		if left, right := records.RecordedSpace(cell); left != float64(6*pt) || right != float64(6*pt) {
			t.Errorf("%s: recorded %v and %v pt", test.name, left/float64(pt), right/float64(pt))
		}
	}
}
