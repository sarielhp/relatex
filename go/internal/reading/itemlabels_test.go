package reading

import (
	"testing"
)

// itemEvidence: the book's \item in an enumitem list the collector does not observe (algorithm
// lines "1:" and "2:" in compactenumA): each marker box, then the label, then the item's paragraph.
func itemEvidence() *Evidence {
	return testEvidence([]map[string]any{
		{"kind": "flow_candidate", "group": "hbox", "entity": int64(818), "owner": int64(50), "seq": int64(10)},
		{"kind": "label", "name": "line:a", "number": "{{1:}}", "anchor": "Item.104", "entity": int64(818), "seq": int64(11)},
		{"kind": "flow_candidate", "group": "math", "entity": int64(818), "owner": int64(51), "seq": int64(12)},
		{"kind": "flow_candidate", "group": "paragraph", "entity": int64(818), "owner": int64(52), "seq": int64(13)},
		{"kind": "flow_candidate", "group": "hbox", "entity": int64(818), "owner": int64(53), "seq": int64(14)},
		{"kind": "label", "name": "line:b", "number": "{{2:}}", "anchor": "Item.105", "entity": int64(818), "seq": int64(15)},
		{"kind": "flow_candidate", "group": "paragraph", "entity": int64(818), "owner": int64(54), "seq": int64(16)},
	}, []*Block{
		{ID: "b1", Owner: int64(52), Content: []*Span{{Type: "text", Text: "1: Pick a random point.", HasText: true}}},
		{ID: "b2", Owner: int64(54), Content: []*Span{{Type: "text", Text: "12: Return.", HasText: true}}},
	})
}

// TestUnobservedItemLabelNamesTheParagraphItsMarkerOpens: the label names the next paragraph of
// its context when that paragraph opens with the label's marker; another marker ("12:" for
// "2:") names nothing, and a label without an item anchor is not an item.
func TestUnobservedItemLabelNamesTheParagraphItsMarkerOpens(t *testing.T) {
	e := itemEvidence()
	label := func(name string) *LabelRecord {
		for _, row := range e.input.Labels {
			if row.Name == name {
				return row
			}
		}
		return nil
	}
	if blocks := e.unobservedItemBlocks(label("line:a")); len(blocks) != 1 || blocks[0].ID != "b1" {
		t.Errorf("line:a %v", blocks)
	}
	if blocks := e.unobservedItemBlocks(label("line:b")); len(blocks) != 0 {
		t.Errorf("line:b %v", blocks)
	}
	other := &LabelRecord{Name: "x", Number: "1:", Anchor: "section.1", Entity: int64(818), Seq: int64(11)}
	if blocks := e.unobservedItemBlocks(other); len(blocks) != 0 {
		t.Errorf("section label %v", blocks)
	}
}

// TestInlineItemLabelNamesTheParagraphPrintingItsMarkerBox: an inline list (enumerate*,
// inparaenum) sets each marker in a box of the running paragraph, where the item's label follows
// it: the label names that paragraph, which prints the marker as a word even when it also
// prints it elsewhere ("Lemma 3.4 (ii)"). A box printing another marker, a box that is no
// marker of the label's number, or a paragraph that prints the marker glued to a word names nothing.
func TestInlineItemLabelNamesTheParagraphPrintingItsMarkerBox(t *testing.T) {
	box := func(owner, seq int64, text string) map[string]any {
		return map[string]any{"kind": "flow_candidate", "group": "hbox", "entity": int64(42), "owner": owner, "seq": seq,
			"items": []any{map[string]any{"type": "text", "text": text, "space": ""}}}
	}
	evidence := func(marker, printed string) *Evidence {
		return testEvidence([]map[string]any{
			box(1, 1, "Remark 3.5."), box(2, 2, marker),
			{"kind": "flow_candidate", "group": "paragraph", "entity": int64(42), "owner": int64(3), "seq": int64(4)},
		}, []*Block{
			{ID: "b1", Owner: int64(3), Content: []*Span{{Type: "text", Text: printed, HasText: true}, {Type: "math", Occurrence: "m1"}}},
		})
	}
	label := &LabelRecord{Name: "it:b", Number: "{{(ii)}}", Anchor: "Item.18", Entity: int64(42), Seq: int64(3)}
	paragraph := "Remark 3.5. (i) Lemma 3.4 (ii) holds. (ii) Another, by Lemma 3.4 (ii)."
	if blocks := evidence("(ii)", paragraph).unobservedItemBlocks(label); len(blocks) != 1 || blocks[0].ID != "b1" {
		t.Errorf("inline item %v", blocks)
	}
	roman := &LabelRecord{Name: "it:c", Number: "ii", Anchor: "Item.2", Entity: int64(42), Seq: int64(3)}
	if blocks := evidence("(ii)", "Two facts: (i) one, and (ii) two.").unobservedItemBlocks(roman); len(blocks) != 1 {
		t.Errorf("paralist item %v", blocks)
	}
	for marker, printed := range map[string]string{"(iii)": paragraph, "Lemma": paragraph, "(ii)": "Remark 3.5. (i) one x(ii)two"} {
		if blocks := evidence(marker, printed).unobservedItemBlocks(label); len(blocks) != 0 {
			t.Errorf("%q in %q: %v", marker, printed, blocks)
		}
	}
}

// TestInlineItemLabelWithMathAndStaleListTarget: books/0003 item:obvious_affine_a/b sits at the
// end of an enumerate* item after inline math candidates, with a stale TargetEntity from an
// earlier closed enumerate list. listItemEntity clears the stale target when it is not an ancestor
// of Entity (keeping real item and nested-block targets), and unobservedItemBlocks skips math
// candidates between the marker hbox and the label.
func TestInlineItemLabelWithMathAndStaleListTarget(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "flow_candidate", "group": "hbox", "entity": int64(2769), "owner": int64(66013), "seq": int64(10),
			"items": []any{map[string]any{"type": "text", "text": "(A)", "space": ""}}},
		{"kind": "flow_candidate", "group": "math", "entity": int64(2769), "owner": int64(66014), "seq": int64(11)},
		{"kind": "flow_candidate", "group": "paragraph", "entity": int64(2769), "owner": int64(66031), "seq": int64(20)},
	}, []*Block{
		{ID: "b1", Owner: int64(66031), Entity: int64(2769),
			Content: []*Span{{Type: "text", Text: "Observation 24.3.6. (A) Let v be a vertex.", HasText: true}}},
	})
	e.parents = map[any]any{int64(2769): int64(2756), int64(2717): int64(2716)}
	stale := &LabelRecord{Name: "item:obvious_affine_a", Counter: "enumi", Number: "{{(A)}}",
		Anchor: "Item.267", Entity: int64(2769), TargetEntity: int64(2716), Seq: int64(15)}
	if got := e.listItemEntity(stale, stale.TargetEntity); !equalValues(got, int64(0)) {
		t.Fatalf("stale listItemEntity = %v, want 0", got)
	}
	nested := &LabelRecord{Counter: "enumi", Entity: int64(2717), TargetEntity: int64(2716)}
	if got := e.listItemEntity(nested, nested.TargetEntity); !equalValues(got, int64(2716)) {
		t.Fatalf("ancestor listItemEntity = %v, want 2716", got)
	}
	if blocks := e.unobservedItemBlocks(stale); len(blocks) != 1 || blocks[0].ID != "b1" {
		t.Fatalf("unobservedItemBlocks after math = %v, want [b1]", blocks)
	}
}
