package paperdoc

import "testing"

// A figure in a beamer frame with allowframebreaks can be split between slides: its image ends
// one page and its caption opens the next, so no structure holds all its members.
func TestMemberParentOfASplitFloatIsNone(t *testing.T) {
	b := &builder{nodes: map[string]*Node{
		"page1": {ID: "page1", Children: []string{"a", "image"}},
		"page2": {ID: "page2", Children: []string{"caption", "b"}},
	}, order: []string{"page1", "page2"}}
	f := &floats{b: b}
	if parent, _ := f.memberParent([]string{"image", "caption"}); parent != nil {
		t.Errorf("a split float has parent %v", parent)
	}
	parent, first := f.memberParent([]string{"caption", "b"})
	if parent == nil || parent.ID != "page2" || first != 0 {
		t.Errorf("members of one page: parent %v at %d", parent, first)
	}
}

// An algorithm float holding a list whose item sets a display equation with the float's own entity (papers6/1467): the
// equation is inside the list structure, so the float's members are the list once and the caption, both children of one
// section, not the equation beside them (its parent is a list item, so no structure would hold all the members).
func TestMemberChildrenHoldsABlockOfAMemberStructureOnce(t *testing.T) {
	b := &builder{identity: Identity{InputSHA256: "x"}}
	f := &floats{b: b, blocks: []*blockIn{
		{id: "1", entity: 7},
		{id: "2", entity: 58},
		{id: "3", entity: 58},
		{id: "4", entity: 9},
		{id: "5", entity: 59},
	}}
	structures := map[string]int64{"1": 30, "2": 30, "3": 30}
	got := f.memberChildren([]int64{58, 59}, structures)
	want := []string{b.uidOf("main", int64(30)), b.uid("block", "5")}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("members %v, want the structure once and the caption %v", got, want)
	}
}
