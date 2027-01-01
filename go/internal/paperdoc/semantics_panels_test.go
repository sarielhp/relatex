package paperdoc

import (
	"reflect"
	"testing"
)

func TestPanelRefsRoundTrip(t *testing.T) {
	refs := []PanelRef{
		{Sub: 2, Caption: "c2", Images: []string{"i3"}},
		{Sub: 1, Caption: "c1", Images: []string{"i1", "i2"}},
	}
	got := PanelRefsFromMap(PanelRefsMap(refs))
	if !reflect.DeepEqual(got, refs) {
		t.Fatalf("round trip = %#v, want %#v", got, refs)
	}
}

func TestPanelRefsFromMapSkipsInvalid(t *testing.T) {
	got := PanelRefsFromMap([]any{
		map[string]any{"sub": int64(0), "caption": "c"},
		"x",
		map[string]any{"sub": int64(1), "caption": ""},
	})
	if got != nil {
		t.Fatalf("PanelRefsFromMap = %#v, want nil", got)
	}
	if got := PanelRefsFromMap(nil); got != nil {
		t.Fatalf("PanelRefsFromMap(nil) = %#v, want nil", got)
	}
}

func TestClonePanelRefsCopiesImages(t *testing.T) {
	original := []PanelRef{{Sub: 1, Caption: "c1", Images: []string{"i1"}}}
	cloned := clonePanelRefs(original)
	cloned[0].Images[0] = "changed"
	if original[0].Images[0] != "i1" {
		t.Fatalf("original image = %q, want %q", original[0].Images[0], "i1")
	}
}
