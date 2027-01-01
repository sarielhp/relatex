package tablemodel

import "testing"

const em = 10 * pt

func glyphAt(cell, base, size int64) any {
	return map[string]any{"cell": cell, "baseline_sp": []any{int64(0), base}, "size_sp": size, "width_sp": pt}
}

func placedCell(source int64, wrap bool, content ...any) map[string]any {
	return map[string]any{"source_cell": source, "wrap": wrap, "rowspan": int64(1), "vertical_align": "top", "content": content}
}

func words(text string) any { return map[string]any{"type": "text", "text": text} }

// linesTable is a table of rows 12 pt high from a place on.
func linesTable(top int64, rows int) any {
	list := make([]any, rows)
	for index := range list {
		list[index] = map[string]any{"origin_sp": []any{int64(0), top + int64(index)*12*pt}, "height": 84 * pt / 10, "depth": 36 * pt / 10, "width": 40 * pt}
	}
	return map[string]any{"type": "table_grid", "grid": map[string]any{"native_fragments": []any{map[string]any{"rows": list}}}}
}

// rowGrid is one row at 100 pt with the given height and depth.
func rowGrid(height, depth int64, glyphs []any, cells ...any) *TableRecords {
	entries := make([]any, len(cells))
	for index, cell := range cells {
		entries[index] = map[string]any{"cell": asMapOf(cell)["source_cell"]}
	}
	return &TableRecords{Grid: map[string]any{"cells": cells, "native_fragments": []any{map[string]any{
		"glyphs": glyphs, "rows": []any{map[string]any{"origin_sp": []any{int64(0), 100 * pt}, "height": height, "depth": depth, "cells": entries}},
	}}}}
}

func asMapOf(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

// \arraystretch 2: the first line of every cell stands on the baseline of the row, 16.8 pt below its top.
func TestAHighRowHasItsLinesOnItsBaseline(t *testing.T) {
	const height, depth = 168 * pt / 10, 72 * pt / 10
	base := 100*pt + height
	formula := map[string]any{"type": "math", "node": "m"}
	line, fraction, paragraph := placedCell(1, false, words("time")), placedCell(2, true, formula), placedCell(3, true, words("two lines"))
	below, empty := placedCell(4, true, words("lower")), placedCell(5, false)
	records := rowGrid(height, depth, []any{
		glyphAt(1, base, em), glyphAt(2, base-4*pt, 7*pt), glyphAt(2, base+4*pt, 7*pt), glyphAt(3, base, em), glyphAt(3, base+12*pt, em), glyphAt(4, base+12*pt, em),
	}, line, fraction, paragraph, below, empty)
	for name, test := range map[string]struct {
		cell map[string]any
		lead int64
	}{
		"a word": {line, height}, "a fraction": {fraction, height}, "a paragraph": {paragraph, height}, "text that starts lower": {below, 0}, "nothing": {empty, 0},
	} {
		if place := records.PlaceOf(test.cell); place != (PrintedPlace{LeadSP: float64(test.lead)}) {
			t.Errorf("%s: %+v, want a lead of %d", name, place, test.lead)
		}
	}
	line["vertical_align"] = "bottom"
	if place := records.PlaceOf(line); place != (PrintedPlace{}) {
		t.Errorf("a recorded alignment gave way to %+v", place)
	}
}

func TestARowOfOneLineKeepsItsPlace(t *testing.T) {
	const height, depth = 84 * pt / 10, 36 * pt / 10
	cell := placedCell(1, false, words("a word"))
	if place := rowGrid(height, depth, []any{glyphAt(1, 100*pt+height, em)}, cell).PlaceOf(cell); place != (PrintedPlace{}) {
		t.Errorf("place %+v", place)
	}
}

// A table of several lines is set around the middle of the line beside it (papers3/0698).
func TestAWordBesideATableOfLinesStandsInTheMiddle(t *testing.T) {
	const height, depth = 265 * pt / 10, 215 * pt / 10 // four lines of 12 pt around the axis, 2.5 pt above the baseline
	word, lines, fewer := placedCell(1, false, words("Checking")), placedCell(2, true, linesTable(100*pt, 4)), placedCell(3, true, linesTable(112*pt, 2))
	records := rowGrid(height, depth, []any{glyphAt(1, 100*pt+height, em)}, word, lines, fewer)
	for name, cell := range map[string]map[string]any{"the word": word, "the table": lines, "a lower table": fewer} {
		if place := records.PlaceOf(cell); !place.Middle {
			t.Errorf("%s: %+v", name, place)
		}
	}
	// \begin{tabular}[t]: the first lines stand on one baseline.
	top := rowGrid(84*pt/10, 396*pt/10, []any{glyphAt(1, 100*pt+84*pt/10, em)}, word, lines)
	if place := top.PlaceOf(word); place != (PrintedPlace{}) {
		t.Errorf("beside a table set at the top: %+v", place)
	}
}

func TestTheFirstLineOfACellIsInItOrInItsParagraph(t *testing.T) {
	nodes := map[string]string{"p": "cell_paragraph", "l": "cell_list"}
	node := func(start int64) func(string) (string, int64) {
		return func(id string) (string, int64) { return nodes[id], start }
	}
	cell := func(children ...any) map[string]any {
		return map[string]any{"children": children, "content": []any{words(" "), words("word")}}
	}
	for name, test := range map[string]struct {
		cell  map[string]any
		start int64
		want  string
	}{
		"no blocks": {cell(), 0, LeadLine}, "a paragraph after a space": {cell("p"), 1, LeadParagraph}, "a list": {cell("l"), 0, ""}, "words before a list": {cell("l"), 2, LeadLine},
	} {
		if got := LeadIn(test.cell, node(test.start)); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestTextOutsideItsCellInPrintAsksForNoRoom(t *testing.T) {
	for name, test := range map[string]struct {
		cell       map[string]any
		start, end int64
		out        bool
	}{
		"in its cell":        {map[string]any{"content": []any{words("a")}}, 6, 34, false},
		"\\makebox[0pt]":     {map[string]any{"content": []any{words("a")}}, -9, 49, true},
		"a table too wide":   {map[string]any{"content": []any{map[string]any{"type": "table_grid"}}}, 6, 49, false},
		"a picture too wide": {map[string]any{"width_sp": 40 * pt, "content": []any{map[string]any{"type": "image", "width_sp": 60 * pt}}}, 6, 34, true},
	} {
		records := &TableRecords{Grid: roomGrid(test.cell, test.start, test.end)}
		if got := records.StandsOut(test.cell); got != test.out {
			t.Errorf("%s: %v", name, got)
		}
		test.cell["wrap"] = true
		if records.StandsOut(test.cell) {
			t.Errorf("%s: a paragraph too wide for its column widens it", name)
		}
	}
}
