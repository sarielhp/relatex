package panels

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestFramedParagraph(t *testing.T) {
	rule := func(width, height int64) *paperdoc.Span {
		none := int64(0)
		return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &none}
	}
	text := func(words string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &words} }
	const pt = 65536
	across, upright := rule(200*pt, 26214), rule(26214, 30*pt)
	paragraph := func(spans ...*paperdoc.Span) *paperdoc.Node {
		return &paperdoc.Node{ID: "p", Type: "paragraph", Content: spans}
	}
	title := int64(3)
	framed := paragraph(across, upright, text("Title"), text("words"), upright, across)
	framed.Semantics = &paperdoc.Semantics{TitleSpans: &title}
	own, opening, ok := FramedParagraph(framed, 400)
	if !ok || len(own.Content) != 2 || *own.Semantics.TitleSpans != 1 || *framed.Semantics.TitleSpans != 3 || !strings.HasPrefix(opening, "#block(width: 199.") {
		t.Fatalf("%v %q %+v", ok, opening, own)
	}
	if _, opening, _ = FramedParagraph(framed, 210); !strings.HasPrefix(opening, "#block(width: 100%, ") {
		t.Errorf("a frame of the column's width: %q", opening)
	}
	line := rule(26214, 12*pt)
	if _, opening, _ = FramedParagraph(paragraph(across, line, text("words"), line, across), 400); !strings.HasPrefix(opening, "#block(stroke: ") {
		t.Errorf("one line: %q", opening)
	}
	for name, node := range map[string]*paperdoc.Node{
		"a framed word in a sentence": paragraph(text("a"), across, upright, text("b"), upright, across, text("c")),
		"a frame around nothing":      paragraph(across, upright, text(" "), upright, across),
		"two lines":                   paragraph(across, text("words"), across),
	} {
		if _, _, ok := FramedParagraph(node, 400); ok {
			t.Errorf("%s is no framed paragraph", name)
		}
	}
}
