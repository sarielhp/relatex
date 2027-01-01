package reading

import "testing"

// TestForcedLineEndsTheLineWithoutAParagraph reads a slot_fact forced_line as a line that opens inside its paragraph; a
// paragraph boundary at the same item stays the paragraph's.
func TestForcedLineEndsTheLineWithoutAParagraph(t *testing.T) {
	fact := func(kind string, slot int64) SlotFactRecord {
		return SlotFactRecord{Owner: int64(7), Slot: slot, HasSlot: true, Type: kind}
	}
	read := &Evidence{}
	if err := read.initMaps(&StreamInput{SlotFacts: []SlotFactRecord{
		fact("forced_line", 3), fact("paragraph_boundary", 5), fact("forced_line", 5)}}); err != nil {
		t.Fatal(err)
	}
	for slot, want := range map[int64]lineStart{3: forcedLine, 4: noLine, 5: paragraphLine} {
		if got := read.paragraphStarts[ruleKey{int64(7), slot}]; got != want {
			t.Errorf("slot %d opens a line of kind %d, want %d", slot, got, want)
		}
	}
	e, owner, block := boxParagraphs()
	e.paragraphStarts = read.paragraphStarts
	e.breakParagraph(owner, &FlowItem{Type: "text"}, 3)
	if len(block.Content) != 2 || !block.Content[1].LineBreak {
		t.Errorf("want the text and one line break, got %+v", block.Content)
	}
}
