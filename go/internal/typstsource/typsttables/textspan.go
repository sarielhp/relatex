package typsttables

import (
	"slices"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// textSpan is where a table that stands in the text of a two-column page is set. LaTeX sets a table wider than its
// column after \onecolumn or in a page-wide box; set in one column, its cells printed over one another
// (papers2/0351 Table 1, papers2/0372 Table 4) or it was shrunk to be unreadable (papers4/1117 Table B2).
type textSpan int

const (
	spanColumn  textSpan = iota // the column (or a page of one column) holds it
	spanColumns                 // whole, across the columns
	spanPages                   // on pages of one column of its own, over which it breaks
)

// textSpanFor decides it for one grid by its recorded width: past the gutter's middle no column of LaTeX's held the
// table. A table that LaTeX broke, or too tall for a page, takes pages of its own.
func textSpanFor(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid) textSpan {
	inText := env.TableDepth == 1 && env.FloatDepth == 0 && env.NoteDepth == 0 && !env.PageFloat && env.TableFloat == nil
	if !inText || ctx.Page.Columns < 2 || !ctx.Scope.TopLevel() {
		return spanColumn
	}
	if recordedWidthPt(grid) <= ctx.Page.ColumnWidthPt()+float64(ctx.Page.Gutter/2) || beforeSections(ctx, grid) {
		return spanColumn
	}
	if nativeFragmentCount(grid) > 1 || TableModelHeight(grid) > textBlockHeight(ctx) {
		return spanPages
	}
	return spanColumns
}

// beforeSections reports whether the grid stands before the document's first section: the authors under an untyped
// title, which would float over that title (papers5/1364).
func beforeSections(ctx *core.Ctx, grid *paperdoc.Grid) bool {
	if ctx.Doc.Document == nil || ctx.Doc.Nodes[ctx.Doc.Document.Root] == nil {
		return false
	}
	found := false
	for _, id := range ctx.Doc.Nodes[ctx.Doc.Document.Root].Children {
		child := ctx.Doc.Nodes[id]
		if child == nil {
			continue
		}
		if child.Type == "section" {
			return found
		}
		found = found || slices.ContainsFunc(child.Content, func(span *paperdoc.Span) bool { return span != nil && span.Grid == grid })
	}
	return false
}

// recordedWidthPt is the width LaTeX set the grid at, in points, 0 when the model has none.
func recordedWidthPt(grid *paperdoc.Grid) float64 {
	return geometry.SPToBP(rubynum.Float(grid.Extra["width_sp"]))
}

// textBlockHeight is the height of the page's text, 0 or less when the page is not measured.
func textBlockHeight(ctx *core.Ctx) float64 { return ctx.Page.Height - ctx.Page.Top - ctx.Page.Bottom }

// wrap sets the rendered table in its span, in the middle as LaTeX's long tables and floats are: at its recorded width
// where its columns are shares of the width (tableColumns).
func (span textSpan) wrap(ctx *core.Ctx, rendered string, width float64, shares bool) string {
	if span != spanColumn {
		if shares && width < ctx.TextWidthPt() {
			rendered = "#block(width: " + text.FormatPoints(width) + ")[" + rendered + "]"
		}
		rendered = "#align(center)[" + rendered + "]"
	}
	switch {
	case span == spanPages:
		return "#page(columns: 1)[" + rendered + "]"
	case span == spanColumns && textBlockHeight(ctx) > 0:
		return "#ltd-float(" + text.FormatPoints(textBlockHeight(ctx)) + ", placement: auto, scope: \"parent\")[" + rendered + "]"
	}
	return rendered
}
