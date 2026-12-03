package reading

import (
	"testing"
)

// An eqnarray set as several displays: a label names the display printing its number, not the first.
func TestEquationLabelNamesTheDisplayPrintingItsNumber(t *testing.T) {
	first := textBlock("d1", "display_math", int64(9))
	second := textBlock("d2", "display_math", int64(9), "(1)")
	third := textBlock("d3", "display_math", int64(9))
	fourth := textBlock("d4", "display_math", int64(9), "(2)")
	blocks := []*Block{first, second, third, fourth}
	e := testEvidence([]map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"entity": int64(9), "seq": int64(1)}}, nil)

	label := func(number string) *LabelRecord {
		return &LabelRecord{Name: "eq", Counter: "equation", Number: number, TargetEntity: int64(9), Seq: int64(5)}
	}
	if got := blockIDs(e.equationBlocks(label("2"), blocks)); len(got) != 1 || got[0] != "d4" {
		t.Fatalf("label 2 targets %v, want d4", got)
	}
	if got := blockIDs(e.equationBlocks(label("1"), blocks)); len(got) != 1 || got[0] != "d2" {
		t.Fatalf("label 1 targets %v, want d2", got)
	}
	if got := blockIDs(e.equationBlocks(label("7"), blocks)); len(got) != 1 || got[0] != "d1" {
		t.Fatalf("label 7 (no display prints it) targets %v, want the first display d1", got)
	}
}

// An eqnarray whose rows are displays printing their numbers in their formulas' row label cells:
// a \label at a row's end names the display whose formula prints its number (fourth cohort 1038).
func TestEquationLabelNamesTheDisplayWhoseFormulaPrintsItsNumber(t *testing.T) {
	display := func(id string, formula int64) *Block {
		return &Block{ID: id, Type: "display_math", Entity: int64(9),
			Content: []*Span{{Type: "math", Formula: formula}}}
	}
	row := func(formula int64, tag string) map[string]any {
		return map[string]any{"kind": "math", "formula": formula,
			"mathml": `<math><mtable><mlabeledtr><mtd intent=":equation-label"><mtext>` + tag + `</mtext></mtd></mlabeledtr></mtable></math>`}
	}
	e := testEvidence([]map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"entity": int64(9), "seq": int64(1)}, row(1, "(2.5)"), row(2, "(2.6)")}, nil)
	label := &LabelRecord{Name: "v_dot", Counter: "equation", Number: "2.6", TargetEntity: int64(9), Seq: int64(5)}
	if got := blockIDs(e.equationBlocks(label, []*Block{display("d1", 1), display("d2", 2)})); len(got) != 1 || got[0] != "d2" {
		t.Fatalf("label 2.6 targets %v, want d2", got)
	}
}

// iopart sets \equation as text-mode math in a line-wide box (third cohort 629): one paragraph
// holds the formula and its printed tag, and the label names it.
func TestEquationLabelNamesAParagraphOfFormulaAndTag(t *testing.T) {
	paragraph := &Block{ID: "p", Type: "paragraph", Entity: int64(9), Content: []*Span{
		{Type: "text", Text: " ", HasText: true}, {Type: "math", Formula: int64(3)}, {Type: "text", Text: "(6)", HasText: true}}}
	e := testEvidence([]map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"entity": int64(9), "seq": int64(1)}}, nil)
	label := &LabelRecord{Name: "eq", Counter: "equation", Number: "6", TargetEntity: int64(9), Seq: int64(5)}
	if got := blockIDs(e.equationBlocks(label, []*Block{paragraph})); len(got) != 1 || got[0] != "p" {
		t.Fatalf("label targets %v, want the paragraph p", got)
	}
	// A paragraph printing the tag without a formula is not the equation.
	plain := textBlock("q", "paragraph", int64(9), "Text", "(6)")
	if got := e.equationBlocks(label, []*Block{plain}); len(got) != 0 {
		t.Fatalf("label targets %v, want none", blockIDs(got))
	}
}

// An eqnarray set as row displays under a coloured \theequation (papers3/0552): the label of
// the last row, recorded as {\color{blue}8}, names the display printing (8).
func TestColouredEquationLabelNamesTheDisplayPrintingIt(t *testing.T) {
	blocks := []*Block{textBlock("d1", "display_math", int64(8), "(1)"), textBlock("d8", "display_math", int64(8), "(8)")}
	e := testEvidence([]map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"entity": int64(8), "seq": int64(1)}}, nil)
	label := &LabelRecord{Name: "e8", Counter: "equation", Number: `{\color  {blue}8}`, TargetEntity: int64(8), Seq: int64(5)}
	if got := blockIDs(e.equationBlocks(label, blocks)); len(got) != 1 || got[0] != "d8" {
		t.Fatalf("coloured label targets %v, want d8", got)
	}
}
