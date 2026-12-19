package core

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The display's own formula is its block formula, else its first; a QED mark waits until cleared; no theorems
// construct skips nothing.
func TestDisplayFormulaQedAndDefaultTheorems(t *testing.T) {
	text := func(s string) *string { return &s }
	ctx := New(DocFacts{Nodes: map[string]*paperdoc.Node{
		"in": {ID: "in", MathML: text(`<math><mi>A</mi></math>`)},
		"bl": {ID: "bl", MathML: text(`<math display="block"><mi>x</mi></math>`)},
	}}, nil)
	spans := []*paperdoc.Span{{Type: "text"}, {Type: "math", Node: text("in")}, {Type: "math", Node: text("bl")}}
	if got := ctx.DisplayFormula(spans); got != 2 {
		t.Fatalf("DisplayFormula = %d, want the block formula 2", got)
	}
	if got := ctx.DisplayFormula(spans[:2]); got != 1 {
		t.Fatalf("DisplayFormula = %d, want the first formula 1", got)
	}
	if got := ctx.DisplayFormula(spans[:1]); got != -1 {
		t.Fatalf("DisplayFormula = %d, want -1", got)
	}
	ctx.Qed.Set("∎")
	if ctx.Qed.Pending() != "∎" {
		t.Fatal("the mark did not wait")
	}
	ctx.Qed.Set("")
	if ctx.Qed.Pending() != "" || ctx.Theorems.HeadSkip("p") != 0 {
		t.Fatal("cleared mark or default head skip wrong")
	}
}

// Losses keep their order and the report's counts; Reset clears both.
func TestLossesCountAndReset(t *testing.T) {
	losses := &Losses{}
	losses.Reset()
	losses.Lose("a", "first")
	losses.Lose("b", "second")
	losses.Freeze()
	losses.Unexpress(3)
	losses.Collapse()
	if all := losses.All(); len(all) != 2 || all[1].Reason != "second" {
		t.Fatalf("All = %v", all)
	}
	if losses.Frozen() != 1 || losses.Unexpressed() != 3 || losses.Collapsed() != 1 {
		t.Fatal("counts wrong")
	}
	losses.Reset()
	if len(losses.All()) != 0 || losses.All() == nil || losses.Frozen()+losses.Unexpressed()+losses.Collapsed() != 0 {
		t.Fatal("Reset kept a loss or a count (or left the list nil)")
	}
}
