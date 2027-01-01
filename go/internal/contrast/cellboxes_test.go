package contrast

import (
	"maps"
	"slices"
	"testing"
)

// boxedCell is a blue cell (source cell 2) holding content, in a table that prints the cell's fill, a yellow box from x 100000
// to 600000 and glyphs of the cell at the given places, 100000 wide.
func boxedCell(starts []float64, content ...any) map[string]any {
	cell := filledCell("#000099", content...)
	cell["id"], cell["source_cell"] = "c", int64(2)
	table := cellTable(cell)
	glyphs := []any{}
	for _, x := range starts {
		glyphs = append(glyphs, map[string]any{"cell": int64(2), "baseline_sp": []any{x, 500000.0}, "width_sp": 100000.0})
	}
	area := func(color string, left, width float64, leader bool) map[string]any {
		return map[string]any{"color": color, "in_row": true, "native_leader": leader, "rect_sp": []any{left, 0.0, width, 700000.0}}
	}
	grid := table["grid"].(map[string]any)
	grid["native_fragments"] = []any{map[string]any{"glyphs": glyphs, "rules": []any{
		area("#000099", 0, 900000, true), area("#ffff00", 100000, 500000, false),
	}}}
	return table
}

// Content whose every glyph is on the box is on the box; a glyph beside it, a picture among the content or no glyph at all
// leaves the content on the cell's fill.
func TestACellBoxHoldsTheWholeContent(t *testing.T) {
	word := colored("#ffffff")
	boxes := func(table map[string]any) map[string]string { return CellBoxes(table["grid"].(map[string]any)) }
	if found := boxes(boxedCell([]float64{100000, 500000}, word)); !maps.Equal(found, map[string]string{"c": "#ffff00"}) {
		t.Errorf("boxes = %v", found)
	}
	for name, table := range map[string]map[string]any{
		"a glyph beside the box": boxedCell([]float64{100000, 500001}, word),
		"no glyph":               boxedCell(nil, word),
		"a picture":              boxedCell([]float64{100000}, word, map[string]any{"type": "image"}),
	} {
		if found := boxes(table); len(found) != 0 {
			t.Errorf("%s: boxes = %v", name, found)
		}
	}
	plain := boxedCell([]float64{100000}, word)
	delete(plain["grid"].(map[string]any)["cells"].([]any)[0].(map[string]any), "fill")
	if found := boxes(plain); len(found) != 0 {
		t.Errorf("a cell without a fill: boxes = %v", found)
	}
}

// The inks of boxed content are measured against the box, and the page still paints the cell's own fill.
func TestInksOnACellBox(t *testing.T) {
	document := map[string]any{"nodes": map[string]any{"t": map[string]any{"type": "paragraph",
		"content": []any{boxedCell([]float64{100000}, colored("#ffffff"))}}}}
	if inks := Inks(document); !slices.Equal(inks["#ffffff"], []string{"fill:#ffff00"}) {
		t.Errorf("inks = %v", inks)
	}
	if fills := Fills(document); !slices.Equal(fills, []string{"#000099", "#ffff00"}) {
		t.Errorf("fills = %v", fills)
	}
}
