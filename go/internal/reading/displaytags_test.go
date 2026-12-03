package reading

import (
	"testing"
)

func formulaDisplay(id string, entity, formula any) *Block {
	block := textBlock(id, "display_math", entity)
	block.Content = append([]*Span{{Type: "math", Formula: formula}}, block.Content...)
	return block
}

// A multline set as two formulas (fourth cohort 961): the label recorded on the first formula
// names the part whose row label cell prints its number.
func TestFormulaLabelNamesTheContinuedDisplayPrintingItsNumber(t *testing.T) {
	first := formulaDisplay("d1", int64(48), int64(249))
	second := formulaDisplay("d2", int64(48), int64(250))
	e := testEvidence([]map[string]any{
		{"kind": "math", "formula": int64(249), "mathml": `<math display="block"><mtable><mtr><mtd intent=":equation-label"><mtext></mtext></mtd></mtr></mtable></math>`},
		{"kind": "math", "formula": int64(250), "mathml": `<math display="block"><mtable><mtr><mtd intent=":equation-label"><mtext>(3.3)</mtext></mtd></mtr></mtable></math>`},
	}, []*Block{first, second})
	label := &LabelRecord{Name: "eq", Counter: "equation", Number: "3.3", Formula: int64(249), TargetEntity: int64(48),
		MathEnvironment: "equation", Seq: int64(5)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "d2" {
		t.Fatalf("label targets %v, want d2", got)
	}
	// A number no part prints keeps the formula's own display.
	label.Number = "3.4"
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "d1" {
		t.Fatalf("label 3.4 targets %v, want d1", got)
	}
}

// A stray \\ ends an equation with an empty row that prints the label's number (fourth cohort
// 1065: the formula prints (3), the empty line (4)): the label names that line.
func TestEquationLabelNamesTheLineOfItsUnprintedNumber(t *testing.T) {
	display := textBlock("d", "display_math", int64(23), "x", "(3)")
	tag := textBlock("n", "paragraph", int64(23), "(4)")
	e := testEvidence([]map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"entity": int64(23), "seq": int64(1)}}, nil)
	label := func(number string) *LabelRecord {
		return &LabelRecord{Name: "eq", Counter: "equation", Number: number, TargetEntity: int64(23), Seq: int64(5)}
	}
	if got := blockIDs(e.equationBlocks(label("4"), []*Block{display, tag})); len(got) != 1 || got[0] != "n" {
		t.Fatalf("label 4 targets %v, want n", got)
	}
	if got := blockIDs(e.equationBlocks(label("3"), []*Block{display, tag})); len(got) != 1 || got[0] != "d" {
		t.Fatalf("label 3 targets %v, want d", got)
	}
}

// An align row label names a row of its own formula (second cohort 268): even when that row
// prints no number and another display of the equation prints the label's, the label keeps
// its formula's display, whose row the row matching then accepts or reports unresolved.
func TestRowLabelKeepsItsFormulaDisplay(t *testing.T) {
	printing := formulaDisplay("d1", int64(6), int64(82))
	own := formulaDisplay("d2", int64(6), int64(83))
	e := testEvidence([]map[string]any{
		{"kind": "math", "formula": int64(82), "mathml": `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(1b)</mtext></mtd></mtr></mtable></math>`},
		{"kind": "math", "formula": int64(83), "mathml": `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext></mtext></mtd></mtr></mtable></math>`},
	}, []*Block{printing, own})
	label := &LabelRecord{Name: "evLambda2", Counter: "equation", Number: "1b", Formula: int64(83), TargetEntity: int64(6),
		MathEnvironment: "align", MathRow: int64(1), Seq: int64(5)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "d2" {
		t.Fatalf("row label targets %v, want d2", got)
	}
}
