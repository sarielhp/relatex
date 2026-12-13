package fontmodel

import (
	"reflect"
	"testing"
)

func TestDecodeFontItemsPopulatesAllFields(t *testing.T) {
	raw := []any{
		map[string]any{
			"font_name":  "F1",
			"css_family": "ltd-0123456789abcdef",
			"families":   []any{"Libertinus Serif", "Times"},
			"generic":    "serif",
			"file": map[string]any{
				"name":   "0123456789abcdef-face.otf",
				"source": "/fonts/face.otf",
				"sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			},
		},
	}
	items := decodeFontItems(raw)
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	got := items[0]
	if got.FontName != "F1" || got.Generic != "serif" || !reflect.DeepEqual(got.Families, []string{"Libertinus Serif", "Times"}) {
		t.Fatalf("unexpected FontItem: %+v", got)
	}
	if got.File == nil || got.File.Source != "/fonts/face.otf" {
		t.Fatalf("unexpected LinkedFont: %+v", got.File)
	}
}
