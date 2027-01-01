// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestTableIsCentredByItsWidthNotItsWords(t *testing.T) {
	table := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "table_grid",
		Grid: &paperdoc.Grid{Extra: map[string]any{"width_sp": float64(200 * 65781.76)}}}}}
	columns := []reading.Extent{{Left: 0, Right: 300}, {Left: 320, Right: 620}}
	centre, plain := reading.SkipCentre, reading.SkipPlain
	for name, test := range map[string]struct {
		words reading.Extent
		skips []int
		want  bool
	}{
		"words left of the middle":       {reading.Extent{Left: 56, Right: 190}, []int{plain, plain, centre}, true},
		"over both columns":              {reading.Extent{Left: 216, Right: 340}, []int{plain, centre}, true},
		"at the left, a centred cell":    {reading.Extent{Left: 6, Right: 150}, []int{plain, centre}, false},
		"in the middle, no line centred": {reading.Extent{Left: 56, Right: 190}, []int{plain, plain}, false},
	} {
		if got := centredByWidth(table, test.words, columns, test.skips); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

func TestLongtableIsCentredByItsRows(t *testing.T) {
	const pt = 65536
	table := func(left, width int64) *paperdoc.Node {
		row := map[string]any{"width": int64(345 * pt), "cells": []any{map[string]any{"left": left * pt, "width": width * pt}}}
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "table_grid",
			Grid: &paperdoc.Grid{Extra: map[string]any{"native_fragments": []any{map[string]any{"rows": []any{row}}}}}}}}
	}
	for name, test := range map[string]struct {
		left, width int64
		want        bool
	}{
		"in the middle":       {100, 145, true},
		"at the left":         {0, 145, false},
		"off the middle":      {120, 145, false},
		"as wide as the text": {0, 345, false},
	} {
		if got := centredInRow(table(test.left, test.width)); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// The words of a p column stand left in it: the box of the table tells its place, moved as its words are.
func TestTableIsCentredByItsBox(t *testing.T) {
	const bp = 65781.76
	table := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "table_grid", Grid: &paperdoc.Grid{Extra: map[string]any{
		"native_fragments": []any{map[string]any{
			"rows":   []any{map[string]any{"origin_sp": []any{100 * bp, int64(0)}, "width": 200 * bp}},
			"glyphs": []any{map[string]any{"baseline_sp": []any{106 * bp, int64(0)}, "width_sp": 100 * bp}},
		}}}}}}}
	columns := []reading.Extent{{Left: 0, Right: 300}, {Left: 320, Right: 620}}
	for name, test := range map[string]struct {
		words reading.Extent
		want  bool
	}{
		"in the first column":  {reading.Extent{Left: 56, Right: 156}, true},
		"in the second column": {reading.Extent{Left: 376, Right: 476}, true},
		"at the left":          {reading.Extent{Left: 6, Right: 106}, false},
		"off the middle":       {reading.Extent{Left: 70, Right: 170}, false},
		"drawn smaller":        {reading.Extent{Left: 56, Right: 136}, false},
	} {
		if got := centredByBox(table, test.words, columns); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}
