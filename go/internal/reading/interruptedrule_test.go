package reading

import "testing"

// A box's paragraph that holds one frame rule per line of the listing nested in it (2611.18517: a
// lstlisting with backgroundcolor in a tcolorbox) paints each rule into the listing's line before
// it. The rule is no block of its own between the lines (that interleaved the paragraph's blocks
// with the listing's), and the paragraph reads on after the rules.
func TestARuleOfAnInterruptedParagraphPaintsIntoTheLineBefore(t *testing.T) {
	e := testEvidence(nil, nil)
	text := &FlowItem{Type: "text", Text: "x", HasText: true}
	rule := &FlowItem{Type: "unsupported", Text: "[rule]", HasText: true, Width: int64(100), HasWidth: true, Height: int64(5), Depth: int64(1), Space: " ", HasSpace: true}
	e.owners.Set(int64(1), &FlowCandidate{Owner: int64(1), Group: "paragraph", Role: "paragraph", Entity: int64(7),
		Items: []*FlowItem{text, text, rule, rule, text}})
	e.owners.Set(int64(2), &FlowCandidate{Owner: int64(2), Group: "paragraph", Role: "code", Entity: int64(8), Items: []*FlowItem{text, text}})
	outer, _ := e.owners.Get(int64(1))
	line, _ := e.owners.Get(int64(2))

	requireReadingSuccess(t, e.trackOwner(outer, 1, 2))
	e.proseBlock(outer, int64(1))
	requireReadingSuccess(t, e.trackOwner(line, 1, 2))
	listing := e.proseBlock(line, int64(1))
	if painted, err := e.paintedIntoBlock(outer, 3, 4, int64(1)); !painted || err != nil {
		t.Fatal("the rules of the interrupted paragraph were not painted into the line before")
	}
	rules := 0
	for _, span := range listing.Content {
		if span.Type == "rule" {
			rules++
		}
	}
	if rules != 2 {
		t.Errorf("the line holds %d rules, want 2", rules)
	}
	// The painted rules are flow items of the line's block, not of the paragraph's last block.
	for slot := int64(3); slot <= 4; slot++ {
		if block := e.SlotBlocks()[SlotKey{1, slot, 1}]; block != listing.ID {
			t.Errorf("rule slot %d names block %q, want %q", slot, block, listing.ID)
		}
	}
	requireReadingSuccess(t, e.trackOwner(outer, 5, 5))
	if last := e.proseBlock(outer, int64(1)); last.ID == listing.ID {
		t.Errorf("the paragraph's rest joined block %v", last.ID)
	}
}

// A paragraph's own rules, read while nothing else was printed inside it, stay in its text.
func TestARuleOfAnUninterruptedParagraphIsNotPainted(t *testing.T) {
	e := testEvidence(nil, nil)
	text := &FlowItem{Type: "text", Text: "x", HasText: true}
	rule := &FlowItem{Type: "unsupported", Text: "[rule]", HasText: true, Width: int64(100), HasWidth: true, Height: int64(5), Depth: int64(1), Space: " ", HasSpace: true}
	e.owners.Set(int64(1), &FlowCandidate{Owner: int64(1), Group: "paragraph", Role: "paragraph", Entity: int64(7),
		Items: []*FlowItem{text, rule, text}})
	outer, _ := e.owners.Get(int64(1))
	requireReadingSuccess(t, e.trackOwner(outer, 1, 1))
	e.proseBlock(outer, int64(1))
	if painted, err := e.paintedIntoBlock(outer, 2, 2, int64(1)); painted || err != nil {
		t.Error("a rule of an uninterrupted paragraph was painted into a block")
	}
}
