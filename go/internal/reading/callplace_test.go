package reading

import "testing"

// A footnote called in a formula of a line stands right behind the formula, a second one behind the first; the text that follows the
// formula was read before. A display keeps its call at the end.
func TestACallStandsBehindItsFormula(t *testing.T) {
	formula, before, after := &Span{Type: "math"}, &Span{Type: "text", Text: "The"}, &Span{Type: "text", Text: " ends."}
	block := &Block{Type: "paragraph", Content: []*Span{before, formula, after}}
	evidence := &Evidence{callHosts: map[any]callHost{int64(1): {block, formula}}}
	call := &FlowItem{NoteMark: int64(1)}
	if place := evidence.callPlace(block, call); place != 2 {
		t.Fatalf("place %d, not behind the formula", place)
	}
	block.Content = []*Span{before, formula, {Type: "note_reference"}, after}
	if place := evidence.callPlace(block, call); place != 3 {
		t.Fatalf("place %d, not behind the call before", place)
	}
	block.Type = "display_math"
	if place := evidence.callPlace(block, call); place != 4 {
		t.Fatalf("place %d in a display, not the end", place)
	}
	if place := evidence.callPlace(block, &FlowItem{NoteMark: int64(2)}); place != 4 {
		t.Fatalf("place %d of a call of the text, not the end", place)
	}
}
