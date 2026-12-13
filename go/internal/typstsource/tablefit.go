package typstsource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
)

// tableFit is a table wider than the Typst text width fitted to it, as LaTeX
// fitted it with \resizebox{\linewidth}: its columns keep the proportions the
// model records (column_widths_sp) as fr tracks filling the width, and its
// text is set at the cells' recorded size scaled by the same factor, so a
// cell's words keep the room LaTeX gave them. At Typst's own size with auto
// columns such a table ran past both margins and overprinted (papers5/1289
// Table 2, papers4/1035 Table I). A grid with no recorded width is not fitted.
type tableFit struct {
	size   float64   // the fitted text size, in points
	widths []float64 // the recorded column widths, in points, per column
}

func (e *exporter) tableFit(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int) *tableFit {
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
	if widthPt <= e.textWidthPtValue() {
		return nil
	}
	if len(widths) != columns {
		widths = make([]float64, columns)
		for index := range widths {
			widths[index] = widthPt / float64(columns)
		}
	}
	scale := e.textWidthPtValue() / widthPt
	size := tableFontSize(cells)
	if size == 0 {
		size = 11
	}
	size = rubyRound(size * scale)
	return &tableFit{size: size, widths: widths}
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
func (fit *tableFit) wrap(table string) string {
	if fit == nil {
		return table
	}
	// The semicolon ends the set rule: a newline would not survive the inline
	// joining that squashes a table's lines into one.
	return "#block[#set text(size: " + formatPoints(fit.size) + "); " + table + "]"
}

// columnsArg is the fitted columns argument over a ruled body's inserted
// tracks: the recorded widths as fr, an inserted column at its recorded gap.
func (fit *tableFit) columnsArg(body *tableBody) string {
	parts := []string{}
	for column, width := range fit.widths {
		if body != nil {
			if gap, ok := body.vFake[column]; ok {
				parts = append(parts, formatPoints(gap))
			}
		}
		parts = append(parts, strings.TrimSuffix(formatPoints(width), "pt")+"fr")
	}
	if body != nil {
		if gap, ok := body.vFake[len(fit.widths)]; ok {
			parts = append(parts, formatPoints(gap))
		}
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// wholeTable: a table set whole on one page, "" when it may break. A table that
// fits a page never splits (a LaTeX tabular does not either): Typst repeats a
// split table's edge rules on every fragment, and the copies are read back as
// rules. Only a table too tall for a page breaks. A page break inside a table
// under a float spanning the columns trips Typst 0.15.1's PDF tag builder
// ("parent group", papers5/1210), so such a table is set whole; it is scaled,
// uniformly, only when it is taller than the page space the layout offers it
// under its float's caption and footnotes (wholeTableReserve), and the scale
// is reported (typst.table_scaled, tableScaleReport). A breakable table
// outside any float is not such a table and breaks as LaTeX broke it. A table
// that fits at its natural height keeps that height.
func (e *exporter) wholeTable(grid *paperdoc.Grid, rendered string) string {
	if e.tableDepth != 1 {
		return ""
	}
	if !tableBreakable(grid) {
		return "#block(breakable: false)[" + rendered + "]"
	}
	// A breakable table outside any float (a longtable, a tall tabular LaTeX broke
	// across pages) breaks as LaTeX broke it unless a parent float stands within
	// a page's worth of recorded float height of its own block (parentNeighbours):
	// however far the float stands elsewhere in the document is not enough.
	in, anchor := "", ""
	if e.tableFloat != nil {
		in = e.tableFloat.ID
	} else {
		anchor = e.gridAnchor(grid)
	}
	if !e.parentFloatedIn(in, anchor) || e.tableScaleLimitFor(anchor) <= 0 {
		return ""
	}
	return "#block(breakable: false)[#layout(size => { let m = measure([" + rendered + "]); let lim = size.height - " +
		formatPoints(e.wholeTableReserveFor(anchor)) + "; if m.height > lim { let f = lim / m.height; scale(x: f * 100%, y: f * 100%, reflow: true, [" +
		rendered + "]) } else { [" + rendered + "] } })]"
}

// tableScaleLimit: the height a whole table may take on its page: the layout's height under the
// caption and footnotes its float keeps (0 when the page setup records no height).
func (e *exporter) tableScaleLimit() float64 {
	return e.tableScaleLimitFor("")
}

// tableScaleLimitFor: tableScaleLimit for a top-level table in the block anchor.
func (e *exporter) tableScaleLimitFor(anchor string) float64 {
	if e.page.height-e.page.top-e.page.bottom <= 0 {
		return 0
	}
	return e.page.height - e.page.top - e.page.bottom - e.wholeTableReserveFor(anchor)
}
