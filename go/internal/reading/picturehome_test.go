package reading

import (
	"testing"
)

func pictureOwner(entity int64, group string, graphics ...int64) map[string]any {
	items := []any{}
	for _, graphic := range graphics {
		items = append(items, map[string]any{"type": "graphic", "graphic": graphic})
	}
	return map[string]any{"kind": "flow_candidate", "entity": entity, "group": group, "items": items}
}

// A picture's home is the float paragraph TeX set it in (papers3/0593: graphic 5 in figure 33, shipped in an
// adjusted_hbox of body paragraph 39); a picture set in a body paragraph, or in two paragraphs, has none.
func TestPictureHomes(t *testing.T) {
	e := testEvidence([]map[string]any{
		pictureOwner(33, "hbox", 5), pictureOwner(33, "paragraph", 5),
		pictureOwner(39, "adjusted_hbox", 5, 8), pictureOwner(36, "paragraph", 8),
		pictureOwner(39, "paragraph", 9),
		pictureOwner(36, "paragraph", 11), pictureOwner(40, "paragraph", 11),
	}, nil)
	e.floats = map[any]bool{int64(33): true, int64(36): true}
	e.parents = map[any]any{int64(39): int64(38), int64(40): int64(36)}
	homes := e.pictureHomes()
	if homes["5"] != int64(33) || homes["8"] != int64(36) {
		t.Fatalf("homes = %v, want 5 in 33 and 8 in 36", homes)
	}
	if _, ok := homes["9"]; ok {
		t.Fatal("a picture set in a body paragraph got a float home")
	}
	if _, ok := homes["11"]; ok {
		t.Fatal("a picture set in two paragraphs got a home")
	}
	inBody := &FlowItem{Type: "graphic", Graphic: int64(5)}
	if rehomed, err := e.rehomedPicture(inBody, &FlowCandidate{Group: "hbox", Entity: int64(39)}, int64(3)); rehomed || err != nil {
		t.Fatal("a picture shipped in a plain hbox was moved")
	}
	if rehomed, err := e.rehomedPicture(inBody, &FlowCandidate{Group: "adjusted_hbox", Entity: int64(33)}, int64(3)); rehomed || err != nil {
		t.Fatal("a picture shipped in its own float was moved")
	}
}
