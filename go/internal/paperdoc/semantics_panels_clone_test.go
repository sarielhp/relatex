package paperdoc

import (
	"reflect"
	"testing"
)

func TestSemanticsClonePanels(t *testing.T) {
	original := &Semantics{
		Kind:   new("float"),
		Panels: []PanelRef{{Sub: 1, Caption: "c", Images: []string{"i"}}},
	}
	cloned := original.clone()
	if !reflect.DeepEqual(cloned.Panels, original.Panels) {
		t.Fatalf("clone().Panels = %#v, want %#v", cloned.Panels, original.Panels)
	}
	cloned.Panels[0].Images[0] = "changed"
	if got := original.Panels[0].Images[0]; got != "i" {
		t.Fatalf("mutating clone changed original: got %q, want %q", got, "i")
	}
}
