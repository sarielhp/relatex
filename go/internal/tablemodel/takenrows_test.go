// suite: unit
package tablemodel

import (
	"maps"
	"testing"
)

// takenFragment has a row 20 pt high whose bottom is at 20, an empty row from 16 to 28 and a row from next on, with a double rule of
// two 1 pt lines at 21 and 24.
func takenFragment(next int64, glyph any) map[string]any {
	row := func(index, top, height int64) any {
		return map[string]any{"row": index, "origin_sp": []any{int64(0), top * pt}, "width": 100 * pt, "height": height * pt, "depth": int64(0),
			"cells": []any{map[string]any{"cell": index, "left": int64(0), "width": 100 * pt}}}
	}
	rule := func(top int64) any {
		return map[string]any{"rect_sp": []any{int64(0), top * pt, 100 * pt, pt}, "height": pt, "depth": int64(0), "width": 100 * pt}
	}
	return map[string]any{"rows": []any{row(0, 0, 20), row(1, 16, 12), row(2, next, 12)}, "rules": []any{rule(21), rule(24)},
		"glyphs": []any{map[string]any{"cell": int64(0)}, map[string]any{"cell": glyph}, map[string]any{"cell": int64(2)}}}
}

// An empty row whose height the print takes back holds what is left of it and parts no double rule (AASTeX's long tables).
func TestRowTakenBackHasItsPrintedHeight(t *testing.T) {
	for name, test := range map[string]struct {
		next  int64
		glyph any
		want  int64
	}{
		"taken back":        {27, int64(2), 2},
		"kept":              {28, int64(2), 0},
		"with a word in it": {27, int64(1), 0},
	} {
		fragment, err := decodeNativeFragment(takenFragment(test.next, test.glyph))
		if err != nil {
			t.Fatal(err)
		}
		got := 0.0
		if taken := fragment.Rows[1].TakenSP; taken != nil {
			got = *taken
		}
		if got != float64(test.want*pt) {
			t.Errorf("%s: %v pt, want %v", name, got/float64(pt), test.want)
		}
		pairs, err := doublePairs(fragment, fragment.Rules)
		if err != nil {
			t.Fatal(err)
		}
		if double := len(pairs) == 1; double != (test.want > 0) {
			t.Errorf("%s: a double rule is %v", name, double)
		}
	}
}

// A blank row that a rule parts from the row below (\\[-0.2cm] \hline \\[-0.2cm]) keeps its room above the rule.
func TestRowTakenBackAboveItsRule(t *testing.T) {
	source := takenFragment(27, int64(2))
	source["rules"] = []any{map[string]any{"rect_sp": []any{int64(0), 26 * pt, 100 * pt, pt}, "height": pt, "depth": int64(0), "width": 100 * pt}}
	fragment, err := decodeNativeFragment(source)
	if err != nil {
		t.Fatal(err)
	}
	if taken := fragment.Rows[1].TakenSP; taken == nil || *taken != float64(6*pt) {
		t.Errorf("the blank row holds %v sp, want 6 pt", taken)
	}
}

// The room of a blank row is not taken off the next one again: \\[-0.2cm] twice.
func TestTwoBlankRowsKeepTheirRooms(t *testing.T) {
	source := takenFragment(26, int64(9))
	source["rules"] = []any{}
	last := source["rows"].([]any)[2].(map[string]any)
	next := maps.Clone(last)
	next["row"], next["origin_sp"], next["cells"] = int64(3), []any{int64(0), 32 * pt}, []any{map[string]any{"cell": int64(3), "left": int64(0), "width": 100 * pt}}
	source["rows"] = append(source["rows"].([]any), next)
	source["glyphs"] = []any{map[string]any{"cell": int64(0)}, map[string]any{"cell": int64(3)}}
	fragment, err := decodeNativeFragment(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{1, 2} {
		if taken := fragment.Rows[index].TakenSP; taken == nil || *taken != float64(6*pt) {
			t.Errorf("blank row %d holds %v sp, want 6 pt", index, taken)
		}
	}
}
