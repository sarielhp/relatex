package notes

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// An acl2023 author table: the cell's "3" (owner 18, seq 28) opens the block, \thanks records its
// mark (seq 30), and its «*» is printed by the next owner (19, seq 34) into the same block
// (papers6/0793). The call is checked against the owner that printed it, not the block's first one;
// a call its own owner printed before the mark is still premature.
func callBlock(t *testing.T, printer int64) (*Notes, *Block) {
	t.Helper()
	n := &Notes{
		marks: omap.New[int64, MarkRec](),
		views: omap.New[int64, *view](),
		owners: map[int64]OwnerRec{
			18: {Owner: 18, Seq: 28},
			19: {Owner: 19, Seq: 34},
			17: {Owner: 17, Seq: 25},
		},
	}
	n.marks.Set(1, MarkRec{Seq: 30, Mark: 1})
	span := &Span{Type: "note_reference", Mark: 1, HasMark: true, Text: "*"}
	n.CallOwnerTyped(span, printer)
	return n, &Block{ID: "b11", Owner: 18, HasOwner: true, Content: []*Span{{Type: "text", Text: "3"}, span}}
}

func TestCallSiteCheckedAgainstTheOwnerThatPrintedIt(t *testing.T) {
	n, block := callBlock(t, 19)
	if err := n.resolveCallsites(block, n.callOwners); err != nil && err.Error() == "Dangling or premature footnote call site" {
		t.Error("the call refused against the block's first owner")
	}
	if n.callCount != 1 {
		t.Errorf("call sites %d", n.callCount)
	}
}

func TestCallSitePrintedBeforeItsMarkIsPremature(t *testing.T) {
	n, block := callBlock(t, 17)
	if err := n.resolveCallsites(block, n.callOwners); err == nil {
		t.Error("a call printed before its mark passed")
	}
}
