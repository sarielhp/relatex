package html

import (
	"strings"
	"testing"
)

// Decision 127: a drawn marker is the item's list style, painted in its colour by one ::marker rule.
func TestListStyleOfDrawnMarkers(t *testing.T) {
	if got := listStyle(testNode(map[string]any{"type": "unordered_list"})); got != ` style="list-style:none"` {
		t.Fatalf("list: %s", got)
	}
	item := map[string]any{"type": "list_item", "marker": map[string]any{"shape": "disc", "color": "#e32726"}}
	if got := listStyle(testNode(item)); got != ` style="list-style-type:disc" data-marker-color="#e32726"` {
		t.Fatalf("item: %s", got)
	}
	document := map[string]any{"nodes": map[string]any{"a": item, "b": map[string]any{"marker": map[string]any{"shape": "square", "color": "#e32726"}}}}
	if got := itemMarkerCSS(testDoc(document)); got != `li[data-marker-color="#e32726"]::marker{color:#e32726}` {
		t.Fatalf("css: %s", got)
	}
}

func TestListStyleEscapesAndSanitizesMaliciousMarkers(t *testing.T) {
	item := map[string]any{"type": "list_item", "marker": map[string]any{"shape": `disc"><script>`, "color": `red";}</style>`}}
	got := listStyle(testNode(item))
	if strings.Contains(got, "<script>") || strings.Contains(got, "</style>") {
		t.Fatalf("unescaped listStyle: %s", got)
	}
	css := itemMarkerCSS(testDoc(map[string]any{"nodes": map[string]any{"a": item}}))
	if strings.Contains(css, "</style>") || strings.Contains(css, `""`) {
		t.Fatalf("unescaped itemMarkerCSS: %s", css)
	}
}
