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
	for _, want := range []string{
		`<th scope="col" data-rich-cell="c0-0"`,
		`<div data-cell-content aria-hidden="true"`,
		`<span data-header-name`,
		`clip-path:inset(50%)`,
		`</div><span data-header-name`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "clip:rect") {
		t.Errorf("formulaNameSpan still uses deprecated clip:rect: %s", page)
	}
	if strings.Count(page, "<th ") != 2 {
		t.Errorf("th cells = %d, want 2", strings.Count(page, "<th "))
	}
	if strings.Count(page, "data-header-name") != 1 {
		t.Errorf("pure formula header data-header-name count = %d, want 1", strings.Count(page, "data-header-name"))
	}
}

// A mixed header cell holding formulas beside text (e.g. "$b_a$ [m/s2]") emits each unlinked
// formula's clipped name inline inside its math span so Chromium keeps the formula in reading order
// when computing the <th> accessible name, while data cells and linked formulas stay untouched.
func TestMixedMathAndTextHeaderCellNamesFormulasInOrder(t *testing.T) {
	grid := testGrid(2, 2, []any{int64(0)}, nil)
	for _, value := range fetchList(grid, "cells") {
		cell := asMap(value)
		switch {
		case fetchInt(cell, "row") == 0 && fetchInt(cell, "column") == 0:
			cell["content"] = []any{
				map[string]any{"type": "math", "node": "m1"},
				map[string]any{"type": "text", "text": " [m/s2]"},
			}
		case fetchInt(cell, "row") == 0 && fetchInt(cell, "column") == 1:
			cell["content"] = []any{
				map[string]any{"type": "text", "text": "See "},
				map[string]any{"type": "math", "node": "m2", "link_label": "eq:1", "link_target": "sec1"},
			}
		case fetchInt(cell, "row") == 1 && fetchInt(cell, "column") == 0:
			cell["content"] = []any{
				map[string]any{"type": "math", "node": "m3"},
				map[string]any{"type": "text", "text": " data"},
			}
		}
	}
	nodes := map[string]any{
		"m1": map[string]any{"id": "m1", "type": "math",
			"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>b</mi><mi>a</mi></msub></math>`, "children": []any{}},
		"m2": map[string]any{"id": "m2", "type": "math",
			"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>y</mi></math>`, "children": []any{}},
		"m3": map[string]any{"id": "m3", "type": "math",
			"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>z</mi></math>`, "children": []any{}},
	}
	paper := testPaper(nil, nodes)
	paper.doc.Language = map[string]any{"tag": "en", "source": "babel"}
	page := paper.richTableSpan(testSpan(tableSpan("t", grid)))
	if strings.Count(page, "data-header-name") != 1 {
		t.Fatalf("data-header-name count = %d, want 1 (only unlinked math in mixed th); page=%s",
			strings.Count(page, "data-header-name"), page)
	}
	if strings.Contains(page, `</div><span data-header-name`) {
		t.Errorf("mixed header cell should name formula inline, not after cell content")
	}
	nameAt := strings.Index(page, `<span data-header-name`)
	unitAt := strings.Index(page, ` [m/s2]`)
	if nameAt < 0 || unitAt < 0 || nameAt >= unitAt {
		t.Errorf("inline header name should precede trailing unit text (nameAt=%d, unitAt=%d)", nameAt, unitAt)
	}
	if !strings.Contains(page, `>b sub a </span></span><span data-kind="text"> [m/s2]</span>`) {
		t.Errorf("expected clipped b sub a inside math span before [m/s2]; got %s", page)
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

func TestFormulaHeaderKeepsNamedLinksVisible(t *testing.T) {
	for _, kind := range []string{"equation", "cell", "nested", "external"} {
		t.Run(kind, func(t *testing.T) {
			grid := testGrid(2, 2, []any{int64(0)}, nil)
			first := asMap(fetchList(grid, "cells")[0])
			span := map[string]any{"type": "math", "node": "m"}
			const box = "Inequality 3"
			node := map[string]any{"id": "m", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>` + box + `</mtext></math>`}
			target := "#sec1"
			switch kind {
			case "cell":
				node["content"] = []any{map[string]any{"type": "reference", "label": "ineq", "text": "3", "mtext": box, "target": "sec1"}}
			case "external":
				target = "https://example.org/ineq"
			default:
				span["link_label"], span["link_target"] = "eq:1", "sec1"
			}
			first["content"] = []any{span, map[string]any{"type": "math", "node": "z"}}
			if kind == "nested" {
				stack := testGrid(1, 1, nil, nil)
				asMap(fetchList(stack, "cells")[0])["content"] = first["content"]
				first["content"] = []any{tableSpan("stack", stack)}
			}
			p := testPaper(nil, map[string]any{"m": node, "z": map[string]any{"id": "z", "type": "math",
				"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>z</mi></math>`}})
			p.doc.Language = map[string]any{"tag": "en", "source": "babel"}
			if kind == "external" {
				p.described = true
				p.descriptors = []map[string]any{{"math_node": "m", "href": target, "id": "ext"}}
			}
			page := p.richTableSpan(testSpan(tableSpan("t", grid)))
			if !strings.Contains(page, `<th scope="col" data-rich-cell="c0-0"`) {
				t.Fatal("test did not produce a column header")
			}
			if strings.Contains(page, `data-cell-content aria-hidden="true"`) {
				t.Error("named link hidden inside a header")
			}
			for _, token := range []string{`href="` + target + `"`, `aria-label="Inequality 3"`, `<mtext>Inequality 3</mtext>`, "data-header-name", ">z</span></span>"} {
				if strings.Count(page, token) != 1 {
					t.Errorf("expected exactly one %q", token)
				}
			}
		})
	}
}
