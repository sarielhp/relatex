package blocks

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// Footnote writes a note as its number.
func (*blockTestHost) Footnote(_ *core.Ctx, note *paperdoc.Node, _ core.Env) string {
	return "#footnote[" + *note.Number + "]"
}

// rowsDisplay is a display of two numbered rows of two columns with what stands in a tag of its first row.
func rowsDisplay(tag string, spans ...*paperdoc.Span) map[string]*paperdoc.Node {
	row := func(tag, left, right string) string {
		return `<mtr><mtd intent=":equation-label">` + tag + `</mtd><mtd>` + left + `</mtd><mtd>` + right + `</mtd></mtr>`
	}
	mathml := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align">` +
		row(tag, "<mi>x</mi>", "<mrow><mi>y</mi><mtext>1</mtext></mrow>") + row("<mtext>(2)</mtext>", "<mi>a</mi>", "<mi>b</mi>") + `</mtable></math>`
	return map[string]*paperdoc.Node{
		"m1": {ID: "m1", Type: "math", MathML: &mathml, Children: []string{"r1", "r2"}},
		"r1": {ID: "r1", Type: "math_row", Tag: new("(1)"), HasTag: true}, "r2": {ID: "r2", Type: "math_row", Tag: new("(2)"), HasTag: true},
		"d1": {ID: "d1", Type: "display_math", Content: append([]*paperdoc.Span{{Type: "math", Node: new("m1")}}, spans...)},
		"n1": {ID: "n1", Type: "note", Number: new("1")}, "n2": {ID: "n2", Type: "note", Number: new("∗")},
	}
}

func displayed(nodes map[string]*paperdoc.Node) (string, *core.Ctx) {
	ctx := blockTestCtx(core.DocFacts{Nodes: nodes}, &blockTestHost{})
	ctx.Labels = core.NewLabels(core.LabelState{Numbers: map[string]string{}, Placed: map[string]string{}, Names: map[string]string{}, Claimed: map[string]bool{}})
	return Display(ctx, core.Env{}, nodes["d1"]), ctx
}

// The notes called in an alignment stay with it: each at the row that prints its mark, or at the last row.
func TestNotesOfMergedRows(t *testing.T) {
	call := func(note string) *paperdoc.Span { return &paperdoc.Span{Type: "note_reference", Target: &note} }
	got, _ := displayed(rowsDisplay("<mtext>(1)</mtext>", call("n1"), call("n2")))
	for _, want := range []string{`y"1" #h(0pt)#box[#footnote[1]] `, `b #h(0pt)#box[#footnote[∗]]`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
}

// A tag that holds something Typst cannot express is printed as its text, and the loss is told.
func TestATagTypstCannotExpressIsItsText(t *testing.T) {
	got, ctx := displayed(rowsDisplay(`<mtext>(1)</mtext><mrow class="tag-formula"><ms>q</ms></mrow>`))
	if !strings.Contains(got, `& #h(pad) "(1)"`) || len(ctx.Losses.All()) == 0 {
		t.Errorf("written as %s with %d losses", got, len(ctx.Losses.All()))
	}
}
