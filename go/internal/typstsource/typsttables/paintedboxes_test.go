package typsttables

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// paintedRule is a rule inside a row, its rectangle in points; high and deep are its own height and depth.
func paintedRule(color string, left, top, width, high, deep float64) map[string]any {
	rule := map[string]any{"in_row": true, "height": high * pointSP, "depth": deep * pointSP,
		"rect_sp": []any{left * pointSP, top * pointSP, width * pointSP, (high + deep) * pointSP}}
	if color != "" {
		rule["color"] = color
	}
	return rule
}

// wordGlyphs are a cell's characters, each 5 points wide, from left on one baseline.
func wordGlyphs(cell, left, baseline float64, word string) []any {
	glyphs := []any{}
	for index, char := range []rune(word) {
		glyphs = append(glyphs, map[string]any{"cell": cell, "text": string(char), "width_sp": 5 * pointSP, "size_sp": 10 * pointSP,
			"baseline_sp": []any{(left + float64(index*5)) * pointSP, baseline * pointSP}})
	}
	return glyphs
}

// paintedGrid is a fragment with one row of cells 1 and 2, each 50 points wide, whose text stands on the baseline 10.
func paintedGrid(rules, glyphs []any) map[string]any {
	cell := func(id, left float64) map[string]any {
		return map[string]any{"cell": id, "left": left * pointSP, "width": 50 * pointSP}
	}
	row := map[string]any{"row": int64(0), "origin_sp": []any{0.0, 0.0}, "height": 10 * pointSP, "depth": 4 * pointSP, "cells": []any{cell(1, 0), cell(2, 50)}}
	return map[string]any{"rows": []any{row}, "rules": rules, "glyphs": glyphs}
}

func paintOfGrid(fragments ...any) *tablePaint {
	return paintOf(map[string]any{"native_fragments": fragments})
}

func TestABoxStandsBehindTheTextOnIt(t *testing.T) {
	boxed := paintedRule("#ffff00", 2, 1, 21, 9, 3) // 3 points around the letters "abc" from 5 to 20
	glyphs := append(wordGlyphs(1, 5, 10, "abc"), wordGlyphs(1, 23, 10, "(d)")...)
	paint := paintOfGrid(paintedGrid([]any{boxed}, glyphs))
	if len(paint.boxes[1]) != 1 || !paint.rules[[2]int{0, 0}] || paint.stray != 0 {
		t.Fatalf("boxes %v, rules %v, stray %d", paint.boxes, paint.rules, paint.stray)
	}
	box := paint.boxes[1][0]
	if !box.placed || box.fills || box.before != "" || box.on != "abc" || box.after != "(d)" {
		t.Errorf("box %+v", box)
	}
	want := `#box(fill: rgb("#ffff00"), inset: (left: 3pt, right: 3pt))[#set text(top-edge: 9pt, bottom-edge: -3pt); #set par(leading: 0pt); abc];`
	if got := (&tableGeometry{scale: 1}).boxMarkup(box, "abc"); got != want {
		t.Errorf("written %s", got)
	}
}

// The four lines \fcolorbox draws belong to the box; without them they were ticks on the columns' edges.
func TestTheFrameOfABoxIsPartOfIt(t *testing.T) {
	rules := []any{
		paintedRule("#dddddd", 2, 1, 21, 9, 3),
		paintedRule("", 1.6, 0.6, 21.8, 0.4, 0),
		paintedRule("", 1.6, 0.8, 0.4, 12.8, 0),
		paintedRule("", 23, 0.8, 0.4, 12.8, 0),
		paintedRule("", 1.6, 13, 21.8, 0.4, 0),
	}
	paint := paintOfGrid(paintedGrid(rules, wordGlyphs(1, 5, 10, "abc")))
	if len(paint.rules) != 5 || len(paint.boxes[1]) != 1 {
		t.Fatalf("rules %v, boxes %v", paint.rules, paint.boxes)
	}
	written := (&tableGeometry{scale: 1}).boxMarkup(paint.boxes[1][0], "abc")
	if !strings.Contains(written, `stroke: 0.4pt + rgb("#000000"), outset: -0.2pt, inset: (left: 3.4pt, right: 3.4pt)`) {
		t.Errorf("written %s", written)
	}
	open := paintOfGrid(paintedGrid(rules[:4], wordGlyphs(1, 5, 10, "abc")))
	if len(open.rules) != 1 || open.boxes[1][0].line != 0 {
		t.Errorf("three lines are no frame: %v", open.rules)
	}
}

// \fbox paints four lines and no area: a frame around its text, on whatever is behind the cell.
func TestAFrameWithoutAColour(t *testing.T) {
	rules := []any{
		paintedRule("", 1.6, 0.6, 21.8, 0.4, 0),
		paintedRule("", 1.6, 1, 0.4, 12, 0),
		paintedRule("", 23, 1, 0.4, 12, 0),
		paintedRule("", 1.6, 13, 21.8, 0.4, 0),
	}
	paint := paintOfGrid(paintedGrid(rules, append(wordGlyphs(1, 5, 10, "abc"), wordGlyphs(1, 30, 10, "de")...)))
	if len(paint.rules) != 4 || len(paint.boxes[1]) != 1 {
		t.Fatalf("rules %v, boxes %v", paint.rules, paint.boxes)
	}
	box := paint.boxes[1][0]
	if !box.placed || box.fills || box.on != "abc" || box.after != "de" {
		t.Errorf("box %+v", box)
	}
	want := `#box(stroke: 0.4pt + rgb("#000000"), outset: -0.2pt, inset: (left: 3.4pt, right: 3.4pt))[` +
		`#set text(top-edge: 9.4pt, bottom-edge: -3.4pt); #set par(leading: 0pt); abc];`
	if written := (&tableGeometry{scale: 1}).boxMarkup(box, "abc"); written != want {
		t.Errorf("written %s, want %s", written, want)
	}
	for name, lines := range map[string][]any{"three lines": rules[:3], "two sides": rules[1:3], "a line below": {rules[0]}} {
		if open := paintOfGrid(paintedGrid(lines, wordGlyphs(1, 5, 10, "abc"))); len(open.rules) != 0 || len(open.boxes[1]) != 0 {
			t.Errorf("%s are a frame: %v", name, open.boxes)
		}
	}
}

// The boxes of a Young tableau share the line between them, which is printed twice at one place, once for each: every box is
// one frame, and none of their lines is a rule of the table (papers2/0344). A grey one is all height: its text says its baseline.
func TestBoxesThatShareALine(t *testing.T) {
	sides := func(left float64) []any {
		return []any{paintedRule("", left, 1, 0.4, 12, 0), paintedRule("", left+20, 1, 0.4, 12, 0),
			paintedRule("", left, 0.6, 20.4, 0.4, 0), paintedRule("", left, 13, 20.4, 0.4, 0)}
	}
	rules := append(sides(1), append([]any{paintedRule("#808080", 21.4, 1, 19.6, 12, 0)}, sides(21)...)...)
	paint := paintOfGrid(paintedGrid(rules, append(wordGlyphs(1, 8, 10, "a"), wordGlyphs(1, 28, 10, "b")...)))
	if len(paint.rules) != len(rules) || len(paint.boxes[1]) != 2 {
		t.Fatalf("%d of %d lines, boxes %+v", len(paint.rules), len(rules), paint.boxes[1])
	}
	for at, want := range []string{"b", "a"} {
		box := paint.boxes[1][at]
		if box.on != want || box.line == 0 || box.baseline != 10*pointSP {
			t.Errorf("box %d: %+v", at, box)
		}
	}
}

// tabularray paints a cell's colour as a rule as large as the cell, an empty cell's too.
func TestABoxAsLargeAsTheCellIsItsColour(t *testing.T) {
	rules := []any{paintedRule("#ffeedd", 0, 0, 50, 10, 4), paintedRule("#ddeeff", 50, 0, 50, 10, 4)}
	geometry := &tableGeometry{scale: 1, paint: paintOfGrid(paintedGrid(rules, wordGlyphs(1, 5, 10, "abc")))}
	for source, want := range map[float64]string{1: "#ffeedd", 2: "#ddeeff", 3: ""} {
		cell := &paperdoc.Cell{Extra: map[string]any{"source_cell": source}}
		if got := geometry.cellColour(cell); got != want || geometry.holdsBar(cell) {
			t.Errorf("cell %v: colour %q, want %q", source, got, want)
		}
	}
}

func TestABarOfItsOwn(t *testing.T) {
	paint := paintOfGrid(paintedGrid([]any{paintedRule("#ff0000", 60, 4, 30, 6, 0)}, wordGlyphs(1, 5, 10, "abc")))
	if len(paint.boxes[2]) != 1 {
		t.Fatalf("boxes %v", paint.boxes)
	}
	if got := (&tableGeometry{scale: 1}).boxMarkup(paint.boxes[2][0], ""); got != `#box(fill: rgb("#ff0000"), baseline: 0pt, width: 30pt, height: 6pt);` {
		t.Errorf("written %s", got)
	}
}

func TestABarBetweenWordsKeepsItsSpace(t *testing.T) {
	paint := paintOfGrid(paintedGrid([]any{paintedRule("", 13, 5, 20, 5, 0)}, append(wordGlyphs(1, 5, 10, "a"), wordGlyphs(1, 36, 10, "b")...)))
	box := paint.boxes[1][0]
	want := `#h(3pt);#box(fill: rgb("#000000"), baseline: 0pt, width: 20pt, height: 5pt);`
	if got := (&tableGeometry{scale: 1}).boxMarkup(box, ""); got != want || box.before != "a" || box.after != "b" {
		t.Errorf("written %s for %+v", got, box)
	}
}

// The text of a box of several lines cannot be set in the line: the box has no place, which the writer declares.
func TestABoxOfSeveralLinesHasNoPlace(t *testing.T) {
	glyphs := append(wordGlyphs(1, 5, 4, "abc"), wordGlyphs(1, 5, 16, "def")...)
	if paint := paintOfGrid(paintedGrid([]any{paintedRule("#ffff00", 2, 0, 21, 10, 10)}, glyphs)); len(paint.boxes[1]) != 1 || paint.boxes[1][0].placed {
		t.Errorf("boxes %+v", paint.boxes)
	}
}

// soul paints a highlight piece by piece, and colortbl a cell's colour as a leader of running height, which is no box.
func TestHighlightsAreJoinedAndCellColoursLeft(t *testing.T) {
	leader := func(rule map[string]any) map[string]any { rule["native_leader"] = true; return rule }
	fill := leader(paintedRule("#00ff00", 0, 0, 50, 10, 4))
	fill["height"], fill["depth"] = -1073741824.0, -1073741824.0
	rules := []any{fill, leader(paintedRule("#ffff00", 5, 2, 10, 8, 3)), leader(paintedRule("#ffff00", 15, 2, 5, 8, 3))}
	paint := paintOfGrid(paintedGrid(rules, wordGlyphs(1, 5, 10, "abcd")))
	if len(paint.boxes[1]) != 1 || paint.boxes[1][0].on != "abc" || paint.rules[[2]int{0, 0}] {
		t.Errorf("boxes %+v, rules %v", paint.boxes, paint.rules)
	}
}

// A head printed again on the next page has its boxes once, and none is drawn as a rule.
func TestARepeatedHeadHasItsBoxesOnce(t *testing.T) {
	head := func() any {
		return paintedGrid([]any{paintedRule("#ffff00", 2, 1, 21, 9, 3)}, wordGlyphs(1, 5, 10, "abc"))
	}
	if paint := paintOfGrid(head(), head()); len(paint.boxes[1]) != 1 || len(paint.rules) != 2 {
		t.Errorf("boxes %v, rules %v", paint.boxes, paint.rules)
	}
}

func TestTheTextOfABoxIsCutFromItsCell(t *testing.T) {
	span := func(kind, words string) *paperdoc.Span { return &paperdoc.Span{Type: kind, Text: &words} }
	written := func(spans []*paperdoc.Span) string {
		parts := []string{}
		for _, part := range spans {
			parts = append(parts, *part.Text)
		}
		return strings.Join(parts, "|")
	}
	for _, trial := range []struct {
		name             string
		content          []*paperdoc.Span
		before, on, end  string
		first, box, last string
		ok               bool
	}{
		{"a word in a text", []*paperdoc.Span{span("text", "66 77 88")}, "66", "77", "88", "66 ", "77", " 88", true},
		{"spans of their own", []*paperdoc.Span{span("text", ""), span("text", "99"), span("text", " (24)")}, "", "99", "(24)", "", "99", " (24)", true},
		{"after a formula", []*paperdoc.Span{span("math", "k"), span("text", " is 5 up")}, "κis", "5", "up", "k| is ", "5", " up", true},
		{"before a formula", []*paperdoc.Span{span("text", "5 "), span("math", "k")}, "", "5", "κ", "", "5", " |k", true},
		{"a formula", []*paperdoc.Span{span("text", "is "), span("math", "k"), span("text", " up")}, "is", "κ", "up", "is ", "k", " up", true},
		{"between formulas", []*paperdoc.Span{span("math", "k"), span("text", "5"), span("math", "k")}, "κ", "5", "κ", "", "", "", false},
		{"another text", []*paperdoc.Span{span("text", "77 88")}, "6", "7", "8", "", "", "", false},
	} {
		from, to, ok := (&paintedBox{before: trial.before, on: trial.on, after: trial.end}).placeIn(trial.content)
		if ok != trial.ok {
			t.Errorf("%s: placed %v", trial.name, ok)
		}
		if !ok {
			continue
		}
		first := written(spansBetween(trial.content, textPlace{}, from))
		box := written(spansBetween(trial.content, from, to))
		last := written(spansBetween(trial.content, to, textPlace{span: len(trial.content)}))
		if strings.TrimPrefix(first, "|") != trial.first || box != trial.box || last != trial.last {
			t.Errorf("%s: %q, %q, %q", trial.name, first, box, last)
		}
	}
}

// A word turned in cell 1 is recorded as if it were level, over a bar in cell 2 (papers3/0615): the bar is cell 2's. A box
// behind the turned word itself begins in cell 1.
func TestATurnedTextStandsOnNoBoxOfTheNextCell(t *testing.T) {
	turned := wordGlyphs(1, 40, 10, "abcdef")
	for _, raw := range turned {
		raw.(map[string]any)["transform"] = []any{[]any{0.0, 1.0, -1.0, 0.0, 40 * pointSP, 10 * pointSP}}
	}
	paint := paintOfGrid(paintedGrid([]any{paintedRule("", 55, 1, 30, 9, 3)}, turned))
	if len(paint.boxes[1]) != 0 || len(paint.boxes[2]) != 1 || paint.boxes[2][0].on != "" || paint.stray != 0 {
		t.Errorf("a bar beside the word: boxes %+v, stray %d", paint.boxes, paint.stray)
	}
	paint = paintOfGrid(paintedGrid([]any{paintedRule("#ffff00", 38, 1, 34, 9, 3)}, turned))
	if len(paint.boxes[1]) != 1 || paint.boxes[1][0].on != "abcdef" {
		t.Errorf("a box behind the word: boxes %+v", paint.boxes)
	}
}

// The box stands behind the text of a formula that has its letters, once (slides/0018).
func TestABoxBehindTheTextOfAFormula(t *testing.T) {
	geometry := &tableGeometry{scale: 1}
	formula := &paperdoc.Cell{Content: []*paperdoc.Span{{Type: "math"}}}
	box := paintedBox{color: "#ffff00", on: "Lecture1", before: "}", placed: true, padLeft: pointSP, padRight: pointSP / 2}
	written, ok := geometry.boxedFormulaText(`$} "Lecture1"$`, formula, []paintedBox{box})
	if !ok || !strings.HasPrefix(written, `$} #context { let on = $"Lecture1"$; box(width: measure(on).width + 1.5pt, fill: rgb("#ffff00"), `) ||
		!strings.HasSuffix(written, `#on]; };$`) {
		t.Errorf("a formula with the text: %q, %v", written, ok)
	}
	text := "x"
	mixed := &paperdoc.Cell{Content: []*paperdoc.Span{{Type: "text", Text: &text}, {Type: "math"}}}
	sign, apart := box, box
	sign.on, apart.placed = "+", false
	for name, test := range map[string]struct {
		written string
		cell    *paperdoc.Cell
		boxes   []paintedBox
	}{
		"the text twice":      {`$"Lecture1" "Lecture1"$`, formula, []paintedBox{box}},
		"other letters":       {`$} "Lecture2"$`, formula, []paintedBox{box}},
		"a sign":              {`$"+"$`, formula, []paintedBox{sign}},
		"not one run":         {`$} "Lecture1"$`, formula, []paintedBox{apart}},
		"two boxes":           {`$} "Lecture1"$`, formula, []paintedBox{box, box}},
		"text beside formula": {`x$} "Lecture1"$`, mixed, []paintedBox{box}},
	} {
		if written, ok := geometry.boxedFormulaText(test.written, test.cell, test.boxes); ok {
			t.Errorf("%s: %q", name, written)
		}
	}
}
