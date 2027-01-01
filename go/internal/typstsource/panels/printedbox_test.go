package panels

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

func TestBoxed(t *testing.T) {
	gray := &paperdoc.Panel{Number: 1, Fill: "#cccccc"}
	head := &paperdoc.Panel{Number: 2, Fill: "#000000", Line: "#0000ff", LinePt: 1, Title: true}
	text := &paperdoc.Panel{Number: 2, Fill: "#ffffff", Line: "#0000ff", LinePt: 1}
	got := Boxed([]BoxPart{{nil, "before"}, {gray, "one"}, {gray, "two"}, {head, "title"}, {text, "body"}, {nil, "behind"}})
	want := []string{"before", "#block(width: 100%, fill: rgb(\"#cccccc\"), inset: 6pt)[\n#set par(first-line-indent: 0pt)\none\n\ntwo\n]",
		"#block(width: 100%, stroke: 1pt + rgb(\"#0000ff\"))[\n#set par(first-line-indent: 0pt)\n" +
			"#block(width: 100%, fill: rgb(\"#000000\"), inset: 6pt, below: 0pt, sticky: true)[\ntitle\n]\n" +
			"#block(width: 100%, fill: rgb(\"#ffffff\"), inset: 6pt, above: 0pt)[\nbody\n]\n]", "behind"}
	if !slices.Equal(got, want) {
		t.Errorf("%s\nnot\n%s", strings.Join(got, "\n--\n"), strings.Join(want, "\n--\n"))
	}
	// Typst takes a new page only outside a block.
	got = Boxed([]BoxPart{{gray, "one"}, {gray, "#pagebreak()"}, {gray, "two"}})
	if len(got) != 3 || !strings.HasPrefix(got[0], "#block(") || got[1] != "#pagebreak()" || !strings.HasPrefix(got[2], "#block(") {
		t.Errorf("a page break in a box: %q", got)
	}
}

func TestWithoutBox(t *testing.T) {
	rule := func(width, height, back int64, color string) *paperdoc.Span {
		none := int64(0)
		return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &none, MarginLeftSP: &none, MarginRightSP: &back, Color: &color}
	}
	words := "words"
	ground, line := rule(200<<16, 30<<16, -200<<16, "#cccccc"), rule(200<<16, 26214, 0, "#0000ff")
	title := int64(3)
	node := &paperdoc.Node{ID: "p", Type: "paragraph", Content: []*paperdoc.Span{ground, line, {Type: "text", Text: &words}, line},
		Semantics: &paperdoc.Semantics{TitleSpans: &title}}
	if WithoutBox(node) != node || OnGround(core.Env{}, node).Ground != "" {
		t.Error("a paragraph in no box is changed")
	}
	node.Panel = &paperdoc.Panel{Number: 1, Fill: "#cccccc", Line: "#0000ff", LinePt: 0.4}
	own := WithoutBox(node)
	if len(own.Content) != 1 || own.Content[0].Text != &words || *own.Semantics.TitleSpans != 1 || len(node.Content) != 4 {
		t.Errorf("%d spans, a title of %d", len(own.Content), *own.Semantics.TitleSpans)
	}
	if OnGround(core.Env{}, node).Ground != "#cccccc" {
		t.Error("the words are not on the ground of their box")
	}
	node.Panel = &paperdoc.Panel{Number: 1, Fill: "#eeeeee"}
	if len(WithoutBox(node).Content) != 4 {
		t.Error("a ground of another colour is no part of the box")
	}
}
