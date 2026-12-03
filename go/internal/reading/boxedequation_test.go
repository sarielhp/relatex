package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// An equation label outside an equation context (an eqnarray row) names the row it is typeset in: the
// last formula that began before the label (a display begins before its \label), never one that begins
// after it (the next row).
func TestPrecedingFormulaLabelNamesTheRowBeforeIt(t *testing.T) {
	formulas := omap.New[any, *FormulaCandidate]()
	formulas.Set(int64(3), &FormulaCandidate{Formula: int64(3), Seq: int64(100)})
	formulas.Set(int64(4), &FormulaCandidate{Formula: int64(4), Seq: int64(200)})
	formulas.Set(int64(5), &FormulaCandidate{Formula: int64(5), Seq: int64(300)})
	display := func(id string, formula int64) *Block {
		return &Block{ID: id, Type: "display_math", Content: []*Span{{Type: "math", Formula: formula}}}
	}
	e := &Evidence{blocks: []*Block{display("first", 3), display("own", 4), display("next", 5)}, formulas: formulas}
	label := &LabelRecord{Counter: "equation", Number: "7", Seq: int64(250)}
	if got := blockIDs(e.precedingFormulaBlocks(label)); len(got) != 1 || got[0] != "own" {
		t.Fatalf("label targets %v, want own", got)
	}
	early := &LabelRecord{Counter: "equation", Number: "7", Seq: int64(50)}
	if got := blockIDs(e.precedingFormulaBlocks(early)); len(got) != 0 {
		t.Fatalf("a label before every formula targets %v, want nothing", got)
	}
}

// An equation set inside a box (tcolorbox, arXiv hunt 2411.10972; minipage, 2312.08696) records its
// context in the box's entity, which holds no block. A formula is recorded when it ends, so the label
// inside the equation names the display formula that closes right after it: never one that closes
// after the next equation's context opens, and never when two contexts of the entity precede it.
func TestBoxedEquationLabelNamesItsFormulaBlock(t *testing.T) {
	formulas := omap.New[any, *FormulaCandidate]()
	formulas.Set(int64(3), &FormulaCandidate{Formula: int64(3), Seq: int64(3281)})
	formulas.Set(int64(4), &FormulaCandidate{Formula: int64(4), Seq: int64(3333)})
	formulas.Set(int64(5), &FormulaCandidate{Formula: int64(5), Seq: int64(3500)})
	display := func(id string, formula int64) *Block {
		return &Block{ID: id, Type: "display_math", Entity: int64(20), Content: []*Span{{Type: "math", Formula: formula}}}
	}
	context := func(entity, seq int64) map[string]any {
		return map[string]any{"kind": "equation", "type": "context", "source": "latex-equation-hooks", "entity": entity, "seq": seq}
	}
	e := testEvidence([]map[string]any{context(25, 3294)}, []*Block{display("earlier", 3), display("own", 4), display("later", 5)})
	e.formulas = formulas
	label := &LabelRecord{Name: "eq:box", Counter: "equation", Number: "7", Anchor: "equation.7",
		Entity: int64(25), TargetEntity: int64(25), Seq: int64(3331)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "own" {
		t.Fatalf("boxed equation label targets %v, want own", got)
	}
	// The next equation's context opens before the nearest formula closes: that formula is not this one's.
	e.input = testInput([]map[string]any{context(25, 3294), context(26, 3332)})
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 0 {
		t.Fatalf("a formula after the next context targets %v, want nothing", got)
	}
	// Two contexts of the entity before the label leave it ambiguous.
	e.input = testInput([]map[string]any{context(25, 3200), context(25, 3294)})
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 0 {
		t.Fatalf("two contexts target %v, want nothing", got)
	}
}
