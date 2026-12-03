package reading

import (
	"testing"
)

// A class's \label{LastBibItem}, set after the bibliography, names the last entry printing its
// number, not the heading of the section the bibliography follows.
func TestLastBibItemNamesTheLastBibliographyEntry(t *testing.T) {
	heading := textBlock("ack", "heading", int64(5), "Acknowledgements")
	first := textBlock("b12", "paragraph", int64(6), "[12] A. Author, Title (2006).")
	last := textBlock("b13", "paragraph", int64(7), "[13] B. Author, Title (1990).")
	e := testEvidence(nil, []*Block{heading, first, last})
	label := &LabelRecord{Name: "LastBibItem", Counter: "enumiv", Number: "13", Entity: int64(5),
		TargetEntity: int64(5), Seq: int64(900)}

	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "b13" {
		t.Fatalf("LastBibItem targets %v, want the entry printing [13]", got)
	}
	label.Number = "99"
	if got := blockIDs(e.lastBibliographyItem(label)); len(got) != 0 {
		t.Fatalf("a number no entry prints targets %v, want none", got)
	}
}

// An author-year style prints no number (REVTeX's rmp, third cohort 599): LastBibItem names the
// block of the entry recorded with its number.
func TestLastBibItemNamesTheEntryRecordedWithItsNumber(t *testing.T) {
	heading := textBlock("refs", "heading", int64(5), "REFERENCES")
	entry := func(id string, number int64, text string) *Block {
		return &Block{ID: id, Type: "paragraph", Entity: int64(6),
			Content: []*Span{{Type: "text", Text: text, HasText: true, Citation: Citation{BibliographyEntry: number, HasBibEntry: true}}}}
	}
	e := testEvidence([]map[string]any{
		{"kind": "diagnostic", "code": "bibliography_anchor", "entry": int64(1), "number": "1"},
		{"kind": "diagnostic", "code": "bibliography_anchor", "entry": int64(2), "number": "2"},
	}, []*Block{heading, entry("b1", 1, "Abel, 2001."), entry("b2", 2, "Zygo, 2011.")})
	label := &LabelRecord{Name: "LastBibItem", Counter: "enumiv", Number: "2"}
	if got := blockIDs(e.lastBibliographyItem(label)); len(got) != 1 || got[0] != "b2" {
		t.Fatalf("LastBibItem targets %v, want the entry recorded as 2", got)
	}
}
