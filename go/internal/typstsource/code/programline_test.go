package code

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The bar of a block stands in the text at the line that opens it, as tall as the block: it is no word of that line.
func TestEdgeRulesAreNoWords(t *testing.T) {
	opener := []*paperdoc.Span{textSpan("2 while"), textSpan(" do"), barSpan(300), textSpan(" ")}
	if kept := withoutEdgeRules(opener); len(kept) != 3 || kept[1] != opener[1] || kept[2] != opener[3] {
		t.Errorf("the bar behind the words is kept: %d spans", len(kept))
	}
	if len(opener) != 4 || opener[2].Type != "rule" {
		t.Error("the document's own spans were changed")
	}
	between := []*paperdoc.Span{textSpan("a"), barSpan(5), textSpan("b")}
	if kept := withoutEdgeRules(between); len(kept) != 3 {
		t.Errorf("a rule between words is dropped: %d spans", len(kept))
	}
}

func TestBarredLine(t *testing.T) {
	number := *spOf(1)
	line := paperdoc.ProgramLine{NumberSP: &number, IndentSP: *spOf(40), Bars: []paperdoc.ProgramBar{{AtSP: *spOf(20)}, {AtSP: *spOf(30), Foot: true}}}
	want := "#context block(above: par.leading, below: par.leading, inset: (left: 20pt))[" +
		"#block(stroke: (left: 0.4pt), outset: (top: par.leading), inset: (left: 10pt))[" +
		"#block(stroke: (left: 0.4pt), outset: (top: par.leading), inset: (left: 10pt))[" +
		"#place(bottom + left, dx: -10pt, line(length: 3.5pt, stroke: 0.4pt))" +
		"#set par(hanging-indent: 0pt, first-line-indent: 0pt)\n#parbreak()#h(-39pt)#box(width: 39pt)[3]words]]]"
	if got := barredLine(line, number, "", "#box(width: 39pt)[3]", "words"); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := barredLine(paperdoc.ProgramLine{IndentSP: *spOf(4), Bars: []paperdoc.ProgramBar{{AtSP: 0}}}, *spOf(4), "", "", "words"); got !=
		"#context block(above: par.leading, below: par.leading, inset: (left: 0pt))[#block(stroke: (left: 0.4pt), outset: (top: par.leading), inset: (left: 4pt))["+
			"#set par(hanging-indent: 0pt, first-line-indent: 0pt)\n#parbreak()words]]" {
		t.Errorf("a line without a number: %s", got)
	}
}
