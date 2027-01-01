package typstinline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

func TestGroundsOfWords(t *testing.T) {
	const pt = 65782 // a big point
	size, wide := int64(10*pt), int64(400*pt)
	text := func(words, color string) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &words, Color: &color, Style: &paperdoc.Style{SizeSP: &size}}
	}
	rule := func(width, height, depth, back int64, color string) *paperdoc.Span {
		none := int64(0)
		return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth, MarginLeftSP: &none, MarginRightSP: &back, Color: &color}
	}
	ground := rule(40*pt, 10*pt, 3*pt, -40*pt, "#000080")
	across, upright := rule(41*pt, 26214, 0, 0, "#0000ff"), rule(26214, 13*pt, 0, 0, "#0000ff")
	doc := &paperdoc.Document{PageGeometry: &paperdoc.PageGeometry{TextWidthSP: &wide}}
	for name, test := range map[string]struct {
		spans []*paperdoc.Span
		want  string
	}{
		"words on a ground": {[]*paperdoc.Span{text("A ", ""), ground, text("white", "#ffffff"), text(" word", "")},
			`A #box(width: 0pt, height: 0pt, place(dx: -2.99pt, dy: -10pt, rect(width: 40pt, height: 13pt, fill: rgb("#000080"))))#sym.wj;#text(fill: rgb("#ffffff"))[white] word`},
		"words in a frame on a ground": {[]*paperdoc.Span{ground, across, upright, text("blue", ""), upright, across},
			`#box(stroke: 0.4pt + rgb("#0000ff"), fill: rgb("#000080"), inset: 3pt)[blue]`},
		"a bar over the line": {[]*paperdoc.Span{rule(300*pt, 10*pt, 3*pt, -300*pt, "#000080"), text("Title", "")}, "Title"},
	} {
		if got := Inline(core.New(core.DocFacts{Document: doc}, nil), core.Env{}, test.spans, "p", 0); got != test.want {
			t.Errorf("%s: %s\nnot %s", name, got, test.want)
		}
	}
}
