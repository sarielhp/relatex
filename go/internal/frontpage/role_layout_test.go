package frontpage

import (
	"reflect"
	"testing"
)

func TestDecodeAndEncodeRoleLayout(t *testing.T) {
	call := int64(2)
	rows := []map[string]any{
		{"kind": "page", "type": "number", "page": int64(1)},
		{
			"kind": "role_layout",
			"page": int64(2),
			"boxes": []any{
				map[string]any{"role": "authors", "inst": int64(1), "call": int64(2), "x0": int64(100), "y0": int64(200), "x1": int64(300), "y1": int64(220), "baseline_y": int64(215)},
			},
		},
		{
			"kind": "role_layout",
			"page": int64(1),
			"boxes": []any{
				map[string]any{"role": "title", "inst": int64(0), "x0": int64(10), "y0": int64(20), "x1": int64(400), "y1": int64(50), "baseline_y": int64(42)},
			},
		},
	}
	got := DecodeRoleLayout(rows)
	want := []RoleLayoutPage{
		{Page: 1, Boxes: []RoleLayoutBox{{Role: "title", Inst: 0, X0: 10, Y0: 20, X1: 400, Y1: 50, BaselineY: 42}}},
		{Page: 2, Boxes: []RoleLayoutBox{{Role: "authors", Inst: 1, Call: &call, X0: 100, Y0: 200, X1: 300, Y1: 220, BaselineY: 215}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DecodeRoleLayout = %+v, want %+v", got, want)
	}

	encoded := EncodeRoleLayout(got)
	round, ok := DecodeRoleLayoutJSON(encoded)
	if !ok || !reflect.DeepEqual(round, got) {
		t.Fatalf("round-trip = (%v, %+v), want (true, %+v)", ok, round, got)
	}

	cloned := CloneRoleLayout(got)
	*cloned[1].Boxes[0].Call = 99
	if *got[1].Boxes[0].Call != 2 {
		t.Fatalf("CloneRoleLayout did not deep-copy Call pointer")
	}
}

func TestDecodeRoleLayoutInvalid(t *testing.T) {
	if got := DecodeRoleLayout([]map[string]any{{"kind": "page", "page": int64(1)}}); got != nil {
		t.Fatalf("expected nil when absent, got %+v", got)
	}
	bad := []map[string]any{{"kind": "role_layout", "page": int64(0), "boxes": []any{}}}
	if got := DecodeRoleLayout(bad); got != nil {
		t.Fatalf("expected nil for page 0, got %+v", got)
	}
	badCall := []any{map[string]any{"page": int64(1), "boxes": []any{
		map[string]any{"role": "authors", "inst": int64(1), "call": int64(0), "x0": int64(0), "y0": int64(0), "x1": int64(1), "y1": int64(1), "baseline_y": int64(1)},
	}}}
	if _, ok := DecodeRoleLayoutJSON(badCall); ok {
		t.Fatalf("expected DecodeRoleLayoutJSON to reject call=0")
	}
	extraKey := []any{map[string]any{"page": int64(1), "extra": true, "boxes": []any{}}}
	if _, ok := DecodeRoleLayoutJSON(extraKey); ok {
		t.Fatalf("expected DecodeRoleLayoutJSON to reject unknown page key")
	}
}

func TestRoleMarkFormulas(t *testing.T) {
	rows := []map[string]any{
		{"kind": "math", "formula": int64(1), "role_mark": true},
		{"kind": "math", "formula": int64(2), "role_mark": false},
		{"kind": "math", "formula": int64(3)},
		{"kind": "math", "formula": int64(4), "role_mark": true},
	}
	got := RoleMarkFormulas(rows)
	want := map[int64]bool{1: true, 4: true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RoleMarkFormulas = %v, want %v", got, want)
	}
	if empty := RoleMarkFormulas([]map[string]any{{"kind": "math", "formula": int64(1)}}); empty != nil {
		t.Fatalf("expected nil when no role_mark present, got %v", empty)
	}
}
