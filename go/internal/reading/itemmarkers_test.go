package reading

import "testing"

// Decision 127: a rule marked as a drawn item marker opens its item's block as the block's
// item_marker, not as a rule span, and the item's first words lose the space after it.
func TestItemMarkerOpensItsBlock(t *testing.T) {
	block := &Block{}
	item := &FlowItem{Type: "unsupported", ItemMarker: "square", HasItemMarker: true}
	if !itemMarkerTaken(block, item, []any{int64(300), int64(300), int64(0), "#3333b3"}) {
		t.Fatal("marked rule not taken")
	}
	marker := block.ItemMarker
	if marker == nil || marker.Shape != "square" || marker.Color != "#3333b3" {
		t.Fatalf("marker = %+v", marker)
	}
	words := dropMarkerSpace(block, &FlowItem{Type: "text", Text: "One", HasText: true, Space: " ", HasSpace: true})
	if words.Space != "" {
		t.Fatalf("space kept: %+v", words)
	}
	if itemMarkerTaken(block, item, []any{int64(300), int64(300), int64(0)}) {
		t.Fatal("a second marked rule in one block is no marker")
	}
}

func TestUnmarkedOrLateRulesStayRules(t *testing.T) {
	if itemMarkerTaken(&Block{}, &FlowItem{Type: "unsupported"}, []any{int64(1), int64(1), int64(0)}) {
		t.Fatal("unmarked rule taken")
	}
	begun := &Block{Content: []*Span{{Type: "text", Text: "x", HasText: true}}}
	if itemMarkerTaken(begun, &FlowItem{ItemMarker: "disc", HasItemMarker: true}, []any{int64(1), int64(1), int64(0)}) {
		t.Fatal("a marked rule after text opens no item")
	}
	plain := &Block{}
	words := &FlowItem{Type: "text", Text: "x", HasText: true, Space: " ", HasSpace: true}
	if dropMarkerSpace(plain, words).Space != " " {
		t.Fatal("space dropped without a marker")
	}
}
