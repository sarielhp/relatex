package reading

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

// lineEvidence: formulas 1 and 2 set as lines of one display of the environment (context 29), each
// recorded as its own one-row table (papers6/1110: the multline's first line ended a column); the print tree
// sets each formula under the display with the line it prints (rows 1 and 2).
func lineEvidence(t *testing.T, environment string) *Evidence {
	t.Helper()
	class := environment
	if environment == "multline*" {
		class = "multline"
	}
	records := []map[string]any{}
	tree := []printtree.Entity{{ID: 100, Type: "display", Class: printtree.ClassBox,
		Info: map[string]any{"context": float64(29), "environment": environment}}}
	for _, formula := range []int64{1, 2} {
		tag := map[int64]string{1: "", 2: "(20)"}[formula]
		records = append(records,
			map[string]any{"kind": "math_candidate", "formula": formula},
			map[string]any{"kind": "math", "formula": formula, "mathml": `<math display="block"><mtable class="` + class +
				`"><mtr><mtd intent=":equation-label"><mtext>` + tag + `</mtext></mtd><mtd columnalign="left"><mi>x</mi></mtd></mtr></mtable></math>`})
		tree = append(tree,
			printtree.Entity{ID: 100 + 2*formula, Type: "formula", Class: printtree.ClassBox, Parent: 100,
				Info: map[string]any{"formula": float64(formula), "native_row": true}},
			printtree.Entity{ID: 101 + 2*formula, Type: "line", Class: printtree.ClassBox, Parent: 100 + 2*formula,
				Info: map[string]any{"formula": float64(formula), "line": float64(1), "row": float64(formula), "tag": tag}})
	}
	return newTestEvidence(t, records, tree, nil)
}

// openDisplay opens the display block of formula 1 (occurrence m1) on page 4.
func openDisplay(e *Evidence, owner *FlowCandidate) *Block {
	block := e.newBlock("display_math", owner, int64(4))
	push(block, &Span{Type: "math", Occurrence: "m1", Formula: int64(1)})
	return block
}

// A multline is one display TeX set: the formula holding its second line continues the open
// display of its first, one math span per formula, and the reading reports the continuation.
func TestMultlineLinesAreOneDisplay(t *testing.T) {
	for _, environment := range []string{"multline", "multline*"} {
		e := lineEvidence(t, environment)
		owner := &FlowCandidate{Owner: int64(7), Entity: int64(29)}
		block := openDisplay(e, owner)
		got, err := e.multlineContinuation(&FlowItem{Formula: int64(2)}, &FlowCandidate{Owner: int64(8), Entity: int64(29)}, int64(5), "m2")
		if err != nil {
			t.Fatal(err)
		}
		if got != block || !canonjson.Equal(block.Pages, []any{int64(4), int64(5)}) {
			t.Fatalf("%s: second line opened %v, pages %v", environment, got, block.Pages)
		}
		want := []MathContinuation{{Occurrence: "m1", Rows: []any{"m2"}}}
		if report := e.multline.report(); !reflect.DeepEqual(report, want) {
			t.Fatalf("%s: continuations %v", environment, report)
		}
		// The continuing formula keeps its block number unused: the next block is b3, as with one block per formula.
		if next := e.newBlock("paragraph", owner, int64(5)); next.ID != "b3" {
			t.Fatalf("%s: the block after the multline is %v", environment, next.ID)
		}
	}
}

// An align keeps one display per row; another entity's multline, or a line the open display
// already holds, opens a display of its own.
func TestOtherDisplaysAreNotContinued(t *testing.T) {
	align := lineEvidence(t, "align")
	openDisplay(align, &FlowCandidate{Owner: int64(7), Entity: int64(29)})
	if got, err := align.multlineContinuation(&FlowItem{Formula: int64(2)}, &FlowCandidate{Owner: int64(8), Entity: int64(29)}, int64(4), "m2"); got != nil || err != nil {
		t.Fatal("an align row continued the display of the row before it")
	}
	other := lineEvidence(t, "multline")
	openDisplay(other, &FlowCandidate{Owner: int64(7), Entity: int64(29)})
	if got, err := other.multlineContinuation(&FlowItem{Formula: int64(2)}, &FlowCandidate{Owner: int64(8), Entity: int64(30)}, int64(4), "m2"); got != nil || err != nil {
		t.Fatal("a display of another entity continued the multline")
	}
	again := lineEvidence(t, "multline")
	again.newBlock("display_math", &FlowCandidate{Owner: int64(7), Entity: int64(29)}, int64(4))
	push(again.blocks[0], &Span{Type: "math", Occurrence: "m2", Formula: int64(2)})
	if got, err := again.multlineContinuation(&FlowItem{Formula: int64(1)}, &FlowCandidate{Owner: int64(8), Entity: int64(29)}, int64(4), "m1"); got != nil || err != nil {
		t.Fatal("an earlier line continued a later one")
	}
	if len(align.multline.report())+len(other.multline.report())+len(again.multline.report()) != 0 {
		t.Fatal("a refused line was reported as a continuation")
	}
}
