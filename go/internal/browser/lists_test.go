package browser

import "testing"

// Decision 127: a list and a text-marked item show no list style; an item whose marker a beamer
// theme draws shows its shape, and the check rejects a page that shows another.
func TestListStylesOfDrawnMarkers(t *testing.T) {
	structures := []projectedNode{readNode(map[string]any{"id": "l", "type": "unordered_list"}, "children"), readNode(map[string]any{"id": "i", "type": "list_item"}, "children")}
	nodes := map[string]any{"l": map[string]any{"id": "l", "type": "unordered_list"},
		"i": map[string]any{"id": "i", "type": "list_item", "marker": map[string]any{"shape": "disc"}}}
	good := map[string]any{"lists": []any{
		map[string]any{"id": "l", "type": "unordered_list", "tag": "ul", "list_style": "none"},
		map[string]any{"id": "i", "type": "list_item", "tag": "li", "list_style": "disc"}}}
	validateLists(readDOM(good), structures, nodes)
	asMap(fetchList(good, "lists")[1])["list_style"] = "none"
	if got := failure(func() { validateLists(readDOM(good), structures, nodes) }); got != "Browser changed semantic list elements or markers" {
		t.Errorf("marker shown as none: %q", got)
	}
}
