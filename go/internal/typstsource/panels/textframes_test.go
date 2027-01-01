package panels

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

func ruleSpan(width, height int64) *paperdoc.Span {
	depth := int64(0)
	return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
}

func wordSpan(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &text} }

func pictureSpan() *paperdoc.Span {
	width, height := int64(50*65782), int64(30*65782)
	return &paperdoc.Span{Type: "image", WidthSP: &width, HeightSP: &height}
}

// A frame's four rules stand around its text or after it, and may reach into later parts of the float.
func TestFrameReader(t *testing.T) {
	const pt = 65782
	top, side := func() *paperdoc.Span { return ruleSpan(100*pt, 26214) }, func() *paperdoc.Span { return ruleSpan(26214, 40*pt) }
	read := func(contents ...[]*paperdoc.Span) (*frameReader, int, bool) {
		reader := &frameReader{skipID: "caption"}
		for _, content := range contents {
			reader.parts = append(reader.parts, &paperdoc.Node{Type: "paragraph", Content: content})
		}
		consumed, ok := reader.read(0)
		return reader, consumed, ok
	}
	word, table := wordSpan("text"), &paperdoc.Span{Type: "table", Grid: &paperdoc.Grid{}}
	reader, consumed, ok := read([]*paperdoc.Span{table, word, top(), side(), wordSpan(" "), side(), top()})
	if !ok || consumed != 1 || len(reader.frames) != 2 || reader.frames[0].pieces[0].spans[0] != table || reader.frames[1].pieces[0].spans[0] != word {
		t.Errorf("a frame after its text: %+v, %d, %v", reader.frames, consumed, ok)
	}
	reader, consumed, ok = read([]*paperdoc.Span{pictureSpan(), top(), side()}, []*paperdoc.Span{word}, []*paperdoc.Span{side(), top()})
	if !ok || consumed != 3 || len(reader.frames) != 2 || reader.frames[0].picture == nil || reader.frames[1].pieces[0].spans[0] != word {
		t.Errorf("a frame over three parts: %+v, %d, %v", reader.frames, consumed, ok)
	}
	for name, content := range map[string][]*paperdoc.Span{
		"an empty frame": {top(), side(), side(), top()},
		"an open frame":  {word, top(), side(), word},
		"two rules":      {word, top(), top()},
	} {
		if _, _, ok := read(content); ok {
			t.Errorf("%s was read as a frame around text", name)
		}
	}
}

// The labels before the pictures of a row belong to the pictures after them.
func TestHeadedRow(t *testing.T) {
	image := pictureSpan()
	for name, trial := range map[string]struct {
		spans []*paperdoc.Span
		want  bool
	}{
		"labels first":     {[]*paperdoc.Span{wordSpan("(a) "), image, wordSpan(" (b) "), image}, true},
		"labels after":     {[]*paperdoc.Span{image, wordSpan("(a)"), image, wordSpan("(b)")}, false},
		"words before":     {[]*paperdoc.Span{wordSpan("See "), image, wordSpan("and"), image}, false},
		"text at the end":  {[]*paperdoc.Span{wordSpan("(a)"), image, wordSpan("(b)"), image, wordSpan("end")}, false},
		"a lone picture":   {[]*paperdoc.Span{wordSpan("(a)"), image}, false},
		"a missing second": {[]*paperdoc.Span{wordSpan("(a)"), image, image}, false},
	} {
		if got := headedRow(trial.spans); got != trial.want {
			t.Errorf("%s: headedRow = %v", name, got)
		}
	}
}

// Subcaptions printed on one line, left before right, belong to panels side by side.
func TestPrintedBeside(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"a": {1}, "b": {1}, "c": {1}}).
		WithTops(map[string]float64{"a": 100, "b": 101, "c": 220}).
		WithGlyphs(map[string][]pagesetup.Glyph{"a": {{Page: 1, X: 10, Y: 100}}, "b": {{Page: 1, X: 200, Y: 101}}, "c": {{Page: 1, X: 200, Y: 220}}})
	a, b, c := &paperdoc.Node{ID: "a"}, &paperdoc.Node{ID: "b"}, &paperdoc.Node{ID: "c"}
	if !PrintedBeside(ctx, a, b) || PrintedBeside(ctx, b, a) || PrintedBeside(ctx, a, c) || PrintedBeside(ctx, a, &paperdoc.Node{ID: "none"}) {
		t.Error("only b stands beside a")
	}
}
