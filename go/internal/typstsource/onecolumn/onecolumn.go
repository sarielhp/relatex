// Package onecolumn sets a two-column paper in one column where a column cannot hold its displays (decision 211).
//
// LaTeX can set a display across both columns (REVTeX's widetext, strip, a balanced \onecolumn part); Typst cannot in
// the flow of a two-column page, so the display is scaled to its column, down to 40% (papers6/0740).
package onecolumn

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

const (
	// LeastScale is the least a display may be scaled to and still be read: at 0.7 the letters of a 10pt formula are
	// 7pt, TeX's script size, and its scripts 5pt, the smallest size TeX itself sets in it (10/7/5).
	LeastScale = 0.7
	// readingEms is the line of the one column, in ems of the text: about 90 characters. The full width of a
	// two-column page is 110 to 120, too long to find the next line; LaTeX's article sets 33 to 35 ems.
	readingEms = 40.0
	// longestEms is the line a very wide display may stretch the column to: about 100 characters.
	longestEms = 45.0
	// glyphEms is about the width of the last glyph of a display, whose origin alone is recorded, and of each
	// character of an equation number.
	glyphEms = 0.5
	// widthSlack is how far past the estimate (pagesetup.FormulaSpread) the formulas of the papers this rule was made
	// on (decision 211) go; the one column allows for it.
	widthSlack = 1.15
	// sameBaseline is how far apart, in points, the recorded baselines of one line's glyphs may be.
	sameBaseline = 0.5
)

// Choice is why a paper LaTeX set in two columns is set in one, all lengths in points.
type Choice struct {
	Displays int     // the displays a column would shrink past LeastScale
	Widest   float64 // the width LaTeX printed the widest of them at
	Needed   float64 // the most room Typst needs for one of them, with its number
	Column   float64 // a column's width in LaTeX's layout
	Width    float64 // the width of the one column
}

// Scale is what the display that needs the most room would be scaled to in one of the two columns.
func (c Choice) Scale() float64 { return c.Column / c.Needed }

// String is the reason as the export's report and main.typ give it.
func (c Choice) String() string {
	return fmt.Sprintf("LaTeX set %d display(s) of this two-column paper across both columns, up to %.0fpt wide; "+
		"in a column of %.0fpt they would shrink to as little as %.0f%%, so the paper is set in one column of %.0fpt",
		c.Displays, c.Widest, c.Column, 100*c.Scale(), c.Width)
}

// Choose is the choice of one column for the document, false when it has one already or its columns hold its displays.
// A float across the columns, the abstract and the last part of a paper that its author set in one column (FindTail)
// have the page's width in Typst too: their displays do not count.
func Choose(ctx *core.Ctx) (Choice, bool) {
	page := ctx.Page
	if page.Columns != 2 || page.Printed == nil {
		return Choice{}, false
	}
	choice := Choice{Column: page.ColumnWidthPt()}
	for _, id := range ctx.SortedIDs() {
		node := ctx.Doc.Nodes[id]
		if node == nil || node.Type != "display_math" {
			continue
		}
		width, number := printedWidth(ctx, node)
		needed := float64(pagesetup.FormulaSpread * width)
		if number > 0 {
			// Typst centres the formula between its number and as much room on the other side, an em off each.
			needed += float64(page.TextSize * (2 + float64(2*glyphEms*float64(number))))
		}
		if width == 0 || float64(LeastScale*needed) <= choice.Column || acrossInTypst(ctx, id) || inTail(ctx, id) {
			continue
		}
		choice.Displays++
		choice.Widest, choice.Needed = max(choice.Widest, width), max(choice.Needed, needed)
	}
	if choice.Displays == 0 {
		return Choice{}, false
	}
	// The widest display stays readable in the one column too.
	width := min(float64(LeastScale*widthSlack*choice.Needed), float64(longestEms*page.TextSize))
	choice.Width = min(max(width, float64(readingEms*page.TextSize)), page.TextWidthPt())
	return choice, true
}

// Apply is the page in one column of the choice's width, centred on the page. What was read from the two columns to
// tell a float of one from a float across both (its caption's place) goes with them: every float has the one column.
func (c Choice) Apply(page pagesetup.PageSetup) pagesetup.PageSetup {
	side := text.RubyRound((page.Width - c.Width) / 2)
	page.Left, page.Right, page.TwoSided = side, side, false
	return page.InOneColumn()
}

// printedWidth is the width a display that LaTeX set across both columns was printed at without its equation number,
// which stands at the margin whatever the formula's width, 0 for any other display, and the
// length of its equation number, 0 for none. A display that breaks at the foot of a column goes on at the head of the
// next: it has glyphs in both columns of a page, but none between them.
func printedWidth(ctx *core.Ctx, node *paperdoc.Node) (widest float64, number int) {
	pages := map[int][]float64{}
	for _, span := range node.Content {
		if span == nil || span.Type != "math" || span.Node == nil {
			continue
		}
		numbers := rowNumbers(ctx, *span.Node)
		for _, glyph := range withoutNumbers(ctx.Page.Printed.Glyphs(*span.Node), numbers) {
			pages[glyph.Page] = append(pages[glyph.Page], glyph.X)
		}
		for _, printed := range numbers {
			number = max(number, len([]rune(printed)))
		}
	}
	for page, places := range pages {
		slices.Sort(places)
		if crossesGutter(ctx.Page, page, places) {
			widest = max(widest, places[len(places)-1]-places[0]+float64(glyphEms*ctx.Page.TextSize))
		}
	}
	return widest, number
}

// rowNumbers is the printed equation numbers of a formula's rows ("(12)").
func rowNumbers(ctx *core.Ctx, formula string) []string {
	numbers := []string{}
	node := ctx.Doc.Nodes[formula]
	if node == nil {
		return numbers
	}
	for _, id := range node.Children {
		if row := ctx.Doc.Nodes[id]; row != nil && row.HasTag && row.Tag != nil && *row.Tag != "" {
			numbers = append(numbers, *row.Tag)
		}
	}
	return numbers
}

// withoutNumbers is the glyphs that print no equation number: a run of glyphs on one baseline that spells one is it.
func withoutNumbers(glyphs []pagesetup.Glyph, numbers []string) []pagesetup.Glyph {
	rest := []pagesetup.Glyph{}
	for at := 0; at < len(glyphs); at++ {
		if length := numberAt(glyphs[at:], numbers); length > 0 {
			at += length - 1
			continue
		}
		rest = append(rest, glyphs[at])
	}
	return rest
}

// numberAt is how many glyphs at the head of the list spell one of the numbers, 0 for none.
func numberAt(glyphs []pagesetup.Glyph, numbers []string) int {
	for _, number := range numbers {
		unspelled := number
		for index, glyph := range glyphs {
			if glyph.Page != glyphs[0].Page || math.Abs(glyph.Y-glyphs[0].Y) > sameBaseline {
				break
			}
			rest, spells := strings.CutPrefix(unspelled, glyph.Text)
			if !spells {
				break
			}
			unspelled = rest
			if unspelled == "" {
				return index + 1
			}
		}
	}
	return 0
}

// crossesGutter reports sorted glyph places on a page that go on from the left column into the right one: one stands
// in the gutter, or the two next to it are closer than the gutter is wide.
func crossesGutter(page pagesetup.PageSetup, number int, places []float64) bool {
	left := page.Left
	if page.TwoSided && number%2 == 0 {
		left = page.Right
	}
	low := left + page.ColumnWidthPt()
	high := low + page.Gutter
	after, _ := slices.BinarySearch(places, low)
	if after == 0 || after == len(places) {
		return false
	}
	return places[after] < high || places[after]-places[after-1] < page.Gutter
}

// acrossInTypst reports a display that has the page's width in Typst's two columns too: one in the abstract or in a
// float. The blocks before the first section are no sign of it: a letter without sections is all of them.
func acrossInTypst(ctx *core.Ctx, id string) bool {
	for ok := true; ok; id, ok = ctx.Parents.ID(id) {
		node := ctx.Doc.Nodes[id]
		if node != nil && (node.Type == "figure_float" || node.Type == "table_float") {
			return true
		}
		if slices.Contains(ctx.Front.AbstractBlocks(), id) {
			return true
		}
	}
	return false
}
