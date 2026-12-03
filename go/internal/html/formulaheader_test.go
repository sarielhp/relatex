package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A header cell of a formula alone is a <th> with its scope, the formula's alttext as clipped text beside the cell content (decision 095, amendment 2): Ace's empty-table-header reads no MathML; no aria-label copy (decision 196, item 11).
func TestFormulaHeaderCellIsNamed(t *testing.T) {
	grid := testGrid(2, 2, []any{int64(0)}, nil)
	for _, value := range fetchList(grid, "cells") {
		if cell := asMap(value); fetchInt(cell, "row") == 0 && fetchInt(cell, "column") == 0 {
			cell["content"] = []any{map[string]any{"type": "math", "node": "m1"}}
		}
	}
	nodes := map[string]any{"m1": map[string]any{"id": "m1", "type": "math",
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>x</mi><mn>2</mn></msup></math>`, "children": []any{}}}
	page := testPaper(nil, nodes).richTableSpan(testSpan(tableSpan("t", grid)))
	for _, want := range []string{`<th scope="col" data-rich-cell="c0-0"`, `<span data-header-name`, `</div><span data-header-name`} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Count(page, "<th ") != 2 {
		t.Errorf("th cells = %d, want 2", strings.Count(page, "<th "))
	}
}

// A header cell of formulas stacked in nested grids (\diagbox{$r$}{$s$}) names them as a formula alone does; text
// written in a nested grid makes it no formula cell (papers3/0587, Ace's empty-table-header).
func TestStackedFormulas(t *testing.T) {
	stack := func(inner map[string]any) map[string]any {
		return map[string]any{"type": "table_grid", "id": "g", "grid": map[string]any{"schema_version": tablemodel.Version,
			"row_count": int64(1), "column_count": int64(1), "cells": []any{map[string]any{"id": "c", "row": int64(0),
				"column": int64(0), "rowspan": int64(1), "colspan": int64(1), "content": []any{inner}}}}}
	}
	math := func(id string) map[string]any { return map[string]any{"type": "math", "node": id} }
	formulas, written := stackedFormulas(testSpans([]any{stack(math("r")), map[string]any{"type": "text", "text": " "}, stack(math("s"))}), 0)
	if written || len(formulas) != 2 || *formulas[0].Node != "r" || *formulas[1].Node != "s" {
		t.Errorf("diagbox: formulas %d written %v", len(formulas), written)
	}
	if formulas, written = stackedFormulas(testSpans([]any{stack(math("r")), stack(map[string]any{"type": "text", "text": "s"})}), 0); !written {
		t.Errorf("text in a nested grid: formulas %d, want written", len(formulas))
	}
}
