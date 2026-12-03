package reading

import (
	"testing"
)

// A \label in a footnote's text records the section's counter but the footnote's number and anchor
// (equation.11-footnote.4): it names the footnote, not the section heading (papers2/0355 fraction).
func TestFootnoteLabelNamesItsNote(t *testing.T) {
	heading := textBlock("heading", "section", int64(36), "B. The nanoflares")
	note := textBlock("note", "paragraph", int64(41), "4A more proper estimation")
	records := []map[string]any{
		{"kind": "note", "type": "body", "seq": int64(1), "entity": int64(41), "number": "4", "note": int64(4)},
	}
	e := testEvidence(records, []*Block{heading, note})
	label := &LabelRecord{Name: "fraction", Counter: "subsection", Number: "4", Anchor: "equation.11-footnote.4",
		Entity: int64(41), TargetEntity: int64(36), Seq: int64(10)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "note" {
		t.Fatalf("footnote label targets %v, want its note", got)
	}
	other := *label
	other.Anchor, other.Number = "subsection.2.2", "2.2"
	if got := blockIDs(testTargetBlocks(t, e, &other)); len(got) != 1 || got[0] != "heading" {
		t.Fatalf("section label targets %v, want the heading", got)
	}
}
