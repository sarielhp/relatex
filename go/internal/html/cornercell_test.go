package html

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// labelTable is a small table of one column printed at a place.
func labelTable(left, top, width, height int64) map[string]any {
	return map[string]any{"type": "table_grid", "grid": map[string]any{"schema_version": "table-2", "row_count": int64(1), "column_count": int64(1), "cells": []any{},
		"native_preamble":  `@{\hspace {\diagbox@insepl }}l@{}`,
		"native_fragments": []any{map[string]any{"rows": []any{map[string]any{"origin_sp": []any{left, top}, "width": width, "height": height, "depth": int64(0)}}}}}}
}

// raisedTable is one the author made: \begin{tabular}[b]{l}.
func raisedTable(left, top, width, height int64) map[string]any {
	table := labelTable(left, top, width, height)
	table["grid"].(map[string]any)["native_preamble"] = "l"
	return table
}

func TestTheCornersOfACell(t *testing.T) {
	const line = 700000
	for name, test := range map[string]struct {
		content []any
		want    string
	}{
		"diagbox":             {[]any{labelTable(0, line, 400000, line), labelTable(600000, 0, 500000, line)}, "lower-left upper-right"},
		"the other way":       {[]any{labelTable(0, 0, 400000, line), frameText(" "), labelTable(600000, line, 500000, line)}, "upper-left lower-right"},
		"three":               {[]any{labelTable(0, line, 400000, line), labelTable(0, 0, 300000, line), labelTable(600000, 0, 500000, line)}, "lower-left upper-left upper-right"},
		"a narrow cell":       {[]any{labelTable(0, line, 700000, line), labelTable(300000, 0, 700000, line)}, "lower-left upper-right"},
		"beside each other":   {[]any{labelTable(0, 0, 400000, line), labelTable(600000, 0, 500000, line)}, ""},
		"a bit higher":        {[]any{labelTable(0, line/2, 400000, line), labelTable(600000, 0, 500000, line)}, ""},
		"under each other":    {[]any{labelTable(0, 0, 400000, line), labelTable(0, line, 500000, line)}, ""},
		"in the middle":       {[]any{labelTable(100000, 0, 400000, line), labelTable(0, line, 600000, line)}, ""},
		"one":                 {[]any{labelTable(0, 0, 400000, line)}, ""},
		"with words":          {[]any{frameText("and"), labelTable(0, line, 400000, line), labelTable(600000, 0, 500000, line)}, ""},
		"no diagbox":          {[]any{raisedTable(0, line, 400000, line), raisedTable(600000, 0, 500000, line)}, ""},
		"the source reversed": {[]any{labelTable(600000, 0, 500000, line), labelTable(0, line, 400000, line)}, ""},
	} {
		if got := cellCorners(paperdoc.CellFromMap(map[string]any{"content": test.content})); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
