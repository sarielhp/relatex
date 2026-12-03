package reading

import "testing"

func TestFlowBlocksFollowAJoinedNumber(t *testing.T) {
	tag := &Span{Type: "text", Text: "(1)", HasText: true}
	display := &Block{ID: "b6", Type: "display_math", Content: []*Span{{Type: "math"}}, Pages: []any{int64(1)}}
	number := &Block{ID: "b7", Type: "paragraph", Content: []*Span{tag}, Pages: []any{int64(1)}}
	note := &Block{ID: "b9", Type: "paragraph", Content: []*Span{{Type: "text", Text: "n", HasText: true}}}
	e := &Evidence{slotBlocks: map[SlotKey]*Block{{38, 1, 1}: display, {37, 1, 1}: number, {50, 1, 2}: note}}
	join(display, number, false)
	report := &Report{Blocks: []*Block{display}, Notes: &NotesReport{NoteBlocks: [][]*Block{{note}}}, HasNotes: true}
	flows := e.FlowBlocks(report)
	if flows[SlotKey{37, 1, 1}] != "b6" || flows[SlotKey{38, 1, 1}] != "b6" || flows[SlotKey{50, 1, 2}] != "b9" {
		t.Fatalf("flow blocks = %v", flows)
	}
	if slots := e.SlotBlocks(); slots[SlotKey{37, 1, 1}] != "b7" {
		t.Fatalf("slot blocks changed: %v", slots)
	}
}
