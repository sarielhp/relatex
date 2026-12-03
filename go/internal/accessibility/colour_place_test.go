package accessibility

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// placedFixture is a figure with a table and a caption naming a colour, and a source map with the
// caption's words.
func placedFixture() (document, sourceMap map[string]any) {
	cell := map[string]any{"row": int64(0), "column": int64(0), "content": []any{map[string]any{"type": "text", "text": "x"}}}
	document = map[string]any{
		"block_order": []any{"c1"},
		"nodes": map[string]any{
			"f1": map[string]any{"id": "f1", "type": "figure_float", "children": []any{"p1", "k1"}},
			"p1": map[string]any{"id": "p1", "type": "paragraph", "children": []any{}, "content": []any{
				map[string]any{"type": "table_grid", "id": "g1", "grid": map[string]any{"cells": []any{cell}}}}},
			"k1": map[string]any{"id": "k1", "type": "float_caption", "children": []any{"c1"}},
			"c1": map[string]any{"id": "c1", "type": "paragraph", "children": []any{}, "content": []any{
				map[string]any{"type": "text", "text": "Figure 3.2: The red edges of the tree."}}},
		},
	}
	words := []any{}
	for _, text := range []string{"The", "red", "edges", "of", "the", "tree."} {
		words = append(words, map[string]any{"text": text, "origins": []any{map[string]any{"file": "a/b.tex", "line": int64(41)}}})
	}
	return document, map[string]any{"words": words}
}

// An item carries the file and line of its caption's words, and a table its place in its float.
func TestItemsCarryTheirSourcePlace(t *testing.T) {
	document, sourceMap := placedFixture()
	walker := fixtureWalk(t, document, sourceMap)
	colours, _ := colourItems(walker.document, walker)
	if len(colours) != 1 {
		t.Fatalf("colour items = %v", colours)
	}
	item, _ := itemMap(colours[0]).(map[string]any)
	if item["file"] != "a/b.tex" || item["line"] != int64(41) || item["number"] != "3.2" || item["float"] != "figure_float" {
		t.Errorf("colour item = %v", item)
	}
	grid := walker.nodes["p1"].Content[0]
	tables, _, failure := tableItems([]*paperdoc.Span{grid}, walker)
	if failure != nil {
		t.Fatal(failure)
	}
	if len(tables) != 1 {
		t.Fatalf("table items = %v", tables)
	}
	table, _ := itemMap(tables[0]).(map[string]any)
	if table["file"] != "a/b.tex" || table["line"] != int64(41) || table["table"] != int64(1) || table["of"] != int64(1) {
		t.Errorf("table item = %v", table)
	}
}

// Without a source map the items have no place, and nothing fails.
func TestItemsWithoutASourceMapHaveNoPlace(t *testing.T) {
	document, _ := placedFixture()
	walker := fixtureWalk(t, document, nil)
	gaps, _ := colourItems(walker.document, walker)
	item, _ := itemMap(gaps[0]).(map[string]any)
	if _, has := item["file"]; has {
		t.Errorf("colour item = %v", item)
	}
	if item["caption"] == "" || item["number"] != "3.2" {
		t.Errorf("colour item = %v", item)
	}
}
