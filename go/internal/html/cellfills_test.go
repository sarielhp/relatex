package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A cell with a colortbl fill is a fill box (data-fill-box, painted by the theme's fill rule) and
// its text takes the fill's inks: white its ink on the fill, uncoloured text the fill's own ink
// (data-fill). A table nested in it and the cells after it start from their own fills.
func TestCellContentIsSetOnTheCellFill(t *testing.T) {
	white := map[string]any{"type": "text", "text": "Head", "color": "#ffffff"}
	plain := map[string]any{"type": "text", "text": "plain"}
	filled := map[string]any{"id": "cell-1", "fill": "#333333", "content": []any{white, plain}}
	bare := map[string]any{"id": "cell-2", "content": []any{map[string]any{"type": "text", "text": "page", "color": "#808080"}}}
	grid := map[string]any{"schema_version": tablemodel.Version, "cells": []any{filled, bare}}
	document := map[string]any{"nodes": map[string]any{"t": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "table_grid", "grid": grid}}}}}
	document[contrast.Field] = contrast.Adjustments(document)
	paper := testPaper(document, nil)
	content, box := paper.cellContent(testCell(filled))
	if box != `data-fill-box="333333" ` {
		t.Errorf("fill box = %q", box)
	}
	for _, want := range []string{"var(--ink-ffffff-on-333333)", `data-fill="333333" data-kind="text">plain<`} {
		if !strings.Contains(content, want) {
			t.Errorf("missing %s in %s", want, content)
		}
	}
	if paper.cellFill != "" {
		t.Errorf("the cell's fill outlives it: %q", paper.cellFill)
	}
	content, box = paper.cellContent(testCell(bare))
	if box != "" || strings.Contains(content, "data-fill") || !strings.Contains(content, "var(--ink-808080)") {
		t.Errorf("a cell without a fill = %q %s", box, content)
	}
	dark, light, rules := fillInksCSS(paper.doc)
	for _, want := range []string{"--fill-333333: #333333;", "--ink-on-333333: var(--ink);"} {
		if !strings.Contains(light, want) {
			t.Errorf("light theme lacks %s: %s", want, light)
		}
	}
	if !strings.Contains(dark, "--fill-333333: #333333;") || !strings.Contains(rules, `[data-fill-box="333333"]`) {
		t.Errorf("a dark fill stays in the dark theme and is painted: %s / %s", dark, rules)
	}
}

// On a page canvas (decision 107) an unfilled cell's text is on the canvas, a filled cell's on
// the cell's own fill.
func TestCellContentOnACanvas(t *testing.T) {
	plain := map[string]any{"type": "text", "text": "plain"}
	filled := map[string]any{"id": "cell-1", "fill": "#ffff00", "content": []any{plain}}
	bare := map[string]any{"id": "cell-2", "content": []any{plain}}
	grid := map[string]any{"schema_version": tablemodel.Version, "cells": []any{filled, bare}}
	document := map[string]any{"text_paint": map[string]any{"canvas": "#23373b"},
		"nodes": map[string]any{"t": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "table_grid", "grid": grid}}}}}
	paper := testPaper(document, nil)
	if content, _ := paper.cellContent(testCell(filled)); !strings.Contains(content, `data-fill="ffff00"`) {
		t.Errorf("filled cell on the canvas = %s", content)
	}
	if content, _ := paper.cellContent(testCell(bare)); !strings.Contains(content, `data-fill="23373b"`) {
		t.Errorf("unfilled cell on the canvas = %s", content)
	}
}
