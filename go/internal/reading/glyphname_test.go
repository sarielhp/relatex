package reading

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"
)

// A named glyph without a character (marvosym's WashCotton) is a span of its own with its name;
// the space before it and the text after it stay ordinary spans.
func TestNamedUnmappedGlyphIsItsOwnSpan(t *testing.T) {
	e := &Evidence{origins: map[*Span]*SpanOrigin{}}
	block := &Block{ID: "b1"}
	paint := spanPaint{}
	appendItem := func(item *FlowItem) {
		t.Helper()
		if err := e.appendItemText(block, item, paint, nil); err != nil {
			t.Fatal(err)
		}
	}
	appendItem(&FlowItem{Type: "text", Text: "Wash", HasText: true, Space: "", HasSpace: true})
	appendItem(&FlowItem{Type: "text", Text: "[unmapped]", HasText: true, Space: " ", HasSpace: true, GlyphName: "WashCotton", HasGlyphName: true})
	appendItem(&FlowItem{Type: "text", Text: "[unmapped]", HasText: true, Space: "", HasSpace: true, GlyphName: "Tumbler", HasGlyphName: true})
	appendItem(&FlowItem{Type: "text", Text: "x", HasText: true, Space: " ", HasSpace: true})
	want := []any{
		map[string]any{"type": "text", "text": "Wash "},
		map[string]any{"type": "text", "text": "[unmapped]", "glyph_name": "WashCotton"},
		map[string]any{"type": "text", "text": "[unmapped]", "glyph_name": "Tumbler"},
		map[string]any{"type": "text", "text": " x"},
	}
	got := encodeBlocksSlice([]*Block{block})[0]["content"]
	if !canonjson.Equal(got, want) {
		t.Errorf("spans = %v, want %v", got, want)
	}
}
