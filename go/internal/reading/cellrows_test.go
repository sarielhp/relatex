package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/area/formulas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// cellDisplayEvidence: one IEEEeqnarray display (entity 10, no environment or context of its
// own) whose math entity holds six cell formulas (1 to 6, two rows of three), payloads of one
// token each. Owners 11 and 14 open rows (a flow_row fact at slot 1); the others do not.
func cellDisplayEvidence(t *testing.T) *Evidence {
	t.Helper()
	tree := []printtree.Entity{
		{ID: 10, Type: "display", Class: printtree.ClassBox, Info: map[string]any{"source": "math_shift"}},
		{ID: 11, Type: "math", Class: printtree.ClassBox, Parent: 10, Info: map[string]any{"display": true, "unread": true}},
	}
	e := testEvidence(nil, nil)
	for formula := int64(1); formula <= 6; formula++ {
		tree = append(tree, printtree.Entity{ID: 20 + formula, Type: "formula", Class: printtree.ClassBox, Parent: 11,
			Info: map[string]any{"formula": float64(formula)}})
		e.input.Maths = append(e.input.Maths, MathRecord{Formula: formula,
			MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>x</mi></mstyle></math>`})
	}
	e.formulaTree, e.tree = formulas.New(tree, nil), tree
	e.rowIndents = map[ruleKey]int64{{int64(11), int64(1)}: 0, {int64(14), int64(1)}: 0}
	return e
}

func cellOwner(owner, formula int64) *FlowCandidate {
	return &FlowCandidate{Owner: owner, Entity: int64(3), Group: "math", Role: "paragraph",
		Items: []*FlowItem{{Type: "math", Formula: formula}}}
}

// An IEEEeqnarray's cells are one display per row, in a float as in the body (papers6/0519):
// the row's first cell opens its block, the rest continue it (one joined formula), and the
// next row opens another.
func TestCellRowsGroupIntoDisplays(t *testing.T) {
	e := cellDisplayEvidence(t)
	owners := []*FlowCandidate{cellOwner(11, 1), cellOwner(12, 2), cellOwner(13, 3), cellOwner(14, 4), cellOwner(15, 5), cellOwner(16, 6)}
	blocks := []*Block{}
	for index, owner := range owners {
		block := e.cellRowBlock(owner.Items[0], owner, int64(1), int64(index+1))
		if block == nil {
			t.Fatalf("cell %d opens no block", index+1)
		}
		blocks = append(blocks, block)
		if index == 2 && blocks[2] != blocks[0] {
			t.Fatal("the row's third cell does not continue its block")
		}
		if index == 3 && blocks[3] == blocks[0] {
			t.Fatal("the next row's first cell continues the row before it")
		}
	}
	if len(e.blocks) != 2 {
		t.Fatalf("cells open %d blocks, want 2 (one per row)", len(e.blocks))
	}
	joined := e.multline.report()
	if len(joined) != 2 || len(joined[0].Rows) != 2 || len(joined[1].Rows) != 2 {
		t.Fatalf("continuations %+v, want row 1 holding cells 2-3 and row 2 holding cells 5-6", joined)
	}
}

// A label in an IEEEeqnarray row inside a table float records the float's table counter and
// caption as its target, with hyperref's equation anchor: it names the row display printing
// its number (papers6/0519 eq0rr1+), not the caption. The row is a cell-row display (its
// formula is a cell, place.Cells) and its tag span is followed by a space span, as in 0519.
func TestFloatCellRowLabelNamesItsRow(t *testing.T) {
	row := &Block{ID: "row", Type: "display_math", Entity: int64(3), Content: []*Span{
		{Type: "math", Formula: int64(1), Occurrence: int64(1)},
		{Type: "text", Text: "(3)", HasText: true},
		{Type: "text", Text: " ", HasText: true},
	}}
	caption := &Block{ID: "caption", Type: "paragraph", Entity: int64(4), Content: []*Span{
		{Type: "text", Text: "TABLE I", HasText: true},
	}}
	e := cellDisplayEvidence(t)
	e.blocks = []*Block{caption, row}
	label := &LabelRecord{Name: "eq:in", Counter: "table", Number: "3", Anchor: "equation.3",
		Entity: int64(3), TargetEntity: int64(4)}
	got := e.displayTagLabel(label)
	if got.Counter != "equation" {
		t.Fatalf("label counter %q, want equation (its row prints (3), its caption does not)", got.Counter)
	}
	if blocks := testTargetBlocks(t, e, got); len(blocks) != 1 || blocks[0] != row {
		t.Fatalf("label targets %v, want its row", blockIDs(blocks))
	}
}

// The cell-row shortcut binds nothing when the number prints in two cell-row displays:
// the label stays unbound instead of naming either row.
func TestCellRowLabelUnboundWhenNumberPrintsInTwoDisplays(t *testing.T) {
	row := func(id string, formula int64) *Block {
		return &Block{ID: id, Type: "display_math", Entity: int64(3), Content: []*Span{
			{Type: "math", Formula: formula, Occurrence: int64(formula)},
			{Type: "text", Text: "(3)", HasText: true},
			{Type: "text", Text: " ", HasText: true},
		}}
	}
	e := cellDisplayEvidence(t)
	blocks := []*Block{row("r1", 1), row("r2", 4)}
	label := &LabelRecord{Name: "eq:in", Counter: "equation", Number: "3", TargetEntity: int64(3)}
	if got := e.equationBlocks(label, blocks); len(got) != 0 {
		t.Fatalf("label targets %v, want unbound (two displays print (3))", blockIDs(got))
	}
}

// An align's several numbered rows are not cell rows: with no equation context of its own
// a label whose number exactly one regular display prints stays unbound in equationBlocks
// (the shortcut is for cell-row displays only, not every display).
func TestAlignRowsLabelNotBoundByCellRowShortcut(t *testing.T) {
	blocks := []*Block{
		textBlock("a1", "display_math", int64(9), "(1)"),
		textBlock("a2", "display_math", int64(9), "(2)"),
		textBlock("a3", "display_math", int64(9), "(3)"),
	}
	e := testEvidence(nil, blocks)
	label := &LabelRecord{Name: "eq:a2", Counter: "equation", Number: "2", TargetEntity: int64(9), Seq: int64(5)}
	if got := e.equationBlocks(label, blocks); len(got) != 0 {
		t.Fatalf("label targets %v, want unbound (align rows are not cell rows)", blockIDs(got))
	}
	// An equation anchor alone likewise converts no label: without a starred context or a
	// cell-row display printing its number, the float/section label keeps its counter.
	plain := &LabelRecord{Name: "eq:plain", Counter: "table", Number: "2", Anchor: "equation.2",
		Entity: int64(9), TargetEntity: int64(4)}
	if got := e.displayTagLabel(plain); got.Counter != "table" {
		t.Fatalf("label counter %q, want table (no cell-row display prints (2))", got.Counter)
	}
}

// A paragraph TeX set directly in the display's math list is an \intertext: its formula is inline, no
// cell. A paragraph elsewhere (a float holding the display) reads its cells as before.
func TestIntertextFormulaIsNoCell(t *testing.T) {
	for _, test := range []struct {
		name string
		box  int64
		cell bool
	}{
		{"set in the display's math list", 11, false},
		{"set in a box around the display", 30, true},
	} {
		e := cellDisplayEvidence(t)
		owner := cellOwner(12, 2)
		owner.Group, owner.BoxEntity, owner.HasBox = "paragraph", test.box, true
		if block := e.cellRowBlock(owner.Items[0], owner, int64(1), int64(1)); (block != nil) != test.cell {
			t.Errorf("%s: block %v, want a cell %t", test.name, block, test.cell)
		}
	}
}
