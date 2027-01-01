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

// A tabbing line that starts with a formula, each line a paragraph of its own: the formula read into the line before
// moves to the line's own paragraph with its indent, and the break that set it apart goes.
func TestJoinLineHeadMovesTheFormulasOfALine(t *testing.T) {
	line := &FlowCandidate{Owner: int64(9), Entity: int64(0), Group: "hbox", Role: "paragraph"}
	e := testEvidence(nil, nil)
	e.input.LineOwners = map[int64]bool{9: true}
	e.owners.Set(int64(7), &FlowCandidate{Owner: int64(7), Group: "math", Items: []*FlowItem{{Type: "math", Formula: int64(3)}}})
	text := func(value string) *Span { return &Span{Type: "text", Text: value, HasText: true} }
	broken, math := lineBreak(), &Span{Type: "math", Formula: int64(3)}
	e.origins[broken] = &SpanOrigin{LineIndentSP: HeadRow, HasLineIndent: true}
	above := &Block{Type: "paragraph", Content: []*Span{text("above"), broken, text(indentStep), math}, Pages: []any{int64(2)}}
	e.slotBlocks = map[SlotKey]*Block{{7, 1, 2}: above}
	below := &Block{Type: "paragraph", Content: []*Span{text("is it")}}
	e.lastBlocks[e.readingPartition(line)] = below
	e.joinLineHead(line, lineMark{block: above, spans: 4})
	if len(above.Content) != 1 || len(below.Content) != 3 || below.Content[0].Text != indentStep || below.Content[1] != math {
		t.Fatalf("above = %v, below = %v", above.Content, below.Content)
	}
	if e.slotBlocks[SlotKey{7, 1, 2}] != below {
		t.Fatal("the formula's flow item stays with the line before")
	}
	other := &FlowCandidate{Owner: int64(10), Entity: int64(0), Group: "hbox", Role: "paragraph"}
	above.Content = []*Span{text("above"), lineBreak(), math}
	e.joinLineHead(other, lineMark{block: above, spans: 3})
	if len(above.Content) != 3 {
		t.Fatal("a box that is no tabbing line took the formulas")
	}
}

// Multi-part tabbing rows join their hbox fields into one block with a tab-gap span between parts (never merging
// same-style text across a tab stop, and trimming any space the collector attached before the further part).
func TestTabbingRowJoinsIntoOneBlockWithTabGap(t *testing.T) {
	e := testEvidence(nil, nil)
	e.input.LineJoins = map[int64]int{1: 1, 2: 1, 3: 2, 4: 2}
	e.input.LineTabs = map[SlotKey]int{{Owner: 2, Slot: 1}: 2, {Owner: 4, Slot: 1}: 1}
	owner1 := &FlowCandidate{Owner: int64(1), Entity: int64(0), Group: "hbox", Role: "paragraph", Items: []*FlowItem{{Type: "text", Text: "3a."}}}
	owner2 := &FlowCandidate{Owner: int64(2), Entity: int64(0), Group: "hbox", Role: "paragraph", Items: []*FlowItem{{Type: "text", Space: " ", Text: "If"}}}
	owner3 := &FlowCandidate{Owner: int64(3), Entity: int64(0), Group: "hbox", Role: "paragraph", Items: []*FlowItem{{Type: "text", Text: "next"}}}
	for _, o := range []*FlowCandidate{owner1, owner2, owner3} {
		e.owners.Set(o.Owner, o)
	}
	if err := e.observeItems(owner1, 1, 1, FlowOccurrence{Owner: int64(1), First: 1, Last: 1, Page: int64(1)}); err != nil {
		t.Fatalf("observe owner1: %v", err)
	}
	if err := e.observeItems(owner2, 1, 1, FlowOccurrence{Owner: int64(2), First: 1, Last: 1, Page: int64(1)}); err != nil {
		t.Fatalf("observe owner2: %v", err)
	}
	if err := e.observeItems(owner3, 1, 1, FlowOccurrence{Owner: int64(3), First: 1, Last: 1, Page: int64(1)}); err != nil {
		t.Fatalf("observe owner3: %v", err)
	}
	if len(e.blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(e.blocks))
	}
	row := e.blocks[0].Content
	if len(row) != 3 || row[0].Text != "3a." || row[1].Text != "\t\t" || row[2].Text != "If" {
		t.Fatalf("row 1 content = %+v, want [3a. \\t\\t If]", row)
	}
	if len(e.blocks[1].Content) != 1 || e.blocks[1].Content[0].Text != "next" {
		t.Fatalf("row 2 content = %+v, want [next]", e.blocks[1].Content)
	}
}
