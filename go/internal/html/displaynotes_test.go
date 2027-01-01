package html

import (
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A row of an equation is a row with a footnote called in it too: its columns stand under those of the other rows.
func TestAFootnoteCallIsNoPartOfARow(t *testing.T) {
	super := "super"
	id, mathml := "m", "<math><mi>x</mi></math>"
	paper := &Paper{doc: &paperdoc.Document{Nodes: map[string]*paperdoc.Node{id: {ID: id, Type: "math", MathML: &mathml}}}}
	formula, number := &paperdoc.Span{Type: "math", Node: &id}, &paperdoc.Span{Type: "text"}
	call, again := &paperdoc.Span{Type: "note_reference"}, &paperdoc.Span{Type: "text", Script: &super}
	for _, test := range []struct {
		name    string
		content []*paperdoc.Span
		rest    int
		mark    string
	}{
		{"a number, a formula and two calls", []*paperdoc.Span{number, formula, call, again}, 2, " data-noted"},
		{"a formula and its number", []*paperdoc.Span{formula, number}, 2, ""},
		{"a formula, its number and a call", []*paperdoc.Span{formula, number, call}, 2, ""},
		{"a formula, a call and the number", []*paperdoc.Span{formula, call, number}, 2, " data-noted"},
		{"a call alone", []*paperdoc.Span{call}, 1, ""},
	} {
		if rest, mark := len(withoutNoteCalls(test.content)), paper.notedMark(test.content, false); rest != test.rest || mark != test.mark {
			t.Errorf("%s: %d spans left, mark %q", test.name, rest, mark)
		}
	}
}

// The rows of a gather have no common columns: the calls stand half of the widest row behind the middle.
func TestACallInAGatheredRow(t *testing.T) {
	mathml := `<math><mrow><mtable><mtr><mtd><mi>x</mi><mo>=</mo><mi>y</mi></mtd><mtd intent=":equation-label"><mtext>(1)</mtext></mtd></mtr></mtable></mrow></math>`
	if width := widestRow(pagetree.Parse(mathml)); width < 1500 || width > 3000 {
		t.Fatalf("x = y is %d thousandths of the text size wide", width)
	}
}
