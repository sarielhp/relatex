package typstinline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

func TestFramedWords(t *testing.T) {
	rule := func(width, height int64, color string) *paperdoc.Span {
		none := int64(0)
		return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &none, Color: &color}
	}
	text := func(words string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &words} }
	across, upright := rule(2432040, 26214, "#0000ff"), rule(26214, 862454, "#0000ff")
	got := Inline(core.New(core.DocFacts{}, nil), core.Env{},
		[]*paperdoc.Span{text("A word "), across, upright, text(" framed"), text(" "), upright, across, text(" in a line")}, "p", 0)
	if want := `A word #box(stroke: 0.4pt + rgb("#0000ff"), inset: 3pt)[framed] in a line`; got != want {
		t.Errorf("%q, not %q", got, want)
	}
}
