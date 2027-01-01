package inks

import (
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A formula has its colour when the whole of it has one; the colours of its parts are left out and declared.
func TestFormulaInk(t *testing.T) {
	red, blue := mathml.Ink{Path: "/math", Color: "#aa0000"}, mathml.Ink{Path: "/math/mi[2]", Color: "#0000ff"}
	id := "formula"
	span := &paperdoc.Span{Type: "math", Node: &id}
	for _, test := range []struct {
		name  string
		inks  []mathml.Ink
		depth int
		want  string
		lost  bool
	}{
		{"the whole", []mathml.Ink{red}, 1, "#aa0000", false},
		{"a part", []mathml.Ink{blue}, 1, "", true},
		{"the whole and a part", []mathml.Ink{red, blue}, 1, "", true},
		{"black", nil, 1, "", false},
		{"outside a table", []mathml.Ink{red}, 0, "#aa0000", false},
		{"a part, outside a table", []mathml.Ink{blue}, 0, "", true},
	} {
		document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{id: {ID: id, Type: "math", MathColors: test.inks}}}
		ctx := core.New(core.DocFacts{Document: document, Nodes: document.Nodes}, nil)
		if got := Formula(ctx, core.Env{TableDepth: test.depth}, span); got.Color != test.want || (got.Loss != "") != test.lost {
			t.Errorf("%s: %+v, want %q, a loss: %t", test.name, got, test.want, test.lost)
		}
	}
}

// The colour of most of the text is that of the document and is written once; black, a pale one and that of a few words are not.
func TestUsualInk(t *testing.T) {
	text := func(ink, words string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &words, Color: &ink} }
	for _, test := range []struct {
		name    string
		content []*paperdoc.Span
		want    string
	}{
		{"most of it", []*paperdoc.Span{text("#23373b", "most of the text"), text("#ab5900", "a word")}, "#23373b"},
		{"a few words", []*paperdoc.Span{text("#000000", "most of the text"), text("#ab5900", "a word")}, ""},
		{"white", []*paperdoc.Span{text("#ffffff", "most of the text")}, ""},
		{"none", nil, ""},
	} {
		document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"p": {ID: "p", Type: "paragraph", Content: test.content}}}
		if got := Usual(document); got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

// Outside tables a word has its colour too; the usual one is the document's, and a link looks as this writer's links do.
func TestShownInkInTheText(t *testing.T) {
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{}}
	ctx := core.New(core.DocFacts{Document: document, Nodes: document.Nodes}, nil)
	ctx.Page.Ink = "#23373b"
	red, usual, link := "#aa0000", "#23373b", "https://example.org"
	for want, span := range map[string]*paperdoc.Span{
		"#aa0000": {Type: "text", Color: &red},
		"usual":   {Type: "text", Color: &usual},
		"link":    {Type: "text", Color: &red, ExternalLink: &link},
	} {
		if len(want) != len(red) {
			want = ""
		}
		if got := Shown(ctx, core.Env{}, span); got.Color != want {
			t.Errorf("%+v: %+v, want %q", span, got, want)
		}
	}
}
