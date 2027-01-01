package paperdoc

import (
	"reflect"
	"testing"
)

func TestSemanticsPanelsRoundTrip(t *testing.T) {
	s := SemanticsFromMap(map[string]any{
		"kind": "float",
		"panels": []any{
			map[string]any{"sub": int64(1), "caption": "c", "images": []any{"i"}},
		},
	})
	want := []PanelRef{{1, "c", []string{"i"}}}
	if !reflect.DeepEqual(s.Panels, want) {
		t.Fatalf("Panels = %#v, want %#v", s.Panels, want)
	}
	if _, ok := s.Extra["panels"]; ok {
		t.Fatal("Extra contains panels")
	}
	m := s.Map()
	if !reflect.DeepEqual(PanelRefsFromMap(m["panels"]), want) {
		t.Fatalf("round-trip panels = %#v, want %#v", PanelRefsFromMap(m["panels"]), want)
	}
}

func TestSemanticsWithoutPanelsOmitsMapKey(t *testing.T) {
	m := (&Semantics{}).Map()
	if _, ok := m["panels"]; ok {
		t.Fatal("Map contains panels without Panels")
	}
}
