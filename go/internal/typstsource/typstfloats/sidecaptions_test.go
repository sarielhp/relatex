package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// sideCaptionPage is a two-column page (columns 245pt, gutter 302-316pt) whose layout records IEEE
// caption heads alone on their lines, "TABLE II" at x2 and "TABLE III" at x3.
func sideCaptionPage(x2, x3 float64) pagesetup.PageSetup {
	setup := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 70, Columns: 2, Gutter: 14}
	word := func(text string, line int, x float64) pagesetup.LayoutWord {
		return pagesetup.LayoutWord{Text: text, Line: line, Boxes: [][]float64{{x, 100, x + 25, 108}}}
	}
	words := []pagesetup.LayoutWord{word("TABLE", 1, x2), word("II", 1, x2+28), word("TABLE", 2, x3), word("III", 2, x3+28)}
	page := pagesetup.WirePage(pagesetup.LayoutPageWire{Width: 612, Height: 792, Words: words})
	setup.WideHeads = pagesetup.WideCaptionHeads(page.Heads, setup)
	setup.ColumnHeads = pagesetup.ColumnCaptionHeads(page.Heads, setup)
	setup.LeftHeads, setup.RightHeads = pagesetup.SideCaptionHeads(page.Heads, setup)
	return setup
}

// twoTableFloat is papers6/0823's float: Tables II and III, each a caption and a paragraph.
func twoTableFloat() (map[string]*paperdoc.Node, *paperdoc.Node) {
	nodes := map[string]*paperdoc.Node{}
	float := &paperdoc.Node{ID: "t", Type: "table_float"}
	for _, part := range []struct{ id, head, text string }{
		{"2", "TABLE II", "Perplexity and results of the models."},
		{"3", "TABLE III", "GLA results with various optimizations."},
	} {
		head, text := part.head, part.text
		nodes["c"+part.id] = &paperdoc.Node{ID: "c" + part.id, Type: "float_caption",
			Semantics: &paperdoc.Semantics{PrintedHead: &head}, Children: []string{"p" + part.id}}
		nodes["p"+part.id] = &paperdoc.Node{ID: "p" + part.id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
		float.Children = append(float.Children, "c"+part.id)
	}
	nodes["t"] = float
	return nodes, float
}

func sideOptions(setup pagesetup.PageSetup) string {
	nodes, float := twoTableFloat()
	ctx := core.New(core.DocFacts{Nodes: nodes}, nil)
	ctx.Page = setup
	return WideFloatOptions(ctx, float)
}

// Captions LaTeX printed on both sides of the gutter (side-by-side minipages of a table*, papers6/0823:
// TABLE II centred at x 216, TABLE III at x 473) place the float across the columns.
func TestCaptionsOnBothSidesSpanTheColumns(t *testing.T) {
	if got := sideOptions(sideCaptionPage(150, 420)); got != `, placement: top, scope: "parent"` {
		t.Errorf("captions on both sides: options %q, want the parent scope", got)
	}
}

// Both captions in one column (two tables stacked in a column float), or in the other column, leave the
// float in its column, as before.
func TestCaptionsInOneColumnStayInTheColumn(t *testing.T) {
	for name, setup := range map[string]pagesetup.PageSetup{
		"left":  sideCaptionPage(100, 150),
		"right": sideCaptionPage(350, 420),
	} {
		if got := sideOptions(setup); got != "" {
			t.Errorf("%s column: options %q, want none", name, got)
		}
	}
}
