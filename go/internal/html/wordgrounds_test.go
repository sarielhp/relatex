package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The ground of a \colorbox in a line is as large as its text, not as in print; the bar of a slide's title keeps its size.
func TestTheGroundOfWordsHasTheSizeOfItsText(t *testing.T) {
	size, wide, none, tall, deep := int64(10<<16), int64(400<<16), int64(0), int64(10<<16), int64(3<<16)
	words, color := "words", "#ffcc00"
	for width, want := range map[int64]string{
		40 << 16:  `data-on-size-sp="655360" style="display:inline-block;width:4.0000em;height:1.3000em;vertical-align:-0.3000em;background:#ffcc00;margin:0 -3.7000em 0 -0.3000em"`,
		300 << 16: `width:398.505604px`,
	} {
		back := -width
		ground := &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &tall, DepthSP: &deep, MarginLeftSP: &none, MarginRightSP: &back, Color: &color}
		text := &paperdoc.Span{Type: "text", Text: &words, Style: &paperdoc.Style{SizeSP: &size}}
		doc := &paperdoc.Document{Root: "d", PageGeometry: &paperdoc.PageGeometry{TextWidthSP: &wide}, Nodes: map[string]*paperdoc.Node{"d": {ID: "d", Type: "document"}}}
		paper := &Paper{doc: doc}
		got := paper.withText(paper.ruleSpan(ground), []*paperdoc.Span{ground, text}, 0)
		if !strings.Contains(got, want) {
			t.Errorf("%s\nhas no %s", got, want)
		}
	}
}
