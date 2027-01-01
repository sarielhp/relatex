package html

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestTheNumbersOfEquationsInCells(t *testing.T) {
	for text, want := range map[string]bool{"(1)": true, "(A.3b)": true, "(2.14)": true, "(a)": true, "(∗)": true, "(max)": false, "(x, 1)": false, "1": false} {
		if got := paperdoc.EquationNumber(&paperdoc.Span{Type: "text", Text: &text}); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
	for formula, want := range map[string]bool{"<math alttext='x' display='block' id='n'>": true, `<math display="block">`: true, "<math display='inline'>": false} {
		if got := displayedFormula.MatchString(formula); got != want {
			t.Errorf("%s: %v", formula, got)
		}
	}
}

// A formula on lines of its own among the words of a cell: the word before it is no part of its line, and its number is.
func TestTheLineOfANumberedFormulaInACell(t *testing.T) {
	text := func(words string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &words} }
	formula := &paperdoc.Span{Type: "math"}
	content := []*paperdoc.Span{text("the constraint"), formula, text("(2)"), text("holds")}
	for shown, want := range map[bool]string{
		true:  `the constraint<span data-join data-number-line>F(2)</span>`,
		false: `the <span data-join>constraintF(2)</span>`,
	} {
		run := &joinRun{shown: func(*paperdoc.Span) bool { return shown }}
		plain := func(piece string, _ bool) string { return piece }
		before, joined := run.text(content, 0, plain)
		if !joined {
			before = *content[0].Text
		}
		got := before + run.formula(content, 1, "F")
		after, _ := run.text(content, 2, plain)
		if got += after; got != want {
			t.Errorf("shown %v: %s, want %s", shown, got, want)
		}
	}
	if numberNext(content, 3) || numberNext(content, 4) {
		t.Error("a word is no number")
	}
}
