package notes

import "testing"

func markBlock(mark int64, extra ...*Span) *Block {
	content := append([]*Span{{Type: "note_reference", Mark: mark, HasMark: true, Text: "1"}}, extra...)
	return &Block{ID: "b", Content: content}
}

// REVTeX 4.1 reads one footnote mark twice (text in its hbox, then the formula $^1$): the second reading is a
// block of that call alone, which leaves no block of its own.
func TestDropRepeatedMarkEmptiesASecondBlockOfTheSameCall(t *testing.T) {
	n := &Notes{}
	called := map[int64]bool{}
	first, second := markBlock(1, &Span{Type: "text", Text: " more"}), markBlock(1)
	n.dropRepeatedMark(first, called)
	n.dropRepeatedMark(second, called)
	if got := len(first.Content); got != 2 {
		t.Fatalf("first block lost content: %d spans", got)
	}
	if got := len(second.Content); got != 0 {
		t.Fatalf("second block of the same call kept %d spans", got)
	}
}

func TestDropRepeatedMarkKeepsAnotherCallAndMixedBlocks(t *testing.T) {
	n := &Notes{}
	called := map[int64]bool{}
	n.dropRepeatedMark(markBlock(1), called)
	other, mixed := markBlock(2), markBlock(1, &Span{Type: "text", Text: "x"})
	n.dropRepeatedMark(other, called)
	n.dropRepeatedMark(mixed, called)
	if len(other.Content) != 1 || len(mixed.Content) != 2 {
		t.Fatal("a different call or a block with text was emptied")
	}
}
