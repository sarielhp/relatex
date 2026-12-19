package pagesetup

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// captionLine is one layout line of words from x, each 30pt wide with a 5pt space.
func captionLine(line int, x float64, texts ...string) []LayoutWord {
	words := []LayoutWord{}
	for _, text := range texts {
		words = append(words, LayoutWord{Text: text, Line: line, Boxes: [][]float64{{x, 100, x + 30, 108}}})
		x += 35
	}
	return words
}

// captionFloat is a float node whose caption prints head and holds a paragraph of text.
func captionFloat(nodes map[string]*paperdoc.Node, id, head, text string) *paperdoc.Node {
	nodes["c"+id] = &paperdoc.Node{ID: "c" + id, Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: &head},
		Children: []string{"p" + id}}
	nodes["p"+id] = &paperdoc.Node{ID: "p" + id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
	float := &paperdoc.Node{ID: id, Type: "figure_float", Children: []string{"c" + id}}
	nodes[id] = float
	return float
}

// papers3/0557: Fig. 3's caption line stands in the right column (a column float whose 2x2 panels LaTeX set
// at \columnwidth), its last word broken at a hyphen; a body line in the right column opens "Figure 2
// shows the distribution", which is no caption of Figure 2; Fig. 1's caption crosses the gutter (a
// figure*). Only Fig. 3, and the case's caption recorded without its head, are column floats.
func TestColumnByCaptionMatchesTheFloatsOwnCaption(t *testing.T) {
	setup := PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 70, Columns: 2, Gutter: 14}
	words := captionLine(1, 320, "Fig.", "3:", "Examples", "of", "discrep-")
	words = append(words, captionLine(2, 320, "Figure", "2", "shows", "the", "distribution")...)
	words = append(words, captionLine(3, 54, "Fig.", "1:", "Network", "architecture", "for", "predicting", "free-flow", "speeds.",
		"across", "the", "gutter", "of", "the", "page")...)
	words = append(words, captionLine(4, 54, "Figure", "5:", "Four", "panels", "set")...)
	page := WirePage(LayoutPageWire{Width: 612, Height: 792, Words: words})
	setup.WideHeads = WideCaptionHeads(page.Heads, setup)
	setup.ColumnHeads = ColumnCaptionHeads(page.Heads, setup)
	nodes := map[string]*paperdoc.Node{}
	fig3 := captionFloat(nodes, "f3", "Fig. 3", "Fig. 3: Examples of discrepancies in the predicted free-flow speed")
	fig2 := captionFloat(nodes, "f2", "Fig. 2", "Fig. 2: Histograms of various road features in our dataset.")
	fig1 := captionFloat(nodes, "f1", "Fig. 1", "Fig. 1: Network architecture for predicting free-flow speeds.")
	fig5 := captionFloat(nodes, "f5", "Figure 5", "Four panels set two to a line.")
	if !setup.ColumnByCaption(nodes, fig3) {
		t.Error("Fig. 3 printed its caption in one column: a column float")
	}
	if !setup.ColumnByCaption(nodes, fig5) {
		t.Error("Figure 5's caption text without its head still matches its line")
	}
	if setup.ColumnByCaption(nodes, fig2) {
		t.Error(`a body line opening "Figure 2 shows" is no caption of Fig. 2`)
	}
	if setup.ColumnByCaption(nodes, fig1) {
		t.Error("Fig. 1 crosses the gutter: a figure*")
	}
	other := "Fig. 3: Something else entirely"
	if setup.ColumnByCaption(nodes, captionFloat(nodes, "g3", "Fig. 3", other)) {
		t.Error("a float with the same head but another caption text is no match")
	}
	// papers/0097: two minipages of a figure* print Figures 4 and 5 each within a column's width; a float
	// with two captions is no column float, though each line stands in a column.
	twin := captionFloat(nodes, "f4", "Fig. 3", "Fig. 3: Examples of discrepancies in the predicted free-flow speed")
	captionFloat(nodes, "f6", "Figure 5", "Four panels set two to a line.")
	twin.Children = append(twin.Children, "cf6")
	if setup.ColumnByCaption(nodes, twin) {
		t.Error("a float holding two captions is no column float")
	}
	one := setup
	one.Columns, one.Gutter = 1, 0
	if one.ColumnHeads = ColumnCaptionHeads(page.Heads, one); one.ColumnByCaption(nodes, fig3) {
		t.Error("a one-column setup has no column floats")
	}
}

// The model records no float environment, so ColumnByCaption cannot tell a figure* from a figure when the
// figure*'s one caption stands inside one column's width (a short caption in a 0.45\textwidth minipage at
// the block's left edge): it is read as a column float. This pins the limit; a model record of the star or
// span would let ColumnByCaption refuse it.
func TestColumnByCaptionCannotSeeTheStar(t *testing.T) {
	setup := PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 70, Columns: 2, Gutter: 14}
	page := WirePage(LayoutPageWire{Width: 612, Height: 792, Words: captionLine(1, 54, "Figure", "7:", "Short", "caption.")})
	setup.WideHeads = WideCaptionHeads(page.Heads, setup)
	setup.ColumnHeads = ColumnCaptionHeads(page.Heads, setup)
	nodes := map[string]*paperdoc.Node{}
	starred := captionFloat(nodes, "f7", "Figure 7", "Short caption.")
	if !setup.ColumnByCaption(nodes, starred) {
		t.Fatal("limit changed: a figure* with a caption inside one column is no longer read as a column float; " +
			"update ColumnByCaption's doc comment and this test")
	}
}

func TestStarredFloatOverridesCaptionLineHeuristic(t *testing.T) {
	setup := PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 70, Columns: 2, Gutter: 14}
	page := WirePage(LayoutPageWire{Width: 612, Height: 792, Words: captionLine(1, 54, "Figure", "7:", "Short", "caption.")})
	setup.ColumnHeads = ColumnCaptionHeads(page.Heads, setup)
	nodes := map[string]*paperdoc.Node{}
	starred := captionFloat(nodes, "f7", "Figure 7", "Short caption.")
	kind, flag := "float", true
	starred.Semantics = &paperdoc.Semantics{Kind: &kind, Starred: &flag}
	if !setup.WideByCaption(nodes, starred) {
		t.Fatal("WideByCaption returned false for a starred float even with Columns == 2")
	}
	if setup.ColumnByCaption(nodes, starred) {
		t.Fatal("ColumnByCaption returned true for a starred float")
	}
}

func TestFloatWidthSPOverridesCaptionLineHeuristic(t *testing.T) {
	setup := PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 70, Columns: 2, Gutter: 14}
	page := WirePage(LayoutPageWire{Width: 612, Height: 792, Words: captionLine(1, 54, "Figure", "7:", "Short", "caption.")})
	setup.ColumnHeads = ColumnCaptionHeads(page.Heads, setup)
	nodes := map[string]*paperdoc.Node{}
	wide := captionFloat(nodes, "f7", "Figure 7", "Short caption.")
	kind, widthSP := "float", int64(33000000) // ~501.7pt > column 245pt
	wide.Semantics = &paperdoc.Semantics{Kind: &kind, WidthSP: &widthSP}
	if !setup.WideByCaption(nodes, wide) {
		t.Fatal("WideByCaption returned false for a wide WidthSP float")
	}
	if setup.ColumnByCaption(nodes, wide) {
		t.Fatal("ColumnByCaption returned true for a wide WidthSP float")
	}
}

// sidesSetup reads a page's caption head lines into a two-column setup's sides.
func sidesSetup(words []LayoutWord) PageSetup {
	setup := PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 70, Columns: 2, Gutter: 14}
	page := WirePage(LayoutPageWire{Width: 612, Height: 792, Words: words})
	setup.WideHeads = WideCaptionHeads(page.Heads, setup)
	setup.ColumnHeads = ColumnCaptionHeads(page.Heads, setup)
	setup.LeftHeads, setup.RightHeads = SideCaptionHeads(page.Heads, setup)
	return setup
}

// sidesFloat is a table float holding the captions TABLE II and TABLE III.
func sidesFloat(nodes map[string]*paperdoc.Node) *paperdoc.Node {
	two := captionFloat(nodes, "s2", "TABLE II", "Perplexity of the models.")
	three := captionFloat(nodes, "s3", "TABLE III", "Results with optimizations.")
	float := &paperdoc.Node{ID: "s", Type: "table_float", Children: append(slices.Clone(two.Children), three.Children...)}
	nodes["s"] = float
	return float
}

// A caption whose head line is read on both sides of the gutter tells no side: TABLE II seen in both
// columns beside TABLE III in the left one leaves the float in its column, while TABLE II right and
// TABLE III left span the columns.
func TestCaptionSeenOnBothSidesCountsOnNeither(t *testing.T) {
	nodes := map[string]*paperdoc.Node{}
	float := sidesFloat(nodes)
	both := captionLine(1, 54, "TABLE", "II")
	both = append(both, captionLine(2, 330, "TABLE", "II")...)
	both = append(both, captionLine(3, 54, "TABLE", "III")...)
	if sidesSetup(both).CaptionsOnBothSides(nodes, float) {
		t.Error("TABLE II on both sides and TABLE III left: want no span")
	}
	split := append(captionLine(1, 330, "TABLE", "II"), captionLine(3, 54, "TABLE", "III")...)
	if !sidesSetup(split).CaptionsOnBothSides(nodes, float) {
		t.Error("TABLE II right and TABLE III left: want a span")
	}
}

// The head alone is matched in every class, so a body line that is only a head ("TABLE III", a line of
// its own in the right column) is read as that caption's line: with TABLE II's caption in the left column
// the float spans the columns. This pins the limit; a change to it must update captionInLines' comment.
func TestHeadAloneBodyLineIsReadAsTheCaption(t *testing.T) {
	nodes := map[string]*paperdoc.Node{}
	float := sidesFloat(nodes)
	words := append(captionLine(1, 54, "TABLE", "II:", "Perplexity", "of"), captionLine(5, 330, "TABLE", "III")...)
	if !sidesSetup(words).CaptionsOnBothSides(nodes, float) {
		t.Fatal("limit changed: a head-only line no longer counts as its caption's; update captionInLines' comment and this test")
	}
	if sidesSetup(captionLine(1, 54, "TABLE", "II:", "Perplexity", "of")).CaptionsOnBothSides(nodes, float) {
		t.Error("one caption seen, on one side: want no span")
	}
}
