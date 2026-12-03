package floats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

func entity(id int64, kind string, class printtree.Class, parent, scopeParent, context int64) printtree.Entity {
	e := printtree.Entity{ID: id, Type: kind, Class: class, Parent: parent, ScopeParent: scopeParent}
	if context != 0 {
		e.Info = map[string]any{"context": float64(context)}
	}
	return e
}

// A figure (context 10) holds a caption in a minipage, a footnote set in the caption, a list whose item holds a
// theorem, and a display; a caption and a list outside every float belong to none.
func floatsFixture() *Floats {
	entities := []printtree.Entity{
		entity(1, "float", printtree.ClassBox, 0, 0, 10),
		entity(2, "minipage", printtree.ClassBox, 1, 0, 0),
		entity(3, "caption", printtree.ClassBox, 2, 0, 11),
		entity(4, "note", printtree.ClassBox, 3, 0, 12),
		entity(5, "list", printtree.ClassScope, 4, 0, 13), // a list in the caption's footnote
		entity(6, "list", printtree.ClassScope, 1, 0, 14),
		entity(7, "item", printtree.ClassScope, 1, 6, 15),
		entity(8, "theorem", printtree.ClassScope, 1, 7, 16),
		entity(9, "display", printtree.ClassBox, 1, 7, 17),
		entity(20, "caption", printtree.ClassBox, 0, 0, 21),
		entity(22, "list", printtree.ClassScope, 0, 0, 23),
	}
	// Paragraph contexts: 30 opened in the minipage (a body paragraph), 31 in the footnote, 32 in the main text.
	return New(entities, map[int64]int64{30: 2, 31: 4, 32: 0})
}

func TestFloatMembershipStopsAtTheNearestPartition(t *testing.T) {
	f := floatsFixture()
	if !f.IsFloat(10) || f.IsFloat(11) {
		t.Fatal("IsFloat: only the float's own context")
	}
	if float, ok := f.FloatOf(11); !ok || float != 10 {
		t.Fatalf("caption in a minipage of the float: got %d %v", float, ok)
	}
	if float, ok := f.FloatOf(21); !ok || float != 0 {
		t.Fatalf("caption outside every float: got %d %v", float, ok)
	}
	if _, ok := f.DisplayFloat(14); ok {
		t.Fatal("a list is no display")
	}
	if float, ok := f.DisplayFloat(17); !ok || float != 10 {
		t.Fatalf("display in an item of the float: got %d %v", float, ok)
	}
	if float, _ := f.FloatOf(13); float != 0 {
		t.Fatalf("a list in a caption's footnote prints at the page foot: got float %d", float)
	}
	if float, ok := f.FloatOf(31); !ok || float != 0 {
		t.Fatalf("paragraph in the caption's footnote: got float %d %v", float, ok)
	}
	if float, ok := f.FloatOf(30); !ok || float != 10 {
		t.Fatalf("paragraph in the float's minipage: got %d %v", float, ok)
	}
	if float, ok := f.FloatOf(32); !ok || float != 0 {
		t.Fatalf("paragraph in the main text: got %d %v", float, ok)
	}
	if _, ok := f.FloatOf(99); ok {
		t.Fatal("a context the tree does not know is not placed")
	}
}

func TestFloatMembersAreTheOutermostStructures(t *testing.T) {
	f := floatsFixture()
	if got := f.Members(10); len(got) != 1 || got[0] != 14 {
		t.Fatalf("direct members of the float: got %v, want [14] (the item and theorem are held by the list)", got)
	}
	if _, ok := f.MemberFloat(16); ok {
		t.Fatal("a theorem in an item of a member list is no direct member")
	}
	if _, ok := f.MemberFloat(23); ok {
		t.Fatal("a list outside every float is no member")
	}
	if _, ok := f.MemberFloat(13); ok {
		t.Fatal("a list in a caption's footnote is no member")
	}
}

func TestNoTreeKnowsNothing(t *testing.T) {
	f := New(nil, nil)
	if f.Treed() || f.IsFloat(1) {
		t.Fatal("an empty tree holds no float")
	}
	if _, ok := f.FloatOf(1); ok {
		t.Fatal("an empty tree places no context")
	}
}

// The kernel's answer without a floats area (areas.NoFloats) is the empty tree's, and the registry hook keeps the
// area's answers.
func TestNoFloatsIsTheEmptyTree(t *testing.T) {
	var empty, none areas.Floats = New(nil, nil), areas.NoFloats{}
	for _, context := range []int64{0, 1, 10} {
		if empty.Treed() != none.Treed() || empty.IsFloat(context) != none.IsFloat(context) {
			t.Fatalf("context %d: Treed or IsFloat differ", context)
		}
		for _, ask := range []func(areas.Floats, int64) (int64, bool){areas.Floats.FloatOf, areas.Floats.DisplayFloat, areas.Floats.MemberFloat} {
			a, aok := ask(empty, context)
			b, bok := ask(none, context)
			if a != b || aok != bok {
				t.Fatalf("context %d: the empty tree and NoFloats answer apart", context)
			}
		}
		if len(empty.Members(context)) != len(none.Members(context)) {
			t.Fatalf("context %d: members differ", context)
		}
	}
	tree := []printtree.Entity{entity(1, "float", printtree.ClassBox, 0, 0, 10), entity(2, "minipage", printtree.ClassBox, 1, 0, 0)}
	plugged := areas.FloatsHook(New)(tree, map[int64]int64{30: 2})
	if float, ok := plugged.FloatOf(30); !ok || float != 10 {
		t.Fatalf("hooked area: got %d %v", float, ok)
	}
}
