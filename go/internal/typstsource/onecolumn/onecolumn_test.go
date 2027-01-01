package onecolumn

import (
	"math"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// twoColumns is a page of two columns of 250pt, 20pt apart, 50pt in from its left edge.
func twoColumns() pagesetup.PageSetup {
	return pagesetup.PageSetup{Width: 620, Height: 800, Left: 50, Right: 50, Top: 60, Bottom: 60, Columns: 2, Gutter: 20, TextSize: 10}
}

// line is glyphs every 5pt from one place to another on a page.
func line(page int, from, to float64) []pagesetup.Glyph {
	glyphs := []pagesetup.Glyph{}
	for x := from; x <= to; x += 5 {
		glyphs = append(glyphs, pagesetup.Glyph{Page: page, X: x, Y: 100})
	}
	return glyphs
}

// displayCtx is a document of one display, in the parent when one is given, with the glyphs.
func displayCtx(glyphs []pagesetup.Glyph, tag, parent string) *core.Ctx {
	formula := "m"
	nodes := map[string]*paperdoc.Node{
		"d": {ID: "d", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: &formula}}},
		"m": {ID: "m", Type: "math", Children: []string{"r"}},
		"r": {ID: "r", Type: "math_row", Tag: &tag, HasTag: tag != ""},
	}
	parents := map[string]string{"m": "d", "r": "m"}
	if parent != "" {
		nodes["f"] = &paperdoc.Node{ID: "f", Type: parent, Children: []string{"d"}}
		parents["d"] = "f"
	}
	ctx := core.New(core.DocFacts{Nodes: nodes}, nil)
	ctx.Parents = core.NewParents(parents)
	ctx.Page = twoColumns()
	ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"m": {1}}).WithGlyphs(map[string][]pagesetup.Glyph{"m": glyphs})
	return ctx
}

func TestChoose(t *testing.T) {
	// A formula of a column with its number at the right margin of the page (papers4/1072).
	margin := line(1, 200, 330)
	for index, char := range "(B2)" {
		margin = append(margin, pagesetup.Glyph{Page: 1, X: 540 + 5*float64(index), Y: 100, Text: string(char)})
	}
	broken := append(line(1, 150, 290), line(1, 350, 480)...)
	for _, trial := range []struct {
		name        string
		glyphs      []pagesetup.Glyph
		tag, parent string
		narrowed    bool
	}{
		{"across both columns", line(1, 60, 540), "", "", true},
		{"across the gutter, readable in a column", line(1, 60, 380), "", "", false},
		{"the same with a number beside it", line(1, 60, 380), "(12)", "", true},
		{"short, its number at the margin", margin, "(B2)", "", false},
		{"overfull in its column", line(1, 50, 310), "", "", false},
		{"broken at the foot of a column", broken, "", "", false},
		{"in a figure across the columns", line(1, 60, 540), "", "figure_float", false},
	} {
		choice, narrowed := Choose(displayCtx(trial.glyphs, trial.tag, trial.parent))
		if narrowed != trial.narrowed {
			t.Errorf("%s: one column = %v (%+v), want %v", trial.name, narrowed, choice, trial.narrowed)
		}
	}
	ctx := displayCtx(line(1, 60, 540), "", "")
	ctx.Page.Columns = 1
	if _, narrowed := Choose(ctx); narrowed {
		t.Error("a paper of one column was set in one")
	}
}

// letterFront is the front state of a letter without sections: every block stands before the first section.
type letterFront struct {
	core.FrontMatter
	abstract []string
}

func (letterFront) FrontBlocks() []string      { return []string{"d"} }
func (f letterFront) AbstractBlocks() []string { return f.abstract }

func TestChooseInLetterWithoutSections(t *testing.T) {
	ctx := displayCtx(line(1, 60, 540), "", "")
	ctx.Front = letterFront{FrontMatter: ctx.Front}
	if _, narrowed := Choose(ctx); !narrowed {
		t.Error("a display of the body before any section does not count")
	}
	ctx.Front = letterFront{FrontMatter: ctx.Front, abstract: []string{"d"}}
	if _, narrowed := Choose(ctx); narrowed {
		t.Error("a display of the abstract counts")
	}
}

func TestApply(t *testing.T) {
	ctx := displayCtx(line(1, 60, 540), "", "")
	ctx.Page.TwoSided, ctx.Page.WideHeads = true, "|Figure 1|"
	choice, _ := Choose(ctx)
	if choice.Displays != 1 || choice.Widest != 485 || choice.Column != 250 || math.Abs(choice.Width-0.7*1.15*485*1.05) > 0.01 {
		t.Errorf("choice = %+v", choice)
	}
	if !strings.Contains(choice.String(), "up to 485pt wide; in a column of 250pt they would shrink to as little as 49%") {
		t.Errorf("reason = %q", choice)
	}
	page := choice.Apply(ctx.Page)
	if page.Columns != 1 || math.Abs(page.Left-105.03) > 0.01 || page.Right != page.Left || page.TwoSided || page.WideHeads != "" || math.Abs(page.ColumnWidthPt()-409.94) > 0.01 {
		t.Errorf("page = %+v", page)
	}
	// The line stops at 45 ems however wide the display with its number is, and has 40 ems at least.
	if numbered, _ := Choose(displayCtx(line(1, 60, 540), "(1.2.3)a", "")); numbered.Width != 450 {
		t.Errorf("width = %v, want 450", numbered.Width)
	}
	if narrow, _ := Choose(displayCtx(line(1, 60, 410), "", "")); narrow.Width != 400 {
		t.Errorf("width = %v, want 400", narrow.Width)
	}
}
