package paperdoc

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
)

func TestRoleLayoutAndRoleMarkRoundTripAndSchema(t *testing.T) {
	call := int64(1)
	layout := []frontpage.RoleLayoutPage{
		{
			Page: 1,
			Boxes: []frontpage.RoleLayoutBox{
				{Role: "authors", Inst: 1, Call: &call, X0: 1000, Y0: 2000, X1: 5000, Y1: 2800, BaselineY: 2650},
				{Role: "address", Inst: 1, X0: 1000, Y0: 3200, X1: 8000, Y1: 3900, BaselineY: 3750},
			},
		},
	}
	doc := testMinimalDoc(nil)
	doc.RoleLayout = layout
	mathID := "n-" + "1111111111111111111111111111111111111111111111111111111111111111"
	paraID := "n-" + "2222222222222222222222222222222222222222222222222222222222222222"
	doc.Nodes[mathID] = &Node{
		ID: mathID, Type: "math", Children: []string{},
		Provenance: Provenance{InspectionKey: "occ-1", SourceHint: "unavailable"},
		MathML:     new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>∗</mo></math>`),
		Tex:        map[string]any{"status": "unavailable"},
		RoleMark:   true,
	}
	doc.Nodes[paraID] = &Node{
		ID: paraID, Type: "paragraph", Children: []string{mathID},
		Provenance: Provenance{InspectionKey: "block:1", SourceHint: "unavailable"},
		Content:    []*Span{{Type: "math", Node: &mathID}},
	}
	doc.Nodes[doc.Root].Children = []string{paraID}
	doc.MainBlockOrder = []string{paraID}
	doc.BlockOrder = []string{paraID}

	root := filepath.Join("..", "..", "..")
	if err := Check(doc, root); err != nil {
		t.Fatalf("schema check failed: %v", err)
	}
	raw := doc.Map()
	round := FromMap(raw)
	if !reflect.DeepEqual(round.RoleLayout, layout) {
		t.Fatalf("round-trip RoleLayout = %+v, want %+v", round.RoleLayout, layout)
	}
	if _, hasExtra := round.Extra["role_layout"]; hasExtra {
		t.Fatalf("role_layout leaked into Extra: %v", round.Extra)
	}
	if !round.Nodes[mathID].RoleMark {
		t.Fatalf("round-trip node lost RoleMark")
	}
	if _, hasExtra := round.Nodes[mathID].Extra["role_mark"]; hasExtra {
		t.Fatalf("role_mark leaked into node Extra: %v", round.Nodes[mathID].Extra)
	}

	empty := testMinimalDoc(nil)
	if err := Check(empty, root); err != nil {
		t.Fatalf("empty schema check failed: %v", err)
	}
	if _, present := empty.Map()["role_layout"]; present {
		t.Fatalf("empty RoleLayout should omit role_layout key")
	}
}

func TestRoleLayoutAndRoleMarkInvalidStayInExtra(t *testing.T) {
	raw := testMinimalDoc(nil).Map()
	raw["role_layout"] = []any{map[string]any{"page": int64(0), "boxes": []any{}}}
	round := FromMap(raw)
	if round.RoleLayout != nil {
		t.Fatalf("expected nil RoleLayout for invalid page, got %+v", round.RoleLayout)
	}
	if _, ok := round.Extra["role_layout"]; !ok {
		t.Fatalf("expected invalid role_layout to remain in Extra")
	}
	node := NodeFromMap(map[string]any{
		"id": "m1", "type": "math", "children": []any{},
		"provenance": map[string]any{"inspection_key": "occ-1", "source_hint": "unavailable"},
		"role_mark":  false,
	})
	if node.RoleMark {
		t.Fatalf("expected RoleMark false for role_mark: false")
	}
	if _, ok := node.Extra["role_mark"]; !ok {
		t.Fatalf("expected role_mark: false to remain in node Extra")
	}
}

func TestApplyRoleMarks(t *testing.T) {
	doc := testMinimalDoc(nil)
	doc.Nodes["m1"] = &Node{ID: "m1", Type: "math", Provenance: Provenance{InspectionKey: "occ-1"}}
	doc.Nodes["m2"] = &Node{ID: "m2", Type: "math", Provenance: Provenance{InspectionKey: "occ-2"}}
	doc.Nodes["p1"] = &Node{ID: "p1", Type: "paragraph", Provenance: Provenance{InspectionKey: "occ-1"}}
	occs := []MathOccurrenceIn{{ID: "occ-1", Formula: 10}, {ID: "occ-2", Formula: 20}}
	applyRoleMarks(doc, occs, map[int64]bool{10: true})
	if !doc.Nodes["m1"].RoleMark {
		t.Fatalf("expected m1 to receive RoleMark")
	}
	if doc.Nodes["m2"].RoleMark || doc.Nodes["p1"].RoleMark {
		t.Fatalf("expected m2 and p1 not to receive RoleMark")
	}
}
