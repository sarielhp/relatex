package accessibility

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// A float caption naming colours is a 1.4.1 item; a paragraph naming one is not.
func TestColourItemsAreCaptionsNamingColours(t *testing.T) {
	text := func(id, value string) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": value}}}
	}
	document := map[string]any{
		"block_order": []any{"p1", "c1", "c2"},
		"nodes": map[string]any{
			"root": map[string]any{"id": "root", "type": "document", "children": []any{"p1", "f1"}},
			"f1":   map[string]any{"id": "f1", "type": "figure_float", "children": []any{"k1"}},
			"k1":   map[string]any{"id": "k1", "type": "float_caption", "children": []any{"c1", "c2"}},
			"p1":   text("p1", "The red line in the text."),
			"c1":   text("c1", "Figure 1: the bound (red) and the samples (blue dots)."),
			"c2":   text("c2", "A red-black tree."),
		},
	}
	walker := fixtureWalk(t, document, nil)
	typed, _ := colourItems(walker.document, walker)
	items := make([]any, len(typed))
	for index, entry := range typed {
		items[index] = itemMap(entry)
	}
	caption := "Figure 1: the bound (red) and the samples (blue dots)."
	want := []any{map[string]any{"block": "c1", "colours": []any{"red", "blue"}, "text": caption, "caption": caption,
		"float": "figure_float", "number": "1", "sha256": CaptionSHA(caption + "\nA red-black tree.")}}
	if !canonjson.Equal(items, want) {
		t.Errorf("colour items = %v", items)
	}
}
