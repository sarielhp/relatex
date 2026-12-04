package reading

import "testing"

// A \footnote swallows the word space after it, so two note marks print solid even when the
// source sets a space between them; the collector records that space before the second marker
// in another font (space_style). It is not part of the marker's text (papers4/1138).
func TestNoteMarkerAfterAnotherMarkerDropsItsSwallowedSpace(t *testing.T) {
	e := &Evidence{notes: &readingNotes{}}
	block := &Block{}
	requireReadingSuccess(t, e.appendNoteMarker(block, &FlowItem{
		Type: "text", Text: "*", HasText: true, Space: " ", HasSpace: true, NoteMark: int64(1),
	}))
	requireReadingSuccess(t, e.appendNoteMarker(block, &FlowItem{
		Type: "text", Text: "+", HasText: true, Space: " ", HasSpace: true,
		SpaceStyle: int64(17), HasSpaceStyle: true, NoteMark: int64(2),
	}))
	if len(block.Content) != 2 {
		t.Fatalf("spans = %d, want 2", len(block.Content))
	}
	if got := block.Content[0].Text; got != " *" {
		t.Errorf("first marker text = %q, want %q", got, " *")
	}
	if got := block.Content[1].Text; got != "+" {
		t.Errorf("second marker text = %q, want %q", got, "+")
	}
}

// A marker after ordinary text opens with that text's word space, which it must keep.
func TestNoteMarkerAfterTextKeepsItsWordSpace(t *testing.T) {
	e := &Evidence{notes: &readingNotes{}}
	block := &Block{Content: []*Span{{Type: "text", Text: "Word"}}}
	requireReadingSuccess(t, e.appendNoteMarker(block, &FlowItem{
		Type: "text", Text: "*", HasText: true, Space: " ", HasSpace: true, NoteMark: int64(1),
	}))
	if len(block.Content) != 2 {
		t.Fatalf("spans = %d, want 2", len(block.Content))
	}
	if got := block.Content[1].Text; got != " *" {
		t.Errorf("marker text = %q, want %q", got, " *")
	}
}
