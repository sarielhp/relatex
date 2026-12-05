package reading

import (
	"slices"
	"testing"
)

// A theorem whose head a class sets in a child context (amsthm's exercise head before the body's
// paragraph, books/0005 "Exercise 1.2.15:"): the label's direct block is the body, which prints no
// number, so the descendant block opening with the label's number names the theorem.
func TestTheoremLabelNamesTheChildBlockPrintingItsNumber(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "theorem", "type": "context", "entity": int64(7), "source": "amsthm-arguments", "seq": int64(20)},
	}, []*Block{
		textBlock("body", "paragraph", int64(7), "Note: Dedekind used sets as in part b)."),
		textBlock("head", "paragraph", int64(8), "Exercise 1.2.15: a) Prove that given y"),
	})
	e.parents[int64(8)] = int64(7)
	label := &LabelRecord{Name: "exercise:Dedekind", Number: "1.2.15", Counter: "exercise",
		Entity: int64(7), TargetEntity: int64(7), Seq: int64(30)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"head"}) {
		t.Errorf("blocks %v, want the head printing 1.2.15", got)
	}
}

// Two descendants opening with the number do not name the theorem: the fallback takes exactly
// one, and the direct blocks stay the target.
func TestTheoremLabelWithTwoDescendantHeadsKeepsTheDirectBlocks(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "theorem", "type": "context", "entity": int64(7), "source": "amsthm-arguments", "seq": int64(20)},
	}, []*Block{
		textBlock("body", "paragraph", int64(7), "Note: the body prints no number."),
		textBlock("head1", "paragraph", int64(8), "Exercise 1.2.15: first head"),
		textBlock("head2", "paragraph", int64(9), "Exercise 1.2.15: second head"),
	})
	e.parents[int64(8)] = int64(7)
	e.parents[int64(9)] = int64(7)
	label := &LabelRecord{Name: "exercise:two", Number: "1.2.15", Counter: "exercise",
		Entity: int64(7), TargetEntity: int64(7), Seq: int64(30)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"body"}) {
		t.Errorf("blocks %v, want the direct block when two descendants print the number", got)
	}
}

// A descendant opening with another number is not this theorem's head: the direct blocks stay.
func TestTheoremLabelWithADescendantPrintingAnotherNumberKeepsTheDirectBlocks(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "theorem", "type": "context", "entity": int64(7), "source": "amsthm-arguments", "seq": int64(20)},
	}, []*Block{
		textBlock("body", "paragraph", int64(7), "Note: the body prints no number."),
		textBlock("other", "paragraph", int64(8), "Exercise 1.2.16: another exercise"),
	})
	e.parents[int64(8)] = int64(7)
	label := &LabelRecord{Name: "exercise:other", Number: "1.2.15", Counter: "exercise",
		Entity: int64(7), TargetEntity: int64(7), Seq: int64(30)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"body"}) {
		t.Errorf("blocks %v, want the direct block when no descendant prints 1.2.15", got)
	}
}

// A theorem whose direct block already prints the number keeps it: the printed head search is
// only a fallback, not a second guess.
func TestTheoremLabelKeepsADirectBlockPrintingItsNumber(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "theorem", "type": "context", "entity": int64(7), "source": "amsthm-arguments", "seq": int64(20)},
	}, []*Block{
		textBlock("body", "paragraph", int64(7), "Theorem 2.1: every set has a subset."),
		textBlock("other", "paragraph", int64(8), "Exercise 2.1: a different use."),
	})
	e.parents[int64(8)] = int64(7)
	label := &LabelRecord{Name: "thm:subset", Number: "2.1", Counter: "theorem",
		Entity: int64(7), TargetEntity: int64(7), Seq: int64(30)}
	if got := blockIDs(testTargetBlocks(t, e, label)); !slices.Equal(got, []string{"body"}) {
		t.Errorf("blocks %v, want the direct block printing 2.1", got)
	}
}
