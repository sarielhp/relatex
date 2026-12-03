package reading

import (
	"testing"
)

func mathBlock(id, kind string, entity any, formula int64, occurrence string) *Block {
	return &Block{
		ID: id, Type: kind, Entity: entity, Pages: []any{int64(1)},
		Content: []*Span{
			{Type: "text", Text: " ", HasText: true},
			{Type: "math", Formula: formula, Occurrence: occurrence},
		},
	}
}

// equationThree: entity 3 is a display the source sets.
var equationThree = equationContext("align")

func tagRecords(formula int64, mathml string) []map[string]any { //nolint:unparam // the tagged formula is the case under test; tagstyle_test.go also passes 2
	return []map[string]any{{"kind": "math", "formula": formula, "mathml": mathml}, equationThree}
}

// A number too wide to sit beside its flush-left formula is a text row of the equation's alignment,
// below the formula (or above, tags left): the formula becomes the display block, the number its span.
func TestFlushLeftNumberOnItsOwnRow(t *testing.T) {
	cases := map[string]struct {
		blocks []*Block
		want   []string
		first  bool
	}{
		"number below": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(3), "(18)")},
			[]string{"f"}, false},
		"number above": {[]*Block{textBlock("n", "paragraph", int64(3), "(18)"), mathBlock("f", "paragraph", int64(3), 1, "o1")},
			[]string{"f"}, true},
		"another entity": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(4), "(18)")},
			[]string{"f", "n"}, false},
		"prose, no number": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(3), "as before")},
			[]string{"f", "n"}, false},
	}
	for name, test := range cases {
		e := testEvidence([]map[string]any{equationThree}, test.blocks)
		e.attachFlushLeftNumbers()
		ids := blockIDs(e.blocks)
		if len(ids) != len(test.want) || ids[0] != test.want[0] {
			t.Fatalf("%s: blocks %v, want %v", name, ids, test.want)
		}
		formula := e.blocks[0]
		if len(test.want) > 1 {
			if formula.Type != "paragraph" {
				t.Errorf("%s: formula promoted: %v", name, formula)
			}
			continue
		}
		spans := formula.Content
		number := spans[len(spans)-1]
		if test.first {
			number = spans[0]
		}
		if formula.Type != "display_math" || number.Text != "(18)" {
			t.Errorf("%s: block %v", name, formula)
		}
	}
}

func TestFlushLeftNumberJoinsItsFormula(t *testing.T) {
	const tag = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtext> (4)</mtext></math>`
	cases := map[string]struct {
		blocks  []*Block
		records []map[string]any
		want    []string
	}{
		"flush-left equation": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, tag), []string{"f"}},
		"another entity": {[]*Block{mathBlock("f", "paragraph", int64(4), 1, "o1"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, tag), []string{"f", "n"}},
		"a display that is not a tag": {[]*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, `<math><mtext>prose (4)</mtext></math>`), []string{"f", "n"}},
		"a formula with text beside it": {[]*Block{textBlock("f", "paragraph", int64(3), "where x"), mathBlock("n", "display_math", int64(3), 2, "o2")},
			tagRecords(2, tag), []string{"f", "n"}},
	}
	for name, test := range cases {
		e := testEvidence(test.records, test.blocks)
		e.attachFlushLeftNumbers()
		if ids := blockIDs(e.blocks); len(ids) != len(test.want) || ids[0] != test.want[0] {
			t.Errorf("%s: blocks %v, want %v", name, ids, test.want)
		}
		if len(test.want) == 1 {
			formula := e.blocks[0]
			if formula.Type != "display_math" || len(formula.Content) != 2 || formula.Content[1].Text != " (4)" {
				t.Errorf("%s: block %v", name, formula)
			}
			if len(e.nestedMath) != 1 || e.nestedMath[0] != "o2" {
				t.Errorf("%s: the number's formula was not consumed: %v", name, e.nestedMath)
			}
		}
	}
}

func equationContext(environment string) map[string]any {
	return map[string]any{"kind": "equation", "type": "context", "source": "latex-equation-hooks", "entity": int64(3), "environment": environment}
}

// A flush-left equation* too wide for its line, given ntheorem's empty end-mark tag, is a row of
// a display alignment with no number row: its lone formula in the equation's entity is the display.
func TestUnnumberedFlushLeftDisplayIsADisplay(t *testing.T) {
	cases := map[string]struct {
		block   *Block
		records []map[string]any
		display bool
	}{
		"equation*":      {mathBlock("f", "paragraph", int64(3), 1, "o1"), []map[string]any{equationContext("equation*")}, true},
		"another entity": {mathBlock("f", "paragraph", int64(4), 1, "o1"), []map[string]any{equationContext("equation*")}, false},
		"an alignment":   {mathBlock("f", "paragraph", int64(3), 1, "o1"), []map[string]any{equationContext("align*")}, false},
		"no equation":    {mathBlock("f", "paragraph", int64(3), 1, "o1"), nil, false},
		"text beside it": {textBlock("f", "paragraph", int64(3), "where x"), []map[string]any{equationContext("equation*")}, false},
	}
	for name, test := range cases {
		e := testEvidence(test.records, []*Block{test.block})
		e.attachFlushLeftNumbers()
		if got := e.blocks[0].Type == "display_math"; got != test.display {
			t.Errorf("%s: display %v, want %v", name, got, test.display)
		}
	}
}

// A lone formula in a table cell next to a cell that prints "(11,55)" is no flush-left equation:
// the two are different cells (papers2/1182). In one cell they still join.
func TestFlushLeftNumberStaysInItsCell(t *testing.T) {
	for name, cells := range map[string][2]int64{"neighbouring cells": {1, 2}, "one cell": {3, 3}} {
		number := textBlock("n", "paragraph", int64(3), "(11,55)")
		formula := mathBlock("f", "paragraph", int64(3), 1, "o1")
		e := testEvidence([]map[string]any{equationThree}, []*Block{number, formula})
		for index, block := range []*Block{number, formula} {
			for _, span := range block.Content {
				e.origins[span] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: cells[index], HasCell: true}
			}
		}
		e.attachFlushLeftNumbers()
		joined := len(e.blocks) == 1
		if joined != (cells[0] == cells[1]) {
			t.Errorf("%s: blocks %v", name, blockIDs(e.blocks))
		}
	}
}

// A formula outside any display the source sets (a table head: $T_{\rm rot}$(X) over (K), papers5/1210)
// takes no neighbouring parenthesized text as its number.
func TestFlushLeftNumberNeedsAnEquation(t *testing.T) {
	e := testEvidence(nil, []*Block{mathBlock("f", "paragraph", int64(3), 1, "o1"), textBlock("n", "paragraph", int64(3), "(K)")})
	e.attachFlushLeftNumbers()
	if ids := blockIDs(e.blocks); len(ids) != 2 || e.blocks[0].Type != "paragraph" {
		t.Errorf("blocks %v", e.blocks)
	}
}
