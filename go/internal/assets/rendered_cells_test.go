package assets

import (
	"testing"
)

// A TikZ picture in a table cell is rendered like one in a paragraph (third cohort 593, 776).
func TestRenderedSpansInTableCells(t *testing.T) {
	picture := map[string]any{"type": "rendered_graphic", "id": "r2"}
	grid := map[string]any{"cells": []any{map[string]any{"content": []any{map[string]any{"type": "text", "text": "A"}}},
		map[string]any{"content": []any{picture}}}}
	reading := map[string]any{"notes": map[string]any{"notes": []any{}}, "blocks": []any{map[string]any{"content": []any{
		map[string]any{"type": "rendered_graphic", "id": "r1"}, map[string]any{"type": "table_grid", "grid": grid}}}}}
	spans := decodeRenderedSpans(reading)
	if len(spans) != 2 || spans[1].id != "r2" {
		t.Fatalf("rendered spans %v", spans)
	}
}
