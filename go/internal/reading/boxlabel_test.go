package reading

import "testing"

// A tcolorbox titled "Focus Box 2: ..." runs its label with no number and a stale anchor: the label
// names the box's title block; a page anchor stays unowned.
func TestUnnumberedBoxLabelNamesTheBoxTitle(t *testing.T) {
	title := textBlock("title", "paragraph", int64(49), "Focus Box 2: Evaluating Sorting Classic metrics")
	body := textBlock("body", "paragraph", int64(49), "Step 1 is to see.")
	e := testEvidence(nil, []*Block{title, body})
	label := &LabelRecord{Name: "box:banos", Counter: "", Number: "", Anchor: "section*.16",
		Entity: int64(49), TargetEntity: int64(0), Seq: int64(10)}

	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "title" {
		t.Fatalf("box label targets %v, want the box title", got)
	}
	page := *label
	page.Name, page.Anchor = "LastPage", "page.12"
	if got := blockIDs(testTargetBlocks(t, e, &page)); len(got) != 0 {
		t.Fatalf("page anchor targets %v, want none", got)
	}
}

// Such a label carries the state of the heading before the box: the link says "Focus Box 2", not that heading. A label at
// the heading itself names the heading.
func TestBoxLabelAfterAHeadingNamesTheBox(t *testing.T) {
	e := treeHeadingEvidence()
	e.blocks = append(e.blocks, textBlock("title", "paragraph", int64(49), "Focus Box 2: Evaluating"), textBlock("words", "paragraph", int64(49), "Step by step."))
	label := &LabelRecord{Name: "box", Anchor: "section*.16", Entity: int64(49), TargetEntity: int64(0), TreeHeading: 3, HasTreeHeading: true}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "title" {
		t.Errorf("label in the box targets %v, want the box title", got)
	}
	label.Entity = int64(3)
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "chapter" {
		t.Errorf("label at the heading targets %v, want the heading", got)
	}
}
