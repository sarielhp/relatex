package reading

import "testing"

func rowEvidence(indent int64) (*Evidence, *FlowCandidate, *Block, *FlowItem) {
	e := testEvidence(nil, nil)
	e.activeTable, e.activeCell = int64(1), int64(5)
	owner := &FlowCandidate{Owner: int64(7), Entity: int64(0), Role: "paragraph"}
	text := &Span{Type: "text", Text: "violate", HasText: true}
	e.origins[text] = e.tableOrigin()
	block := &Block{ID: "b1", Type: "paragraph", Content: []*Span{text}}
	e.lastBlocks[partition{}] = block
	e.rowIndents[ruleKey{int64(7), int64(3)}] = indent
	return e, owner, block, &FlowItem{Type: "text", Table: int64(1), TableCell: int64(5)}
}

// A row of a box outside every table (an \fbox around a minipage of tabbing, walk Figure 9.1) ends
// the line of its paragraph as well.
func TestRowOfABoxOutsideATableBreaksTheLine(t *testing.T) {
	e, owner, block, _ := rowEvidence(1966080)
	e.activeTable, e.activeCell = nil, nil
	e.origins = map[*Span]*SpanOrigin{}
	e.breakRow(owner, 3)
	if got := len(block.Content); got != 2 {
		t.Errorf("a row outside a table: block has %d spans, want 2", got)
	}
}

// A tabbing row after another in a table cell ends the line before it (yolk: "forI=1 tom doif
// violate" was one overflowing run); the break keeps the row's indent in its table origin.
func TestRowOfABoxInATableCellBreaksTheLine(t *testing.T) {
	e, owner, block, _ := rowEvidence(1966080)
	e.breakRow(owner, 3)
	if len(block.Content) != 2 {
		t.Fatalf("a break joins the block, got %v", block.Content)
	}
	brk := block.Content[1]
	if !brk.LineBreak || brk.Text != " " {
		t.Errorf("the break is one space marked line_break, got %+v", brk)
	}
	origin := e.origins[brk]
	if origin == nil || !origin.HasLineIndent || origin.LineIndentSP != 1966080 {
		t.Errorf("indent = %+v, want 1966080", origin)
	}
	if !origin.HasCell || !equalValues(origin.Cell, int64(5)) {
		t.Errorf("the break belongs to the item's cell, got %+v", origin)
	}
}

// No row opens at the slot, the item sits in no table, a formula is open, the last line is a break
// already or belongs to another cell: no break.
func TestNoRowBreakWithoutARowInTheCell(t *testing.T) {
	cases := map[string]func(*Evidence, *FlowCandidate, *FlowItem) (int64, *FlowItem){
		"slot opens no row": func(*Evidence, *FlowCandidate, *FlowItem) (int64, *FlowItem) { return 4, nil },
		"table line, item outside": func(e *Evidence, _ *FlowCandidate, _ *FlowItem) (int64, *FlowItem) {
			e.activeTable, e.activeCell = nil, nil
			return 3, nil
		},
		"formula open": func(e *Evidence, _ *FlowCandidate, _ *FlowItem) (int64, *FlowItem) {
			e.pending = &pendingMath{}
			return 3, nil
		},
		"another cell": func(e *Evidence, _ *FlowCandidate, _ *FlowItem) (int64, *FlowItem) {
			e.activeCell = int64(6)
			return 3, nil
		},
	}
	for name, setup := range cases {
		e, owner, block, item := rowEvidence(0)
		slot, _ := setup(e, owner, item)
		e.breakRow(owner, slot)
		if got := len(block.Content); got != 1 {
			t.Errorf("%s: block has %d spans, want 1", name, got)
		}
	}
	e, owner, block, _ := rowEvidence(0)
	e.breakRow(owner, 3)
	e.breakRow(owner, 3)
	if got := len(block.Content); got != 2 {
		t.Errorf("a break after a break: block has %d spans, want 2", got)
	}
}

// A row the collector records at a spacing accent after its letter, with a negative leading width,
// is the accent's \accent vlist painting under the letter: it opens no row (papers6/1147).
func TestAAccentOverlayOpensNoRow(t *testing.T) {
	e, owner, block, _ := rowEvidence(-65536000)
	owner.Items = []*FlowItem{
		{Type: "text", Text: "x"},
		{Type: "text", Text: "s"},
		{Type: "text", Text: "¸"},
	}
	e.breakRow(owner, 3)
	if got := len(block.Content); got != 1 {
		t.Errorf("an accent overlay: block has %d spans, want 1", got)
	}
}

// The same accent row with a real leading width, an ordinary item at a negative row, and a spacing
// accent with no letter before it all still open a row.
func TestRowsThatAreNoAccentOverlayStillBreak(t *testing.T) {
	cases := map[string]struct {
		indent int64
		items  []*FlowItem
	}{
		"accent row at a real indent": {0, []*FlowItem{
			{Type: "text", Text: "x"}, {Type: "text", Text: "s"}, {Type: "text", Text: "¸"},
		}},
		"negative row of a letter": {-65536000, []*FlowItem{
			{Type: "text", Text: "x"}, {Type: "text", Text: "s"}, {Type: "text", Text: "c"},
		}},
		"accent after punctuation": {-65536000, []*FlowItem{
			{Type: "text", Text: "x"}, {Type: "text", Text: ","}, {Type: "text", Text: "¸"},
		}},
	}
	for name, row := range cases {
		e, owner, block, _ := rowEvidence(row.indent)
		owner.Items = row.items
		e.breakRow(owner, 3)
		if got := len(block.Content); got != 2 {
			t.Errorf("%s: block has %d spans, want 2", name, got)
		}
	}
}
