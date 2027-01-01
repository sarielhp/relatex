package typsttables

import (
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// recordedWidthsArg is the Typst columns argument at the proportions the
// model records for a wrapping grid: a p/m/b, X or tabularx column, or a cell
// the model marks as wrapping. Auto columns size to their longest unwrapped
// line (or shrink together past the text width), so such a column wraps where
// its content, not where LaTeX put the break, and the table gains rows and
// pages. The recorded widths (column_widths_sp, or the cells' width_sp) are
// the widths LaTeX laid the table out at, padding included; printing them as
// proportional fr tracks (summing to the recorded table width) gives each
// column the same share of the Typst text width that LaTeX gave it of its
// own, so a p{8em} column stays wider than a p{3em} one and an X column
// weighted \hsize=1.2 stays wider than its neighbour. A grid with no wrapping
// column keeps the auto columns its natural widths already match, and a grid
// wider than the text width keeps tableFit's proportional fit with its
// scaled text (the caller checks fit first). The empty string means: keep
// the caller's columns.
func recordedWidthsArg(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int, body *tableBody) string {
	widths, ok := recordedColumnWidths(grid, cells, columns)
	if !ok {
		return ""
	}
	if !tableWraps(grid, cells) {
		return ""
	}
	parts := []string{}
	for column, width := range widths {
		if body != nil {
			if gap, present := body.vFake[column]; present {
				parts = append(parts, text.FormatPoints(gap))
			}
		}
		parts = append(parts, strings.TrimSuffix(text.FormatPoints(width), "pt")+"fr")
	}
	if body != nil {
		if gap, present := body.vFake[len(widths)]; present {
			parts = append(parts, text.FormatPoints(gap))
		}
	}
	return "(" + strings.Join(parts, ", ") + ",)"
}

// blankColumnsArg is the columns argument of a table with a column that prints nothing, the space between two parts of
// its head: that column at its recorded width, every other as wide as its content. As wide as its content it was gone,
// and the rules under the parts ran into one another (papers6/0618 Table 1). Empty when the table has no such column.
func blankColumnsArg(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int, body *tableBody) string {
	widths, ok := recordedColumnWidths(grid, cells, columns)
	if !ok {
		return ""
	}
	filled := make([]bool, columns)
	for _, cell := range cells {
		column := ReqInt(cell.Column, "column")
		if ReqInt(cell.Colspan, "colspan") == 1 && column >= 0 && column < columns && (cellHasContent(cell) || len(cell.Children) > 0) {
			filled[column] = true
		}
	}
	if !slices.Contains(filled, false) {
		return ""
	}
	parts := []string{}
	for column := range columns + 1 {
		if body != nil {
			if gap, present := body.vFake[column]; present {
				parts = append(parts, text.FormatPoints(gap))
			}
		}
		switch {
		case column == columns:
		case filled[column]:
			parts = append(parts, "auto")
		default:
			parts = append(parts, text.FormatPoints(widths[column]))
		}
	}
	return "(" + strings.Join(parts, ", ") + ",)"
}

// recordedTextSize is the text size a wrapping grid's cells record, in
// points, for the block that sets it (as tableFit does for a fitted table):
// at Typst's default size a column of the recorded share wraps a long cell
// into more lines than LaTeX did, at the recorded size it wraps where
// LaTeX's column did. Zero when the grid records no size or its widths do
// not apply (recordedWidthsArg then keeps the caller's columns, and the
// caller prints no block).
func recordedTextSize(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int) float64 {
	if _, ok := recordedColumnWidths(grid, cells, columns); !ok {
		return 0
	}
	if !tableWraps(grid, cells) {
		return 0
	}
	return tableFontSize(cells)
}

// recordedColumnWidths is a grid's recorded column widths in points (bp, the
// unit Typst lengths are in): its column_widths_sp when they name every
// column, else the median width_sp of each column's single-column cells. The
// widths must sum to the grid's recorded width where it records one: a list
// that does not is some other measure (content widths, say) and printing it
// would set the table at the wrong total.
func recordedColumnWidths(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int) ([]float64, bool) {
	if columns <= 0 {
		return nil, false
	}
	if widths, ok := listedColumnWidths(grid, columns); ok {
		return widths, sumsToGridWidth(grid, widths)
	}
	widths, ok := cellColumnWidths(cells, columns)
	if !ok {
		return nil, false
	}
	return widths, sumsToGridWidth(grid, widths)
}

func listedColumnWidths(grid *paperdoc.Grid, columns int) ([]float64, bool) {
	listed, ok := grid.Extra["column_widths_sp"].([]any)
	if !ok || len(listed) != columns {
		return nil, false
	}
	widths := make([]float64, columns)
	for index, entry := range listed {
		widths[index] = geometry.SPToBP(rubynum.Float(entry))
		if widths[index] < 1 {
			return nil, false
		}
	}
	return widths, true
}

func cellColumnWidths(cells []*paperdoc.Cell, columns int) ([]float64, bool) {
	byColumn := make([][]float64, columns)
	for _, cell := range cells {
		if ReqInt(cell.Colspan, "colspan") != 1 {
			continue
		}
		column := ReqInt(cell.Column, "column")
		if column < 0 || column >= columns {
			continue
		}
		if width := geometry.SPToBP(rubynum.Float(cell.Extra["width_sp"])); width >= 1 {
			byColumn[column] = append(byColumn[column], width)
		}
	}
	widths := make([]float64, columns)
	for column, values := range byColumn {
		if len(values) == 0 {
			return nil, false
		}
		slices.Sort(values)
		widths[column] = values[len(values)/2]
	}
	return widths, true
}

// sumsToGridWidth reports whether widths total the grid's recorded width
// (within rounding): no recorded width, nothing to disagree with.
func sumsToGridWidth(grid *paperdoc.Grid, widths []float64) bool {
	recorded := geometry.SPToBP(rubynum.Float(grid.Extra["width_sp"]))
	if recorded <= 0 {
		return true
	}
	total := 0.0
	for _, width := range widths {
		total += width
	}
	tolerance := max(0.02*recorded, 1)
	return total >= recorded-tolerance && total <= recorded+tolerance
}

// tableWraps reports whether a grid has a wrapping column: a cell the model
// marks wrap (a p/m/b or X column's cell, whatever text it holds), or a
// wrapping column type in the preamble the model records (p{...}, X, ...).
// Where the preamble has none, a cell that holds only formulas does not count in
// a table LaTeX printed past its own width: the label of a \rdelim stands out of
// its narrow column there, and a table stretched to the text took the label off
// the page (slides/0018).
func tableWraps(grid *paperdoc.Grid, cells []*paperdoc.Cell) bool {
	preamble, _ := grid.Extra["native_preamble"].(string)
	if preambleWraps(preamble) {
		return true
	}
	outside := printsPastWidth(grid)
	return slices.ContainsFunc(cells, func(cell *paperdoc.Cell) bool {
		wrapping, _ := cell.Extra["wrap"].(bool)
		return wrapping && !(outside && onlyFormulas(cell))
	})
}

// onlyFormulas reports whether a cell holds formulas and nothing else.
func onlyFormulas(cell *paperdoc.Cell) bool {
	return len(cell.Content) > 0 && len(cell.Children) == 0 &&
		!slices.ContainsFunc(cell.Content, func(span *paperdoc.Span) bool { return span.Type != "math" })
}

// printsPastWidth reports whether the glyphs LaTeX printed for the grid on one page take more than its recorded width.
func printsPastWidth(grid *paperdoc.Grid) bool {
	width := rubynum.Float(grid.Extra["width_sp"])
	fragments, _ := grid.Extra["native_fragments"].([]any)
	return width > 0 && slices.ContainsFunc(fragments, func(raw any) bool {
		fragment, _ := raw.(map[string]any)
		glyphs, _ := fragment["glyphs"].([]any)
		left, right := math.Inf(1), math.Inf(-1)
		for _, item := range glyphs {
			glyph, _ := item.(map[string]any)
			baseline, _ := glyph["baseline_sp"].([]any)
			if len(baseline) == 0 {
				continue
			}
			at := rubynum.Float(baseline[0])
			left, right = min(left, at), max(right, at+rubynum.Float(glyph["width_sp"]))
		}
		return right-left > width
	})
}

// preambleWraps reports whether a recorded tabular preamble names a wrapping
// column type: a paragraph column (p, m, b, w, or their customary capitals
// P, W, with a width argument) or a proportional X or Y column. Declarations
// (>{...}, @{...}) and commands are set aside first, so a p inside a command
// name or a declaration does not count; a repeat count (*{n}) drops away and
// the spec it repeats is what remains to be read.
func preambleWraps(preamble string) bool {
	cleaned := stripPreambleDecor(preamble)
	runes := []rune(cleaned)
	for index, r := range runes {
		if r == 'X' || r == 'Y' {
			return true
		}
		if isParagraphColumn(r) && bracedAfter(runes, index) {
			return true
		}
	}
	return false
}

func isParagraphColumn(r rune) bool {
	switch r {
	case 'p', 'P', 'm', 'b', 'w', 'W':
		return true
	}
	return false
}

// bracedAfter reports whether the next non-space after index opens a group.
func bracedAfter(runes []rune, index int) bool {
	for next := index + 1; next < len(runes); next++ {
		if runes[next] != ' ' && runes[next] != '\t' {
			return runes[next] == '{'
		}
	}
	return false
}

// stripPreambleDecor drops a preamble's declarations, commands and repeat
// counts, keeping its column letters and braces.
func stripPreambleDecor(preamble string) string {
	runes := []rune(preamble)
	var cleaned strings.Builder
	for index := 0; index < len(runes); {
		switch {
		case runes[index] == '\\':
			index = skipPreambleCommand(runes, index)
		case (runes[index] == '>' || runes[index] == '@') && bracedAfter(runes, index):
			index = skipPreambleGroup(runes, index+1)
		case runes[index] == '*':
			index++
			if index = skipSpaces(runes, index); index < len(runes) && runes[index] == '{' {
				index = skipPreambleGroup(runes, index)
			}
		default:
			cleaned.WriteRune(runes[index])
			index++
		}
	}
	return cleaned.String()
}

func skipSpaces(runes []rune, index int) int {
	for index < len(runes) && (runes[index] == ' ' || runes[index] == '\t') {
		index++
	}
	return index
}

// skipPreambleCommand passes a backslash command at index (its letters, or
// the single non-letter it escapes), returning the index past it.
func skipPreambleCommand(runes []rune, index int) int {
	index++
	if index < len(runes) && isASCIILetter(runes[index]) {
		for index < len(runes) && isASCIILetter(runes[index]) {
			index++
		}
		return index
	}
	if index < len(runes) {
		return index + 1
	}
	return index
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// skipPreambleGroup passes the brace group opening at or after index (spaces
// first), returning the index past its closing brace, or the end of the text
// where the group never closes.
func skipPreambleGroup(runes []rune, index int) int {
	index = skipSpaces(runes, index)
	if index >= len(runes) || runes[index] != '{' {
		return index
	}
	depth := 0
	for index < len(runes) {
		switch runes[index] {
		case '\\':
			index = skipPreambleCommand(runes, index)
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return index + 1
			}
		}
		index++
	}
	return index
}

// typstBodyPt is the body size the Typst writer emits (Typst's default).
const typstBodyPt = 11.0

// recordedBodyPt is the commonest text size of the document's paragraph spans
// (outside grids), in points; zero where none records a size.
func recordedBodyPt(ctx *core.Ctx) float64 {
	if ctx.Doc.Document == nil {
		return 0
	}
	counts := map[int64]int{}
	for _, node := range ctx.Doc.Document.Nodes {
		for _, span := range node.Content {
			if span.Type == "text" && span.Style != nil && span.Style.SizeSP != nil {
				counts[*span.Style.SizeSP]++
			}
		}
	}
	best, bestCount := int64(0), 0
	for size, count := range counts {
		if count > bestCount || (count == bestCount && size < best) {
			best, bestCount = size, count
		}
	}
	if best == 0 {
		return 0
	}
	return geometry.SPToBP(float64(best))
}

// recordedBodySP is the size_sp the most characters of the document's
// paragraph spans (outside grids) are set in: the measure the writer's body
// size comes from (pagesetup.DocumentTextSize), so a table's share of it is its
// share of the size Typst sets. Counting spans let a short document's many
// small caption spans outvote its few long body paragraphs (case
// 20261216-wide-table: 6 caption spans at 8pt, 4 body spans at 10pt).
func recordedBodySP(ctx *core.Ctx) int64 {
	if ctx.Doc.Document == nil {
		return 0
	}
	counts := map[int64]int64{}
	for _, node := range ctx.Doc.Document.Nodes {
		if node != nil {
			addSpanRuneSizes(counts, node.Content)
		}
	}
	return pagesetup.ModalSizeSP(counts)
}

// addSpanRuneSizes counts a span list's text by Unicode code points at each
// recorded size, so multi-byte UTF-8 math and accented characters do not
// outvote their neighbours by byte length.
func addSpanRuneSizes(counts map[int64]int64, spans []*paperdoc.Span) {
	for _, span := range spans {
		if span == nil || span.Type != "text" || span.Style == nil || span.Style.SizeSP == nil || span.Text == nil {
			continue
		}
		counts[*span.Style.SizeSP] += int64(utf8.RuneCountInString(*span.Text))
	}
}

// cellTextSP is the size_sp the most characters of a grid's cells are set in, by
// the body's own measure, and the share of the cells' sized characters it holds:
// counting spans let an author row's many one-letter affiliation marks (8pt)
// outvote its names (12pt, papers6/0793).
func cellTextSP(cells []*paperdoc.Cell) (int64, float64) {
	counts := map[int64]int64{}
	for _, cell := range cells {
		addSpanRuneSizes(counts, cell.Content)
	}
	mode, total := pagesetup.ModalSizeSP(counts), int64(0)
	for _, count := range counts {
		total += count
	}
	if total == 0 {
		return 0, 0
	}
	return mode, float64(counts[mode]) / float64(total)
}

// nativeTextSP is cellTextSP by the glyphs LaTeX printed, formulas among them: the cells of a table of measured values
// ($63.00 \pm 5.85$) record no text to read a size from (papers5/1364 Table 2). The scripts of its formulas, smaller
// than their line, do not count against a size.
func nativeTextSP(grid *paperdoc.Grid) (int64, float64) {
	counts := map[int64]int64{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		glyphs, _ := fragment["glyphs"].([]any)
		for _, item := range glyphs {
			glyph, _ := item.(map[string]any)
			counts[int64(rubynum.Float(glyph["size_sp"]))]++
		}
	}
	mode, total := pagesetup.ModalSizeSP(counts), int64(0)
	for size, count := range counts {
		if size >= mode {
			total += count
		}
	}
	if total == 0 {
		return 0, 0
	}
	return mode, float64(counts[mode]) / float64(total)
}

// minUniformShare is the share of a grid's sized characters its commonest size
// must hold for the grid to be set at that size. Over the 14 items of the W7
// compare, all 59 data tables whose cells LaTeX set smaller than the body were
// in one size (share 1.0); the only mixed grids were author blocks, names and
// affiliations at two sizes (papers/0167 0.52, papers2/0349 0.72). Set at one
// size such a block prints its larger names small, so it keeps the body size.
const minUniformShare = 0.9

// reducedTableSize is the size a top-level grid with no recorded wrapping
// widths is set at when its cells record a size smaller than the body (a
// \footnotesize or \small tabular, IEEEtran's table environments): the cell
// size's share of the body, at the Typst body size. Set at the body size, its
// auto columns ran past the width LaTeX printed the table at (case
// 20261216-wide-table, papers6/0238 Table II: 8pt cells in a 10pt body).
// Zero when the cells or the body record no size, the cells are not smaller
// than the body, or no one size holds the cells (minUniformShare): such a
// table keeps the body size, as before.
func reducedTableSize(ctx *core.Ctx, grid *paperdoc.Grid, cells []*paperdoc.Cell) float64 {
	body := recordedBodySP(ctx)
	reduced := func(cell int64, share float64) bool { return cell > 0 && cell < body && share >= minUniformShare }
	cell, share := cellTextSP(cells)
	if !reduced(cell, share) {
		cell, share = nativeTextSP(grid)
	}
	if !reduced(cell, share) {
		return 0
	}
	typst := typstBodyPt
	if ctx.Page.TextSize > 0 {
		typst = ctx.Page.TextSize
	}
	return text.RubyRound(float64(cell) / float64(body) * typst)
}

// scaledTableSize is a recorded table text size relative to the recorded body
// size, applied to the Typst body size: a 12pt paper's 10.95pt table is
// 0.91 of its body, so 10pt at Typst's 11pt body, never larger than the body.
func scaledTableSize(ctx *core.Ctx, size float64) float64 {
	body := recordedBodyPt(ctx)
	if size <= 0 || body <= 0 {
		return size
	}
	typst := typstBodyPt
	if page := ctx.Page; page.TextSize > 0 {
		// The writer sets the document's own body size (pagesetup.go), not Typst's 11pt.
		typst = page.TextSize
	}
	return text.RubyRound(min(size/body, 1) * typst)
}
