package contrast

import "testing"

// White on a beamer block's coloured title reads in the PDF (decision 083, amendment 1): it is
// adjusted for the page's theorem background, not hidden. White outside a block still is hidden.
func TestBlockInksAreNotHidden(t *testing.T) {
	span := func(color string) any { return map[string]any{"type": "text", "text": "x", "color": color} }
	document := map[string]any{"nodes": map[string]any{
		"b":     map[string]any{"type": "theorem", "children": []any{"title"}, "semantics": map[string]any{"kind": "theorem", "beamer_block": "block"}},
		"title": map[string]any{"type": "paragraph", "children": []any{}, "content": []any{span("#ffffff")}},
		"p":     map[string]any{"type": "paragraph", "children": []any{}, "content": []any{span("#fdfdfd")}},
	}}
	hidden := Hidden(document)
	if hidden["#ffffff"] || !hidden["#fdfdfd"] {
		t.Fatalf("hidden = %v", hidden)
	}
	adjusted := map[string]bool{}
	for _, value := range Adjustments(document)["items"].([]any) {
		adjusted[value.(map[string]any)["ink"].(string)] = true
	}
	if !adjusted["#ffffff"] || adjusted["#fdfdfd"] {
		t.Fatalf("adjusted = %v", adjusted)
	}
}
