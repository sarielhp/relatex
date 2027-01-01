package reading

import (
	"slices"
	"testing"
)

func strayFragmentEvidence(occurrences [][3]int64) *Evidence {
	e := testEvidence(nil, nil)
	items := func(n int) []*FlowItem { return make([]*FlowItem, n) }
	// Owner 1 is the measured copy (10 items), owner 2 the set copy without its hyphen (9 items).
	e.owners.Set(int64(1), &FlowCandidate{Owner: int64(1), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: items(10)})
	e.owners.Set(int64(2), &FlowCandidate{Owner: int64(2), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: items(9)})
	e.owners.Set(int64(3), &FlowCandidate{Owner: int64(3), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: items(4)})
	for _, occurrence := range occurrences {
		e.input.FlowOccurrences = append(e.input.FlowOccurrences, FlowOccurrence{Owner: occurrence[0], First: occurrence[1], Last: occurrence[2]})
	}
	return e
}

func readOccurrences(t *testing.T, e *Evidence) []string {
	t.Helper()
	ids := []string{}
	for _, row := range e.input.FlowOccurrences {
		owner, _ := e.owners.Get(row.Owner)
		requireReadingSuccess(t, e.trackOwner(owner, row.First, row.Last))
		ids = append(ids, e.proseBlock(owner, int64(1)).ID)
	}
	return ids
}

func TestStrayCopyFragmentStaysInItsParagraph(t *testing.T) {
	e := strayFragmentEvidence([][3]int64{{2, 1, 4}, {1, 5, 5}, {2, 5, 7}, {1, 9, 9}, {2, 8, 9}, {3, 1, 4}})
	got := readOccurrences(t, e)
	want := []string{"b1", "b1", "b1", "b1", "b1", "b2"}
	if !slices.Equal(got, want) {
		t.Errorf("blocks %v, want %v", got, want)
	}
	if len(e.diagnostics) != 0 {
		t.Errorf("diagnostics %v, want none", e.diagnostics)
	}
}

func TestParagraphShippingItsFirstSlotIsNoStrayCopy(t *testing.T) {
	e := strayFragmentEvidence([][3]int64{{2, 1, 4}, {3, 1, 4}, {2, 5, 9}})
	if got, want := readOccurrences(t, e), []string{"b1", "b2", "b3"}; !slices.Equal(got, want) {
		t.Errorf("blocks %v, want %v", got, want)
	}
}

// A line of code whose first word is printed behind the code (decision 120) did ship its first slot: it is no copy.
func TestLineWithWordsBehindItIsNoStrayCopy(t *testing.T) {
	e := strayFragmentEvidence([][3]int64{{2, 1, 4}, {1, 5, 5}})
	e.input.Behind = map[SlotKey]bool{{Owner: 1, Slot: 1}: true}
	if got, want := readOccurrences(t, e), []string{"b1", "b2"}; !slices.Equal(got, want) {
		t.Errorf("blocks %v, want %v", got, want)
	}
}

func flowWordItems(words ...string) []*FlowItem {
	items := []*FlowItem{}
	for _, w := range words {
		for i, r := range w {
			if i == 0 && r == ' ' {
				continue
			}
			s := ""
			if i == 1 && w[0] == ' ' {
				s = " "
			}
			items = append(items, &FlowItem{Type: "text", Text: string(r), HasText: true, Space: s, HasSpace: true})
		}
	}
	return items
}

func runTailCase(t *testing.T, first, second []*FlowItem, split int64) *Evidence {
	t.Helper()
	e := testEvidence(nil, nil)
	e.retention = &MathRetention{}
	e.owners.Set(int64(1), &FlowCandidate{Owner: int64(1), Seq: int64(1), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: first})
	e.owners.Set(int64(2), &FlowCandidate{Owner: int64(2), Seq: int64(2), Group: "paragraph", Role: "paragraph", Entity: int64(7), Items: second})
	e.input.FlowOccurrences = []FlowOccurrence{
		{Owner: int64(1), Seq: int64(3), First: 1, Last: split, Page: int64(1)},
		{Owner: int64(2), Seq: int64(4), First: 1, Last: int64(len(second)), Page: int64(1)},
	}
	return e
}

func observeAll(t *testing.T, e *Evidence) {
	t.Helper()
	for _, row := range e.input.FlowOccurrences {
		requireReadingSuccess(t, e.observe(row))
	}
	requireReadingSuccess(t, e.finishCoverage())
}

// An unboxed last line of an incomplete paragraph (amsart's \@makecaption) joins without a space, while an unrelated paragraph opens its own block.
func TestUnboxedTailParagraph(t *testing.T) {
	full := flowWordItems("by", " in", "creasingly", " wide", " margins.")
	tail := flowWordItems("creasingly", " wide", " margins.")
	split := int64(len(full) - len(tail))
	joined := runTailCase(t, full, tail, split)
	observeAll(t, joined)
	if len(joined.blocks) != 1 || len(joined.blocks[0].Content) != 1 ||
		joined.blocks[0].Content[0].Text != "by increasingly wide margins." || len(joined.diagnostics) != 0 {
		t.Fatalf("joined blocks = %+v, diags = %v", joined.blocks, joined.diagnostics)
	}
	separate := runTailCase(t, full, flowWordItems("Another", " ending", " sentence."), split)
	observeAll(t, separate)
	if len(separate.blocks) != 2 {
		t.Fatalf("unrelated blocks = %d, want 2", len(separate.blocks))
	}
}

// An unboxed tail carrying inline math keeps the math in the same paragraph and maps both owners' slots to it.
func TestUnboxedTailWithInlineMathJoinsParagraph(t *testing.T) {
	head := flowWordItems("by", " in")
	tail := append(flowWordItems("creasingly"), &FlowItem{Type: "math", Formula: int64(9), Fragment: int64(9), Position: int64(1), Space: " ", HasSpace: true})
	tail = append(tail, flowWordItems(" wide.")...)
	full := append(append([]*FlowItem(nil), head...), tail...)
	e := runTailCase(t, full, tail, int64(len(head)))
	e.formulas.Set(int64(9), &FormulaCandidate{Seq: int64(1), Formula: int64(9)})
	e.fragments.Set(int64(9), &MathFragment{Fragment: int64(9), Nodes: 1})
	e.retention.Status = "verified"
	e.retention.Occurrences = []RetentionOccurrence{{ID: int64(1), Formula: int64(9), Fragments: []any{int64(9)}}}
	e.mathNodes = []nodeKey{{int64(9), int64(9), int64(1)}}
	observeAll(t, e)
	if len(e.blocks) != 1 || len(e.blocks[0].Content) != 3 ||
		e.blocks[0].Content[0].Text != "by increasingly " || e.blocks[0].Content[1].Type != "math" || e.blocks[0].Content[2].Text != " wide." {
		t.Fatalf("blocks = %+v", e.blocks)
	}
	slots := e.SlotBlocks()
	if slots[SlotKey{1, 1, 1}] != e.blocks[0].ID || slots[SlotKey{2, 1, 1}] != e.blocks[0].ID {
		t.Fatalf("slotBlocks = %v", slots)
	}
}
