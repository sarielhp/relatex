package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// algorithmPageCtx: a two-column page with a page-wide figure (a 500pt image; a 100pt one when
// !wideImage), a paragraph and then an algorithm float, printed on the pages given (no glyph
// owners when wide is 0).
func algorithmPageCtx(wide int, text []int, algorithm int, wideImage bool) (*core.Ctx, *paperdoc.Node) {
	imageWidth := int64(500 * 65536)
	if !wideImage {
		imageWidth = 100 * 65536
	}
	imageHeight := int64(200 * 65536)
	line, words := "1 return", "Text before the algorithm."
	nodes := map[string]*paperdoc.Node{
		"root":  {ID: "root", Type: "section", Children: []string{"wide", "text", "alg"}},
		"wide":  {ID: "wide", Type: "figure_float", Children: []string{"image"}},
		"image": {ID: "image", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &imageWidth, HeightSP: &imageHeight}}},
		"text":  {ID: "text", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &words}}},
		"alg":   {ID: "alg", Type: "figure_float", Children: []string{"line"}},
		"line":  {ID: "line", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &line}}},
	}
	document := &paperdoc.Document{Root: "root", Nodes: nodes}
	ctx := core.New(core.DocFacts{Document: document, Nodes: nodes}, nil)
	ctx.Parents = core.NewParents(map[string]string{"wide": "root", "text": "root", "alg": "root", "image": "wide", "line": "alg"})
	ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 54, Columns: 2, Gutter: 12, TextSize: 10}
	if wide > 0 {
		ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"image": {wide}, "text": text, "line": {algorithm}})
	}
	return ctx, nodes["alg"]
}

// wideFigureCtx: a two-column page with a paragraph and then a wide figure float (a 500pt
// image; a 100pt column figure when !wideImage) printed on the pages given (no glyph
// owners when before is nil and figure is 0).
func wideFigureCtx(before, figure []int, wideImage bool) (*core.Ctx, *paperdoc.Node) {
	imageWidth := int64(500 * 65536)
	if !wideImage {
		imageWidth = 100 * 65536
	}
	imageHeight := int64(200 * 65536)
	line, words := "1 return", "Text before the figure."
	nodes := map[string]*paperdoc.Node{
		"root":    {ID: "root", Type: "section", Children: []string{"text", "fig"}},
		"text":    {ID: "text", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &words}}},
		"fig":     {ID: "fig", Type: "figure_float", Children: []string{"body", "caption"}},
		"body":    {ID: "body", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &imageWidth, HeightSP: &imageHeight}}},
		"caption": {ID: "caption", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &line}}},
	}
	document := &paperdoc.Document{Root: "root", Nodes: nodes}
	ctx := core.New(core.DocFacts{Document: document, Nodes: nodes}, nil)
	ctx.Parents = core.NewParents(map[string]string{"text": "root", "fig": "root", "body": "fig", "caption": "fig"})
	ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 54, Columns: 2, Gutter: 12, TextSize: 10, HalfColumn: true}
	if before != nil || figure != nil {
		ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"text": before, "body": figure, "caption": figure})
	}
	return ctx, nodes["fig"]
}

// A wide float whose LaTeX print opens a later page than the block before it starts a new
// page. One on the same page, preceded by text that runs onto its page, at the start of
// the parent, narrow, inside a float body or without glyph owners does not.
func TestWideFloatDeferred(t *testing.T) {
	ctx, fig := wideFigureCtx([]int{1}, []int{2}, true)
	if !wideFloatDeferred(ctx, core.Env{}, fig) {
		t.Error("wide float deferred past the preceding text does not start a page")
	}
	if wideFloatDeferred(ctx, core.Env{FloatDepth: 1}, fig) {
		t.Error("a wide float inside a float starts a page")
	}
	cases := []struct {
		name      string
		before    []int
		figure    []int
		wideImage bool
	}{
		{"same page", []int{2}, []int{2}, true},
		{"text runs on to the float's page", []int{1, 2}, []int{2}, true},
		{"column float", []int{1}, []int{2}, false},
		{"no glyph owners", nil, nil, true},
	}
	for _, c := range cases {
		ctx, fig = wideFigureCtx(c.before, c.figure, c.wideImage)
		if wideFloatDeferred(ctx, core.Env{}, fig) {
			t.Errorf("%s: the wide float starts a page", c.name)
		}
	}
	ctx, fig = wideFigureCtx([]int{1}, []int{2}, true)
	ctx.Doc.Document.Nodes["root"].Children = []string{"fig"}
	ctx.Parents = core.NewParents(map[string]string{"fig": "root", "body": "fig", "caption": "fig"})
	ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"body": {2}, "caption": {2}})
	if wideFloatDeferred(ctx, core.Env{}, fig) {
		t.Error("a wide float with no earlier sibling starts a page")
	}
	ctx, fig = wideFigureCtx([]int{1}, []int{2}, true)
	if ctx.Scope.Nested(func() string {
		if wideFloatDeferred(ctx, core.Env{}, fig) {
			t.Error("a wide float inside a content block starts a page")
		}
		return ""
	}) != "" {
		t.Fatal("nested scope returned content")
	}
	ctx, fig = wideFigureCtx([]int{1}, []int{2}, true)
	ctx.Page.HalfColumn = false
	if wideFloatDeferred(ctx, core.Env{}, fig) {
		t.Error("a wide float in a full article starts a page")
	}
}

// An algorithm LaTeX deferred past the page-wide float before it (the text before it ends on the
// float's page, the algorithm opens the next) starts a new page. One whose text runs on to its own
// page, one with pages of text after a wide figure pages back, one on the float's page, one after a
// column float, a figure that is no algorithm, one in a float body and any of a build without glyph
// owners do not.
func TestAlgorithmAfterWideFloat(t *testing.T) {
	ctx, alg := algorithmPageCtx(2, []int{2}, 3, true)
	if !algorithmAfterWideFloat(ctx, core.Env{}, alg, "Algorithm") {
		t.Error("algorithm deferred past the wide float does not start a page")
	}
	if algorithmAfterWideFloat(ctx, core.Env{}, alg, "Figure") {
		t.Error("a figure starts a page")
	}
	if algorithmAfterWideFloat(ctx, core.Env{FloatDepth: 1}, alg, "Algorithm") {
		t.Error("an algorithm inside a float starts a page")
	}
	cases := []struct {
		name      string
		wide      int
		text      []int
		algorithm int
		wideImage bool
	}{
		{"text running on to the algorithm's page", 2, []int{2, 3}, 3, true},
		{"pages of text after a wide figure pages back", 2, []int{3, 4}, 5, true},
		{"text from the wide figure's page to the algorithm's", 2, []int{2, 3, 4, 5}, 5, true},
		{"algorithm on the wide float's page", 3, []int{3}, 3, true},
		{"a column float before it", 2, []int{2}, 3, false},
		{"no glyph owners", 0, nil, 0, true},
	}
	for _, c := range cases {
		ctx, alg = algorithmPageCtx(c.wide, c.text, c.algorithm, c.wideImage)
		if algorithmAfterWideFloat(ctx, core.Env{}, alg, "Algorithm") {
			t.Errorf("%s: the algorithm starts a page", c.name)
		}
	}
}
