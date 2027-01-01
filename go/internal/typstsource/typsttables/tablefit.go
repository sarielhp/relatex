package typsttables

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// tableFit is a table wider than the room it has (tableRoom) fitted to it, as LaTeX
// fitted it with \resizebox{\linewidth}: its columns keep the proportions the
// model records (column_widths_sp) as fr tracks filling the width, and its
// text is set at the cells' recorded size scaled by the same factor, so a
// cell's words keep the room LaTeX gave them. At Typst's own size with auto
// columns such a table ran past both margins and overprinted (papers5/1289
// Table 2, papers4/1035 Table I). A grid with no recorded width is not fitted.
type tableFitResult struct {
	size   float64   // the fitted text size, in points
	scale  float64   // the factor the recorded table is scaled by
	widths []float64 // the recorded column widths, in points, per column
}

func tableFit(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int) *tableFitResult {
	widthSP := rubynum.Float(grid.Extra["width_sp"])
	widths := []float64{}
	if listed, ok := grid.Extra["column_widths_sp"].([]any); ok {
		for _, entry := range listed {
			widths = append(widths, geometry.SPToBP(rubynum.Float(entry)))
		}
		if widthSP == 0 {
			for _, entry := range listed {
				widthSP += rubynum.Float(entry)
			}
		}
	}
	if widthSP == 0 || columns == 0 {
		return nil
	}
	widthPt := geometry.SPToBP(widthSP)
	room, size := tableRoom(ctx, env), tableFontSize(cells)
	if ctx.Page.Note != "" && size == 0 {
		// A table of formulas in the narrower column of a paper LaTeX set in two (decision 211): Typst sets a formula
		// up to 5% wider than LaTeX, and no line of it breaks (papers5/1407 Table VIII).
		room /= pagesetup.FormulaSpread
		native, _ := nativeTextSP(grid)
		size = geometry.SPToBP(float64(native))
	}
	if widthPt <= room {
		return nil
	}
	if len(widths) != columns {
		widths = make([]float64, columns)
		for index := range widths {
			widths[index] = widthPt / float64(columns)
		}
	}
	scale := room / widthPt
	if env.TableRoomPt > 0 {
		scale /= pagesetup.FormulaSpread // no cell of tables fitted together breaks its line, nor does a formula wider in Typst
	}
	if size == 0 {
		size = 11
	}
	size = text.RubyRound(size * scale)
	return &tableFitResult{size: size, scale: scale, widths: widths}
}

// tableRoom is the width a top-level table may take: the text's, and for one in a float of one column of a two-column
// page the column's. A table LaTeX shrank to its column ran at its own size into the gutter (papers3/0719 Table 6).
func tableRoom(ctx *core.Ctx, env core.Env) float64 {
	if env.TableRoomPt > 0 {
		return env.TableRoomPt
	}
	if ctx.Page.Columns > 1 && env.FloatDepth > 0 && !env.Wide {
		return ctx.MiniContainerWidth(env)
	}
	return ctx.TextWidthPt()
}

// tableFontSize is a grid's cells' commonest recorded text size, in points.
func tableFontSize(cells []*paperdoc.Cell) float64 {
	counts := map[int64]int{}
	for _, cell := range cells {
		for _, span := range cell.Content {
			if span.Type == "text" && span.Style != nil && span.Style.SizeSP != nil {
				counts[*span.Style.SizeSP]++
			}
		}
	}
	best, bestCount := int64(0), 0
	sizes := make([]int64, 0, len(counts))
	for size := range counts {
		sizes = append(sizes, size)
	}
	slices.Sort(sizes)
	for _, size := range sizes {
		if counts[size] > bestCount {
			best, bestCount = size, counts[size]
		}
	}
	if best == 0 {
		return 0
	}
	return geometry.SPToBP(float64(best))
}

// wrap sets a fitted table at its size, in a block of its own: the set rule
// reaches the table's cells and nothing after it.
func (fit *tableFitResult) wrap(table string) string {
	if fit == nil {
		return table
	}
	// The semicolon ends the set rule: a newline would not survive the inline
	// joining that squashes a table's lines into one.
	return "#block[#set text(size: " + text.FormatPoints(fit.size) + "); " + table + "]"
}

// columnsArg is the fitted columns argument over a ruled body's inserted
// tracks: the recorded widths as fr, an inserted column at its recorded gap.
func (fit *tableFitResult) columnsArg(body *tableBody) string {
	parts := []string{}
	for column, width := range fit.widths {
		if body != nil {
			if gap, ok := body.vFake[column]; ok {
				parts = append(parts, text.FormatPoints(gap))
			}
		}
		parts = append(parts, strings.TrimSuffix(text.FormatPoints(width), "pt")+"fr")
	}
	if body != nil {
		if gap, ok := body.vFake[len(fit.widths)]; ok {
			parts = append(parts, text.FormatPoints(gap))
		}
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// wholeTableMode is how a top-level table is set: breakable as LaTeX broke
// it, or whole on one page (unscaled or scaled to the space the layout has).
type wholeTableMode int

const (
	tableMayBreak wholeTableMode = iota
	tableSetWhole
	tableSetWholeScaled
)

// wholeTablePlan is the whole-table decision for one grid, made before the
// table is rendered so the renderer knows whether headers may repeat and
// whether rule strokes need compensating for the whole-table scale.
type wholeTablePlan struct {
	mode   wholeTableMode
	anchor string
	limit  float64
}

// wholeTablePlanFor decides whether a top-level grid is set whole on one page:
// a table that fits a page never splits (a LaTeX tabular does not either):
// Typst repeats a split table's edge rules on every fragment, and the copies
// are read back as rules. Only a table too tall for a page breaks. A page
// break inside a table under a float spanning the columns trips Typst 0.15.1's
// PDF tag builder ("parent group", papers5/1210), so such a table is set whole.
// It is scaled, uniformly, only when its recorded height (LaTeX's) is taller
// than the page space the layout offers it under its float's caption and
// footnotes (wholeTableReserve), and the scale is reported (typst.table_scaled,
// tableScaleReport, which reads the same recorded height). A table LaTeX fit
// keeps its natural size even when Typst sets it taller: shrinking it shrank
// its text, strokes and gaps, which LaTeX never does (W1, case
// 20261215-table-vscale). A breakable table outside any float is not such a
// table and breaks as LaTeX broke it.
func wholeTablePlanFor(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid) wholeTablePlan {
	plan := wholeTablePlan{mode: tableMayBreak}
	if env.TableDepth != 1 {
		return plan
	}
	if !TableBreakable(grid) {
		plan.mode = tableSetWhole
		return plan
	}
	// A breakable table outside any float (a longtable, a tall tabular LaTeX broke
	// across pages) breaks as LaTeX broke it unless a parent float stands within
	// a page's worth of recorded float height of its own block (parentNeighbours):
	// however far the float stands elsewhere in the document is not enough.
	anchor, limit, ok := wholeTableApplies(ctx, env, grid)
	if !ok {
		return plan
	}
	plan.anchor, plan.limit = anchor, limit
	if TableModelHeight(grid) <= limit {
		plan.mode = tableSetWhole
		return plan
	}
	plan.mode = tableSetWholeScaled
	return plan
}

// wrap embeds the rendered table in its whole-table wrapper, or returns it
// unchanged when it may break. A scaled whole table carries the rule-scale
// compensation in each branch: its strokes are emitted multiplied by
// relatex-rule-scale (1 while measured, 1/f in the scaled copy) so a stroke
// keeps its visual thickness after the uniform scale shrinks it by f.
// Both copies have the width of the text: measured without one, columns that are shares of the width have none, every
// letter is a line and the table is scaled to a black bar (papers5/1480 Table III).
func (plan wholeTablePlan) wrap(ctx *core.Ctx, env core.Env, rendered string) string {
	switch plan.mode {
	case tableSetWhole:
		return "#block(breakable: false)[" + rendered + "]"
	case tableSetWholeScaled:
		room, open, end := "size.height - "+text.FormatPoints(ctx.Floats.WholeTableReserveFor(plan.anchor, env)), "", ""
		if ctx.Page.Columns > 1 {
			// ltd-float gives a float of a two-column page a whole page to scale it in, whatever is left where it stands.
			room = text.FormatPoints(plan.limit)
		}
		if env.TableFloat == nil && ctx.Page.Columns > 1 {
			// The column of a table in the text may be one that a float across the columns shortened: the table takes
			// the room of a whole column, and ltd-float moves it on to one (papers4/1117 Table B2).
			open, end = "#ltd-float("+text.FormatPoints(textBlockHeight(ctx))+", placement: none)[", "]"
		}
		return open + "#block(breakable: false)[#layout(size => { let m = measure(block(width: size.width, [#let relatex-rule-scale = 1; " + rendered +
			"])); let lim = " + room +
			"; if m.height > lim { let f = lim / m.height; align(center, scale(x: f * 100%, y: f * 100%, reflow: true, block(width: size.width, [#let relatex-rule-scale = 1 / f; " +
			rendered + "]))) } else { [#let relatex-rule-scale = 1; " + rendered + "] } })]" + end
	default:
		return ""
	}
}

// wholeTableApplies reports whether a top-level grid is set whole on one page:
// a table whose rows do not pass the page-fit threshold, or a breakable table
// inside a parent float with page space reserved. It returns the float anchor
// and the page's height limit for the whole-table fit.
func wholeTableApplies(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid) (anchor string, limit float64, ok bool) {
	if env.TableDepth != 1 {
		return "", 0, false
	}
	if !TableBreakable(grid) {
		return "", 0, true
	}
	in := ""
	if env.TableFloat != nil {
		in = env.TableFloat.ID
	} else {
		anchor = GridAnchor(ctx, grid)
	}
	limit = TableScaleLimitFor(ctx, env, anchor)
	if !ctx.Floats.ParentFloatedIn(in, anchor, env) || limit <= 0 {
		return anchor, limit, false
	}
	return anchor, limit, true
}

// TableScaleLimit is the height a whole table may take on its page: the layout's height under the
// caption and footnotes its float keeps (0 when the page setup records no height).
func TableScaleLimit(ctx *core.Ctx, env core.Env) float64 {
	return TableScaleLimitFor(ctx, env, "")
}

// TableScaleLimitFor is TableScaleLimit for a top-level table in the block anchor.
func TableScaleLimitFor(ctx *core.Ctx, env core.Env, anchor string) float64 {
	page := ctx.Page
	if page.Height-page.Top-page.Bottom <= 0 {
		return 0
	}
	return page.Height - page.Top - page.Bottom - ctx.Floats.WholeTableReserveFor(anchor, env)
}

// TableBreakable is the page-fit threshold on one grid: a table the model
// records as several native fragments (it crossed a page or column break in
// the source) may split; otherwise a table whose summed row heights (height
// plus depth of each row's tallest cell) pass half the default page's text
// height may split like a longtable, and a grid whose heights the model does
// not record keeps that freedom. Whatever fits a page stays whole (the caller
// wraps it unbreakable, as a LaTeX tabular never splits), and a breakable
// table draws its horizontal rules as cell bottom strokes on inserted-edge
// dummy rows so Typst prints each rule once wherever the split lands (see
// typstTableBody). The threshold stays at half a page of model height because
// a table printed in Typst runs much taller than its model height (nested
// cell tables, wider insets). Row count alone never makes a table breakable: a
// many-rowed but short table (288pt over 32 rows) fits a page whole in LaTeX,
// and splitting it in Typst only loses its rules at the break.
func TableBreakable(grid *paperdoc.Grid) bool {
	if nativeFragmentCount(grid) > 1 {
		return true
	}
	total := TableModelHeight(grid)
	return total == 0 || total > defaultBreakableHeightPT()
}

// nativeFragmentCount is how many native table fragments the grid records.
func nativeFragmentCount(grid *paperdoc.Grid) int {
	if grid == nil || grid.Extra == nil {
		return 0
	}
	switch fragments := grid.Extra["native_fragments"].(type) {
	case []any:
		return len(fragments)
	case []map[string]any:
		return len(fragments)
	}
	return 0
}

// defaultBreakableHeightPT is half the default page's text block height: the
// model-height threshold past which a table is expected to run over one page
// in Typst.
func defaultBreakableHeightPT() float64 {
	page := pagesetup.DerivePageSetup(nil, pagesetup.LayoutData{})
	textHeight := page.Height - page.Top - page.Bottom
	if textHeight <= 0 {
		return 0
	}
	return textHeight / 2
}

// TableModelHeight is a grid's summed row heights (height plus depth of each
// row's tallest cell).
func TableModelHeight(grid *paperdoc.Grid) float64 {
	rows := map[int]float64{}
	for _, cell := range grid.Cells {
		row := ReqInt(cell.Row, "row")
		height := spPoints(cell.Extra["height_sp"]) + spPoints(cell.Extra["depth_sp"])
		rows[row] = max(rows[row], height)
	}
	total := 0.0
	for _, height := range rows {
		total += height
	}
	return total
}

// GridAnchor is the block holding a grid span (the same span object), "" when no block holds it.
func GridAnchor(ctx *core.Ctx, grid *paperdoc.Grid) string {
	for _, id := range ctx.SortedIDs() {
		for _, span := range ctx.Doc.Nodes[id].Content {
			if span != nil && span.Grid == grid {
				return id
			}
		}
	}
	return ""
}
