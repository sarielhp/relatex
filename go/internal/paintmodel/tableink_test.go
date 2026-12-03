package paintmodel

import (
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

func inkGrid(colors ...any) map[string]any {
	cells := []any{}
	for _, color := range colors {
		span := map[string]any{"type": "text", "text": "x"}
		if color != nil {
			span["color"] = color
		}
		cells = append(cells, map[string]any{"content": []any{span, map[string]any{"type": "math", "node": "n"}}})
	}
	return map[string]any{"schema_version": tablemodel.Version, "cells": cells}
}

// A table's ink is its text's one recorded fill; mixed fills, black text or a legacy grid hold it to black.
func TestTableInk(t *testing.T) {
	cases := []struct {
		name  string
		grid  any
		ink   string
		color string
	}{
		{"one theme ink", inkGrid("#23373b", "#23373b"), "#23373b", "rgb(35, 55, 59)"},
		{"black text", inkGrid(nil, nil), "", Color},
		{"mixed with black", inkGrid("#23373b", nil), "", Color},
		{"two inks", inkGrid("#23373b", "#ff0000"), "", Color},
		{"legacy grid", map[string]any{"cells": []any{}}, "", Color},
	}
	for _, test := range cases {
		ink, err := ReadGridInk(test.grid)
		if err != nil {
			t.Fatal(err)
		}
		if got := ink.Table(); got != test.ink {
			t.Errorf("%s: ink %q, want %q", test.name, got, test.ink)
		}
		if got, err := ink.Color(); err != nil || got != test.color {
			t.Errorf("%s: color %q, want %q", test.name, got, test.color)
		}
	}
}
