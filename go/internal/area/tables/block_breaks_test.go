package tables

import "testing"

// The rows of a nested table are blocks of their own: words that meet across two blocks of a
// cell ("Gryz" over "York University") get a line break between them.
func TestBlocksOfACellStayApart(t *testing.T) {
	names, york, toronto := textSpan("Jarek Gryz"), textSpan("York University"), textSpan("Toronto, Canada")
	blocks := map[*Span]int{names: 0, york: 1, toronto: 2}
	got := blockBreaks([]*Span{names, york, toronto}, blocks)
	if len(got) != 5 || !got[1].LineBreak || got[2].Text != "York University" || !got[3].LineBreak {
		t.Fatalf("a break goes between the blocks, got %v", got)
	}
}

// Spans of one block, a space between blocks and a break already there add no break.
func TestNoBreakWhereWordsDoNotMeet(t *testing.T) {
	left, same, spaced, broken := textSpan("one"), textSpan("two"), textSpan(" three"), textSpan("four")
	blocks := map[*Span]int{left: 0, same: 0, spaced: 1, broken: 2}
	if got := blockBreaks([]*Span{left, same, spaced}, blocks); len(got) != 3 {
		t.Errorf("no break expected, got %v", got)
	}
	lineBreak := &Span{Type: "text", Text: " ", HasText: true, LineBreak: true, HasLineBreak: true}
	blocks[lineBreak] = 1
	if got := blockBreaks([]*Span{left, lineBreak, broken}, blocks); len(got) != 3 {
		t.Errorf("no second break expected, got %v", got)
	}
}
