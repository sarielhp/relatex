package lists

import (
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

func entity(id int64, kind string, parent, scope int64, info map[string]any) printtree.Entity {
	return printtree.Entity{ID: id, Type: kind, Parent: parent, ScopeParent: scope, Info: info}
}

// drawnTree is the tree of an enumerate in a TikZ node (picture 1, through a minipage) and an itemize after it.
func drawnTree() []printtree.Entity {
	return []printtree.Entity{
		entity(1, "picture", 0, 0, map[string]any{"picture": float64(1), "picture_kind": "tikz"}),
		entity(2, "minipage", 1, 0, nil),
		entity(3, "list", 2, 0, map[string]any{"context": float64(1), "role": "ordered_list"}),
		entity(4, "item", 2, 3, map[string]any{"context": float64(2), "role": "list_item"}),
		entity(5, "label", 2, 4, map[string]any{"context": float64(1)}),
		entity(6, "item", 2, 3, map[string]any{"context": float64(3), "role": "list_item"}),
		entity(7, "list", 0, 0, map[string]any{"context": float64(4), "role": "unordered_list"}),
		entity(8, "item", 0, 7, map[string]any{"context": float64(5), "role": "list_item"}),
	}
}

// TestDrawnInIsThePictureOnTheListsBoxChain: a list set inside a picture (through a minipage) is drawn in it; a list
// outside every picture, and a context the tree has no list for, are drawn nowhere.
func TestDrawnInIsThePictureOnTheListsBoxChain(t *testing.T) {
	l := New(drawnTree(), nil)
	if picture, ok := l.DrawnIn(1); !ok || picture != 1 {
		t.Errorf("list 1: %d %v", picture, ok)
	}
	for _, context := range []int64{4, 2, 9} {
		if picture, ok := l.DrawnIn(context); ok {
			t.Errorf("context %d drawn in %d", context, picture)
		}
	}
	if !l.Treed() {
		t.Error("not treed")
	}
}

// TestNoListsIsTheEmptyTree: the kernel's answer without the area is the empty tree's.
func TestNoListsIsTheEmptyTree(t *testing.T) {
	var empty, none areas.Lists = New(nil, nil), areas.NoLists{}
	for _, answer := range []areas.Lists{empty, none} {
		if answer.Treed() {
			t.Error("treed")
		}
		if _, ok := answer.DrawnIn(1); ok {
			t.Error("drawn")
		}
	}
	var hooked areas.Lists = New(drawnTree(), nil)
	if picture, ok := hooked.DrawnIn(1); !ok || picture != 1 {
		t.Errorf("hook: %d %v", picture, ok)
	}
}
