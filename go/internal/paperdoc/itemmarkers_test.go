package paperdoc

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"
)

func rejectsMarker(node *Node) (failed bool) {
	defer func() { failed = recover() != nil }()
	validateItemMarker(node)
	return false
}

// Decision 127: only a list item has a marker, a known shape in an optional colour.
func TestItemMarkerValidation(t *testing.T) {
	validateItemMarker(NodeFromMap(map[string]any{"type": "list_item", "marker": map[string]any{"shape": "square", "color": "#3333b3"}}))
	validateItemMarker(NodeFromMap(map[string]any{"type": "list_item", "marker": map[string]any{"shape": "disc"}}))
	cases := []struct {
		kind   string
		marker any
	}{
		{"paragraph", map[string]any{"shape": "disc"}},
		{"list_item", map[string]any{"shape": "star"}},
		{"list_item", map[string]any{"shape": "disc", "color": "red"}},
		{"list_item", map[string]any{"shape": "disc", "size": int64(3)}},
		{"list_item", "disc"},
	}
	for _, c := range cases {
		if !rejectsMarker(NodeFromMap(map[string]any{"type": c.kind, "marker": c.marker})) {
			t.Errorf("accepted %s %v", c.kind, c.marker)
		}
	}
}

// A list item takes the item_marker of its first block.
func TestListItemTakesItsFirstBlocksMarker(t *testing.T) {
	marker := map[string]any{"shape": "disc"}
	b := &builder{reading: readingOf(map[string]any{"blocks": []any{map[string]any{"id": "b1", "item_marker": marker}, map[string]any{"id": "b2"}}})}
	found := b.itemMarker(&structureNodeIn{content: []structureItemIn{{block: new("b1")}}})
	if found == nil || !canonjson.Equal(found.Map(), marker) {
		t.Fatalf("marker = %v", found)
	}
	if has := b.itemMarker(&structureNodeIn{content: []structureItemIn{{block: new("b2")}}}) != nil; has {
		t.Fatal("unmarked block gave a marker")
	}
}
