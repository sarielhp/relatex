package accessibility

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A long colour caption keeps its whole text in the item (and its caption field), so the author
// reads the colour phrase at its end before attesting; nothing is cut at 160 characters.
func TestLongColourCaptionTextIsKeptWhole(t *testing.T) {
	filler := strings.Repeat("the measured trace keeps its shape across the whole panel and the axis ", 4)
	caption := "Figure 7: " + filler + "The blue numbers are dashed and the solid red numbers are marked r."
	document := map[string]any{
		"block_order": []any{"c1"},
		"nodes": map[string]any{
			"root": map[string]any{"id": "root", "type": "document", "children": []any{"f1"}},
			"f1":   map[string]any{"id": "f1", "type": "figure_float", "children": []any{"k1"}},
			"k1":   map[string]any{"id": "k1", "type": "float_caption", "children": []any{"c1"}},
			"c1": map[string]any{"id": "c1", "type": "paragraph", "children": []any{},
				"content": []any{map[string]any{"type": "text", "text": caption}}},
		},
	}
	w := fixtureWalk(t, document, nil)
	gaps, _ := colourItems(w.document, w)
	if len(gaps) != 1 {
		t.Fatalf("colour gaps = %v", gaps)
	}
	if gaps[0].Text != caption {
		t.Errorf("text clipped (len %d, want %d): %q", len(gaps[0].Text), len(caption), gaps[0].Text[:80])
	}
	record := itemMap(gaps[0]).(map[string]any)
	if record["caption"] != caption {
		t.Errorf("caption field clipped: len %v", len(record["caption"].(string)))
	}
	if !strings.Contains(record["text"].(string), "blue numbers are dashed") {
		t.Errorf("colour phrase missing from text: %q", record["text"])
	}
}

func textPtr(value string) *string { return &value }
func intPtr(value int64) *int64    { return &value }

// A bare tabular outside a float gets its source file and line: from the span's own provenance
// when it has one, else from the source map's words.
func TestUnfloatedTablePlace(t *testing.T) {
	document := map[string]any{"block_order": []any{}, "nodes": map[string]any{}}
	sourceMap := map[string]any{"words": []any{
		map[string]any{"text": "Name", "origins": []any{map[string]any{"file": "main.tex", "line": int64(7)}}},
		map[string]any{"text": "Count", "origins": []any{map[string]any{"file": "main.tex", "line": int64(7)}}},
	}}
	w := fixtureWalk(t, document, sourceMap)
	cell := func(text string) *paperdoc.Cell {
		return &paperdoc.Cell{Content: []*paperdoc.Span{{Type: "text", Text: textPtr(text)}}}
	}
	span := &paperdoc.Span{Type: "table_grid", ID: textPtr("g1"),
		Grid: &paperdoc.Grid{Cells: []*paperdoc.Cell{cell("Name"), cell("Count")}}}
	if place := tablePlace(span, w); place.File != "main.tex" || place.Line != 7 {
		t.Errorf("place from source map = %+v, want main.tex:7", place)
	}
	provenance := &paperdoc.Span{Type: "text", Text: textPtr("Cats"), SourceFile: textPtr("ch.tex"), SourceLine: intPtr(11)}
	span.Grid.Cells[0].Content = []*paperdoc.Span{provenance}
	if place := tablePlace(span, w); place.File != "ch.tex" || place.Line != 11 {
		t.Errorf("place from provenance = %+v, want ch.tex:11", place)
	}
}
