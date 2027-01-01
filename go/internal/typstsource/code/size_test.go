package code

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// setLine is a line's glyphs at columns of the width, from the page's left; "|" goes on with a new printed line.
func setLine(text string, width, down float64) []pagesetup.Glyph {
	glyphs, column := []pagesetup.Glyph{}, 0
	for _, letter := range text {
		if letter == '|' {
			column, down = 2, down+9
			continue
		}
		if letter != ' ' {
			glyphs = append(glyphs, pagesetup.Glyph{Page: 1, X: 100 + float64(float64(column)*width), Y: down, Text: string(letter)})
		}
		column++
	}
	return glyphs
}

// A listing's size is the one at which Typst's face has the columns of the print; the longest line LaTeX did not break must fit.
func TestListingKeepsThePrintedColumns(t *testing.T) {
	for want, lines := range map[string][]string{
		"#ltd-listing(8.72pt, 20)[": {"def f(x):", "    return x   + one"},
		"#ltd-listing(8.72pt, 9)[":  {"def f(x):", "a long line that goes| on"},
		"#ltd-listing(8.72pt, 0)[":  {"a long line that goes| on"},
		"#raw(block: true, ":        {"x", "y"},
	} {
		nodes := map[string]*paperdoc.Node{"c": {ID: "c", Type: "code"}}
		glyphs := map[string][]pagesetup.Glyph{}
		for at, line := range lines {
			id, text := string(rune('a'+at))+"-line", strings.ReplaceAll(line, "|", "")
			nodes[id] = &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "rule"}, {Type: "text", Text: &text}}}
			nodes["c"].Children = append(nodes["c"].Children, id)
			glyphs[id] = setLine(line, 5.25, 100+float64(float64(at)*20))
		}
		ctx := core.New(core.DocFacts{Nodes: nodes}, codeTestHost{})
		ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{}).WithGlyphs(glyphs)
		if got := Code(ctx, core.Env{}, ctx.Node("c")); !strings.HasPrefix(got, want) {
			t.Errorf("%q = %q, want %q...", lines, got, want)
		}
	}
}

// The number of a line need not stand on the columns of its code, and letters behind a formula have no known column.
func TestColumnsAreMeasuredBehindTheNumber(t *testing.T) {
	text, more := "12 let x", " in the rest"
	glyphs := append(setLine("12", 3, 50), setLine("   let x", 6, 50)...)
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"l": {ID: "l", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}, {Type: "math"}, {Type: "text", Text: &more}}},
	}}, codeTestHost{})
	ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{}).WithGlyphs(map[string][]pagesetup.Glyph{"l": glyphs})
	if line := measuredLine(ctx, "l"); line.width != 6 || line.span != 4 || line.columns != 20 || line.broken {
		t.Errorf("line = %+v", line)
	}
}
