package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// boxedLine is a reading whose last block holds the first item of owner 6, a box, with the box 5 beside it.
func boxedLine(t *testing.T) (*Evidence, *Block, map[int64]*FlowCandidate) {
	t.Helper()
	last := &Block{Type: "paragraph", Pages: []any{int64(1)}, Content: []*Span{{Type: "text", Text: "A line"}}}
	owners := map[int64]*FlowCandidate{}
	e := &Evidence{slotBlocks: map[SlotKey]*Block{{6, 1, 1}: last}, activeSlot: 1}
	e.owners, e.ownerProgress = omap.New[any, *FlowCandidate](), omap.New[any, int64]()
	for _, id := range []int64{5, 6, 7} {
		owners[id] = &FlowCandidate{Owner: id, Entity: int64(3), Role: "caption", Group: "hbox", Items: []*FlowItem{{Type: "text", Text: "x"}, {Type: "text", Text: "y"}}}
		e.owners.Set(any(id), owners[id])
	}
	e.ownerProgress.Set(any(int64(6)), 1)
	return e, last, owners
}

func TestABoxInsideABoxedLineGoesOnWithIt(t *testing.T) {
	e, last, owners := boxedLine(t)
	if !e.continuesBoxedLine(last, int64(6), owners[5]) {
		t.Error("the inner box, packed before the line, is printed inside it")
	}
	if e.continuesBoxedLine(last, int64(6), owners[7]) {
		t.Error("a box packed after the line is a line of its own")
	}
	e.slotBlocks[SlotKey{5, 1, 1}] = last
	e.activeSlot = 2
	if !e.continuesBoxedLine(last, int64(5), owners[6]) {
		t.Error("the line goes on behind the inner box")
	}
}

func TestOnlyBoxesOfOneTextAreOneLine(t *testing.T) {
	for name, change := range map[string]func(*Evidence, *FlowCandidate){
		"a paragraph":       func(_ *Evidence, box *FlowCandidate) { box.Group = "paragraph" },
		"another entity":    func(_ *Evidence, box *FlowCandidate) { box.Entity = int64(4) },
		"another role":      func(_ *Evidence, box *FlowCandidate) { box.Role = "paragraph" },
		"the label of item": func(_ *Evidence, box *FlowCandidate) { box.ItemLabel = true },
		"a cell":            func(e *Evidence, _ *FlowCandidate) { e.activeTable = int64(1) },
		"a new paragraph":   func(e *Evidence, _ *FlowCandidate) { e.paragraphStart = true },
	} {
		e, last, owners := boxedLine(t)
		change(e, owners[5])
		if e.continuesBoxedLine(last, int64(6), owners[5]) {
			t.Errorf("%s is no part of the line", name)
		}
	}
}
