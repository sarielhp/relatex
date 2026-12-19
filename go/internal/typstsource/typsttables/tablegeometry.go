package typsttables

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/text"
	"math"
	"strconv"
	"strings"
)

// tableGeometry is the recorded geometry a grid needs: each cell's horizontal
// padding from the recorded \tabcolsep, suppressed at the preamble's @
// boundaries, and, for a top-level table, the recorded line strut (height and
// depth above/below the baseline) that sets each cell text's vertical edges;
// a nested tabular, or a top-level grid directly holding one, also gets its
// fixed column widths. The emitted row height equals the model row height the
// whole-table fit decision reads (wholeTable, TableModelHeight).
type tableGeometry struct {
	widths        []float64
	suppressLeft  []bool
	suppressRight []bool
	scale         float64 // the recorded geometry's scale (tableFit, 1 when unfitted)
	defaultInset  cellInset
	hasDefault    bool
	defaultPadPT  float64            // observed \tabcolsep fallback (defaultPaddingPT when unobserved)
	nested        bool               // nested grid: old geometry (no vertical strut)
	vertical      bool               // top-level table: cell text carries the recorded strut edges
	hasStrut      bool               // the model records a single-line row whose height and depth are the table strut
	strutHeight   float64            // recorded line height above the baseline, in points
	strutDepth    float64            // recorded line depth below the baseline, in points
	nestedRows    map[int]bool       // rows holding a nested grid: their height is its content, keep zero vertical inset
	rows          map[int]rowMetrics // each row's recorded height, depth and model row height (TableModelHeight)
}

// cellInset is one cell's horizontal insets in points, rounded to hundredths.
type cellInset struct {
	left, right float64
}

// tableGeometryFor returns the recorded geometry for the grid, or nil when
// the grid has no columns or its preamble cannot be read with certainty.
func tableGeometryFor(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int, nested bool, fit *tableFitResult, vertical bool, defaultPad ...float64) *tableGeometry {
	if columns <= 0 {
		return nil
	}
	preamble, _ := grid.Extra["native_preamble"].(string)
	left, right, ok := suppressedSides(preamble, columns)
	if !ok {
		return nil
	}
	scale := 1.0
	if fit != nil && fit.scale > 0 {
		scale = fit.scale
	}
	padPT := defaultPaddingPT
	if len(defaultPad) > 0 && defaultPad[0] >= 0 {
		padPT = defaultPad[0]
	}
	geometry := &tableGeometry{scale: scale, nested: nested, vertical: vertical, suppressLeft: left, suppressRight: right, defaultPadPT: padPT}
	geometry.setWidths(grid, cells, columns, nested, fit)
	geometry.nestedRows = nestedRowSet(cells)
	geometry.rows = recordedRows(cells)
	geometry.setInsetAndStrut(cells, nested)
	return geometry
}

// setWidths records a wrapped grid's fixed column widths when it is nested or
// directly holds a nested grid and is not fitted.
func (geometry *tableGeometry) setWidths(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int, nested bool, fit *tableFitResult) {
	if fit != nil || !(nested || holdsNestedGrid(cells)) || !tableWraps(grid, cells) {
		return
	}
	if widths, ok := recordedColumnWidths(grid, cells, columns); ok {
		geometry.widths = widths
	}
}

// nestedRowSet is the set of rows holding a nested grid.
func nestedRowSet(cells []*paperdoc.Cell) map[int]bool {
	rows := map[int]bool{}
	for _, cell := range cells {
		if cell != nil && cellHoldsNestedGrid(cell) {
			rows[ReqInt(cell.Row, "row")] = true
		}
	}
	return rows
}

// setInsetAndStrut records the table's default horizontal inset and, for a
// top-level table, the recorded line strut.
func (geometry *tableGeometry) setInsetAndStrut(cells []*paperdoc.Cell, nested bool) {
	if len(cells) > 0 && (!nested || geometry.widths != nil) {
		geometry.defaultInset = modalInset(geometry, cells)
		geometry.hasDefault = true
	}
	if geometry.vertical && !nested {
		if height, depth, ok := tableStrut(geometry.rows, geometry.nestedRows); ok {
			geometry.hasStrut = true
			geometry.strutHeight, geometry.strutDepth = height, depth
		}
	}
}

// rowMetrics is one recorded row's height above and depth below its baseline,
// and its model row height (the tallest cell's height plus depth, as
// TableModelHeight sums it).
type rowMetrics struct {
	height, depth, total float64
}

// recordedRows is each row's tall-cell metrics: height/depth are the maxima
// over its cells so a row's cells share one baseline box.
func recordedRows(cells []*paperdoc.Cell) map[int]rowMetrics {
	rows := map[int]rowMetrics{}
	for _, cell := range cells {
		if cell == nil {
			continue
		}
		h, d := spPoints(cell.Extra["height_sp"]), spPoints(cell.Extra["depth_sp"])
		if h <= 0 && d <= 0 {
			continue
		}
		row := ReqInt(cell.Row, "row")
		metrics := rows[row]
		metrics.height = max(metrics.height, h)
		metrics.depth = max(metrics.depth, d)
		metrics.total = max(metrics.total, h+d)
		rows[row] = metrics
	}
	return rows
}

// tableStrut reads the table's line strut from the model's recorded single-line
// rows (a row whose recorded depth is no larger than its height, excluding
// rows holding a nested grid). TeX's \strut is the floor every row carries, so
// the strut is the smallest recorded height/depth that occurs in at least two
// single-line rows; when no value repeats (a table with one single-line row),
// the smallest single-line row. A table with no single-line row (every row
// wrapped, or none recording metrics) has no declared strut: the caller keeps
// Typst's line box rather than inventing one.
func tableStrut(rows map[int]rowMetrics, nestedRows map[int]bool) (height, depth float64, ok bool) {
	type strutKey struct{ height, depth float64 }
	counts := map[strutKey]int{}
	for row, metrics := range rows {
		if nestedRows[row] || metrics.height <= 0 || metrics.depth > metrics.height {
			continue
		}
		key := strutKey{math.Round(metrics.height*1000) / 1000, math.Round(metrics.depth*1000) / 1000}
		counts[key]++
	}
	less := func(a, b strutKey) bool {
		return a.height+a.depth < b.height+b.depth || (a.height+a.depth == b.height+b.depth && a.height < b.height)
	}
	for _, minCount := range []int{2, 1} {
		best, found := strutKey{}, false
		for key, count := range counts {
			if count >= minCount && (!found || less(key, best)) {
				best, found = key, true
			}
		}
		if found {
			return best.height, best.depth, true
		}
	}
	return 0, 0, false
}

// cellTextEdges is the recorded line-box edges for a cell whose table is set
// whole: a single-line cell takes the ROW's recorded height and depth (maxima
// over the row's cells) so every cell's baseline sits at the same offset, and
// a wrapped cell takes the table's recorded strut height and depth on every
// line (so the recorded multi-line depth is not multiplied out). Emitting
// top-edge and bottom-edge with zero paragraph leading makes one line exactly
// its recorded height+depth and N lines N times the recorded pitch, whatever
// the font.
func (geometry *tableGeometry) cellTextEdges(cell *paperdoc.Cell) (top, bottom float64, ok bool) {
	if geometry == nil || cell == nil || !geometry.vertical || geometry.nested || !geometry.hasStrut {
		return 0, 0, false
	}
	row := ReqInt(cell.Row, "row")
	if geometry.nestedRows[row] {
		return 0, 0, false
	}
	metrics, known := geometry.rows[row]
	if !known {
		return 0, 0, false
	}
	height, depth := spPoints(cell.Extra["height_sp"]), spPoints(cell.Extra["depth_sp"])
	oneLine := metrics.depth <= metrics.height
	if height > 0 || depth > 0 {
		if height <= 0 {
			height = metrics.height
			if height <= 0 {
				height = geometry.strutHeight
			}
		}
		if depth < 0 {
			depth = 0
		}
		oneLine = depth <= height
	}
	if oneLine {
		top, bottom = metrics.height, max(metrics.depth, 0)
		if top <= 0 {
			top = geometry.strutHeight
		}
		return top * geometry.scale, bottom * geometry.scale, true
	}
	return geometry.strutHeight * geometry.scale, geometry.strutDepth * geometry.scale, true
}

// rowBox is a zero-width box of the row's recorded model height, for a cell
// with no line box of its own (an empty or placeholder cell) so its row never
// collapses; "" when the model records no height for the row.
func (geometry *tableGeometry) rowBox(row int) string {
	if geometry == nil || !geometry.vertical || geometry.nested || geometry.nestedRows[row] {
		return ""
	}
	metrics, ok := geometry.rows[row]
	if !ok || metrics.total <= 0 {
		return ""
	}
	return "#box(height: " + insetLength(metrics.total*geometry.scale) + ")"
}

// cellTextRules sets the cell text's recorded line box and zero paragraph
// leading before the cell content.
func cellTextRules(top, bottom float64) string {
	bottomText := "0pt"
	if bottom > 0 {
		bottomText = "-" + insetLength(bottom)
	}
	return "#set text(top-edge: " + insetLength(top) + ", bottom-edge: " + bottomText + "); #set par(leading: 0pt); "
}

// cellHoldsNestedGrid reports whether a cell directly contains a grid.
func cellHoldsNestedGrid(cell *paperdoc.Cell) bool {
	for _, span := range cell.Content {
		if span != nil && span.Grid != nil {
			return true
		}
	}
	return false
}

// modalInset is the cells' commonest insets, the table's default inset; cells
// whose recorded padding or row height differs carry their own inset.
func modalInset(geometry *tableGeometry, cells []*paperdoc.Cell) cellInset {
	counts := map[cellInset]int{}
	best, bestCount := cellInset{}, 0
	for _, cell := range cells {
		inset := geometry.cellInset(cell)
		counts[inset]++
		if counts[inset] > bestCount ||
			(counts[inset] == bestCount && (inset.left < best.left || (inset.left == best.left && inset.right < best.right))) {
			best, bestCount = inset, counts[inset]
		}
	}
	return best
}

// cellInset is one cell's recorded horizontal padding on each side the
// preamble leaves unsuppressed. LaTeX rows carry no vertical padding beyond
// the strut, which is set on the cell text's edges (cellTextEdges), so a
// top-level table's vertical inset is zero; a table with no recorded strut
// (wrapped-only, or a nested grid) keeps Typst's default vertical inset
// through a partial inset dictionary.
func (geometry *tableGeometry) cellInset(cell *paperdoc.Cell) cellInset {
	if geometry == nil || cell == nil {
		return cellInset{}
	}
	pad := cellPaddingPT(cell, geometry.defaultPadPT) * geometry.scale
	left, right := pad, pad
	if pad <= 0 {
		left, right = 0, 0
	} else {
		column := ReqInt(cell.Column, "column")
		if column >= 0 && column < len(geometry.suppressLeft) && geometry.suppressLeft[column] {
			left = 0
		}
		last := column + ReqInt(cell.Colspan, "colspan") - 1
		if last >= 0 && last < len(geometry.suppressRight) && geometry.suppressRight[last] {
			right = 0
		}
	}
	return cellInset{left: round2(left), right: round2(right)}
}

// zeroVertical reports whether the table style and its cell overrides must
// write top/bottom zero: a whole table whose rows carry the recorded strut
// edges, or the fixed-column geometry whose table style is inset 0pt.
func (geometry *tableGeometry) zeroVertical() bool {
	return geometry != nil && (geometry.widths != nil || (geometry.vertical && geometry.hasStrut))
}

func holdsNestedGrid(cells []*paperdoc.Cell) bool {
	for _, cell := range cells {
		if cell != nil && cellHoldsNestedGrid(cell) {
			return true
		}
	}
	return false
}

// tableColumns returns a grid's columns argument and table style: the
// geometry's fixed columns and zero outer inset when active (inserted filler
// cells keep zero inset), else the fit or recorded widths with the table's
// default recorded inset.
func tableColumns(geometry *tableGeometry, fit *tableFitResult, grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int, body *tableBody, fallback string) (string, string) {
	if geometry != nil && geometry.widths != nil {
		return geometry.columnsArg(body), "stroke: none, inset: 0pt,"
	}
	style := "stroke: none,"
	if geometry != nil && geometry.hasDefault {
		style = "stroke: none, inset: " + geometry.defaultInset.arg(geometry.zeroVertical()) + ","
	}
	if fit != nil {
		return fit.columnsArg(body), style
	}
	if arg := recordedWidthsArg(grid, cells, columns, body); arg != "" {
		return arg, style
	}
	return fallback, style
}

// insetLength formats an inset length, keeping zero as 0pt (FormatPoints turns
// a non-positive length into 0.4pt for a stroke's minimum).
func insetLength(points float64) string {
	if points <= 0 {
		return "0pt"
	}
	return text.FormatPoints(points)
}

// arg is the cell inset as a Typst inset dictionary. Partial (left/right
// only) keeps Typst's default vertical inset; full writes top/bottom zero for
// a table whose cell text carries the recorded strut edges.
func (inset cellInset) arg(full bool) string {
	out := "(left: " + insetLength(inset.left) + ", right: " + insetLength(inset.right)
	if full {
		out += ", top: 0pt, bottom: 0pt"
	}
	return out + ")"
}

// columnsArg writes the recorded fixed widths (and any inserted gap column).
func (geometry *tableGeometry) columnsArg(body *tableBody) string {
	parts := []string{}
	for column, width := range geometry.widths {
		if body != nil {
			if gap, present := body.vFake[column]; present {
				parts = append(parts, text.FormatPoints(gap))
			}
		}
		parts = append(parts, text.FormatPoints(width))
	}
	if body != nil {
		if gap, present := body.vFake[len(geometry.widths)]; present {
			parts = append(parts, text.FormatPoints(gap))
		}
	}
	return "(" + strings.Join(parts, ", ") + ",)"
}

// cellInsetArg is a cell's inset argument: in the fixed-column geometry every
// cell carries its own inset over the table's zero inset, while an ordinary
// table emits only the cells whose recorded padding differs from the default.
func (geometry *tableGeometry) cellInsetArg(cell *paperdoc.Cell) string {
	if geometry == nil || cell == nil {
		return ""
	}
	if geometry.widths == nil && !geometry.hasDefault {
		return ""
	}
	inset := geometry.cellInset(cell)
	if geometry.widths == nil && inset == geometry.defaultInset {
		return ""
	}
	if geometry.widths != nil && inset == (cellInset{}) {
		return ""
	}
	return inset.arg(geometry.zeroVertical())
}

// suppressedSides reads the preamble's @ boundaries: which columns' left and
// right \tabcolsep padding an @{...} suppresses. A preamble the parser cannot
// read with certainty reports no geometry.
func suppressedSides(preamble string, columns int) (left, right []bool, ok bool) {
	runes := []rune(preamble)
	state := preambleColumns{}
	end, ok := state.parse(runes)
	if !ok || end != len(runes) || len(state.left) != columns {
		return nil, nil, false
	}
	return state.left, state.right, true
}

// preambleColumns is the column/boundary state of a preamble being parsed.
type preambleColumns struct {
	left, right []bool
	pending     bool
}

func (p *preambleColumns) addColumn() {
	p.left = append(p.left, p.pending)
	p.right = append(p.right, false)
	p.pending = false
}

func (p *preambleColumns) parse(runes []rune) (int, bool) {
	index := 0
	for index < len(runes) {
		next, ok := p.step(runes, index)
		if !ok {
			return index, false
		}
		index = next
	}
	return index, true
}

// step reads one preamble token at index: where the next starts, false when unsure.
func (p *preambleColumns) step(runes []rune, index int) (int, bool) {
	ch := runes[index]
	switch {
	case ch == ' ' || ch == '\t' || ch == '|' || ch == ':':
		return index + 1, true
	case ch == '@':
		return p.suppress(runes, index)
	case ch == '\\':
		return skipPreambleCommand(runes, index), true
	case ch == '!' || ch == '>' || ch == '<':
		return skipDeclarationArgs(runes, index+1)
	case ch == '*':
		return p.repeat(runes, index)
	case strings.ContainsRune("lcrXYSspPmbwW", ch):
		p.addColumn()
		return columnArgs(runes, index+1, ch)
	}
	return index, false
}

// suppress reads @{...}: no padding on the right of the column before it and the left of
// the column after it.
func (p *preambleColumns) suppress(runes []rune, index int) (int, bool) {
	_, after, ok := preambleGroup(runes, index+1, '{', '}')
	if !ok {
		return index, false
	}
	if len(p.right) > 0 {
		p.right[len(p.right)-1] = true
	}
	p.pending = true
	return after, true
}

// repeat reads *{n}{spec} as spec n times.
func (p *preambleColumns) repeat(runes []rune, index int) (int, bool) {
	start, after, ok := preambleGroup(runes, index+1, '{', '}')
	if !ok {
		return index, false
	}
	count, err := strconv.Atoi(strings.TrimSpace(string(runes[start : after-1])))
	if err != nil || count <= 0 || count > 1000 {
		return index, false
	}
	specStart, specAfter, ok := preambleGroup(runes, after, '{', '}')
	if !ok {
		return index, false
	}
	spec := runes[specStart : specAfter-1]
	for range count {
		if consumed, ok := p.parse(spec); !ok || consumed != len(spec) {
			return index, false
		}
	}
	return specAfter, true
}

// columnArgs skips a column type's optional [..] arguments and its braced ones (p{w}, w{a}{w}).
func columnArgs(runes []rune, index int, ch rune) (int, bool) {
	for {
		next := skipSpaces(runes, index)
		if next >= len(runes) || runes[next] != '[' {
			break
		}
		_, after, ok := preambleGroup(runes, next, '[', ']')
		if !ok {
			return index, false
		}
		index = after
	}
	groups := 0
	if strings.ContainsRune("pPmbwW", ch) {
		groups = 1
		if ch == 'w' || ch == 'W' {
			groups = 2
		}
	}
	for range groups {
		_, after, ok := preambleGroup(runes, skipSpaces(runes, index), '{', '}')
		if !ok {
			return index, false
		}
		index = after
	}
	return index, true
}

// skipDeclarationArgs passes a preamble declaration's arguments (!{...},
// >{...}, <{...}, with optional bracket arguments): at least one group is
// required.
func skipDeclarationArgs(runes []rune, index int) (int, bool) {
	groups := 0
	for {
		next := skipSpaces(runes, index)
		if next >= len(runes) || (runes[next] != '[' && runes[next] != '{') {
			break
		}
		open, closeRune := '{', '}'
		if runes[next] == '[' {
			open, closeRune = '[', ']'
		}
		_, after, ok := preambleGroup(runes, next, open, closeRune)
		if !ok {
			return index, false
		}
		index = after
		groups++
	}
	return index, groups > 0
}

// preambleGroup passes a balanced group opening at index, returning the
// content's start and the index past the closing delimiter.
func preambleGroup(runes []rune, index int, open, closeRune rune) (int, int, bool) {
	index = skipSpaces(runes, index)
	if index >= len(runes) || runes[index] != open {
		return 0, index, false
	}
	start := index + 1
	depth := 0
	for index < len(runes) {
		switch runes[index] {
		case '\\':
			index = skipPreambleCommand(runes, index)
			continue
		case open:
			depth++
		case closeRune:
			depth--
			if depth == 0 {
				return start, index + 1, true
			}
		}
		index++
	}
	return start, index, false
}
