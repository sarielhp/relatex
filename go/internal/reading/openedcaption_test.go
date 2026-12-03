package reading

import (
	"testing"
)

// algorithm2e's \label right after \begin{algorithm}[H], before \caption, is read in the entity
// around the float; the caption context opened next names it when it prints the label's number
// (arXiv hunt 1910.00048 alg:CBlob: label seq 6197, caption context of entity 101 at seq 6417).
func TestAnAlgorithmLabelBeforeItsCaptionFindsTheNextCaption(t *testing.T) {
	records := []map[string]any{
		{"kind": "caption", "type": "context", "category": "algocf", "entity": int64(100), "float": int64(99), "seq": int64(6137)},
		{"kind": "caption", "type": "context", "category": "algocf", "entity": int64(101), "float": int64(0), "seq": int64(6417)},
	}
	previous := textBlock("b175", "paragraph", int64(100), "Algorithm 4: Quarnet Refinement.")
	caption := textBlock("b190", "paragraph", int64(101), "Algorithm 5: Cherry-Blob Algorithm")
	e := testEvidence(records, []*Block{previous, caption})

	label := &LabelRecord{Name: "alg:CBlob", Counter: "algocfline", Anchor: "algocfline.5", Number: "5",
		Entity: int64(98), TargetEntity: int64(0), Seq: int64(6197)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "b190" {
		t.Fatalf("label before its caption targets %v, want b190", got)
	}
	// A caption that prints another number is no target.
	label.Number = "6"
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 0 {
		t.Fatalf("an unprinted number targets %v, want nothing", got)
	}
}
