package typsttables

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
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
	defaultPadPT  float64                 // observed \tabcolsep fallback (defaultPaddingPT when unobserved)
	nested        bool                    // a grid in a cell
	hasStrut      bool                    // the model records a single-line row whose height and depth are the table strut
	strutHeight   float64                 // recorded line height above the baseline, in points
	strutDepth    float64                 // recorded line depth below the baseline, in points
	nestedRows    map[int]bool            // rows holding a nested grid: their height is its content
	brokenRows    map[int]bool            // rows holding a cell of several lines: their recorded height is no single line's
	rows          map[int]rowMetrics      // each row's recorded height, depth and model row height (TableModelHeight)
	spaces        map[int]rowSpace        // each row's recorded space above and below it (recordedRowSpaces)
	baselines     map[int64][]float64     // the heights of the lines of each native cell (cellBaselines)
	stacks        map[*paperdoc.Cell]bool // the cells that hold one line of formulas set as stacks (keepStacks)
	linePitch     float64                 // the commonest distance of two lines of one cell (linePitchOf)
	turns         map[int64]int           // the angle of each turned cell's text (recordedTurns)
	places        map[int64]string        // where the text of a cell of several rows, or a turned one, stands down them (recordedPlaces)
	aligns        []string                // each column's alignment (tableAlignments)
	paint         *tablePaint             // the coloured boxes of the cells (paintOf)
	bars          map[int64][]innerBar    // the bars an author drew in the cells (takeInnerBars)
	sides         map[string]sideInset    // the space LaTeX left beside the text of the cells (printedSides)
}

// cellInset is one cell's insets in points, rounded to hundredths: the horizontal padding, and above and below its text
// the space its rows leave (rowSpace, lineBox).
type cellInset struct {
	left, right, top, bottom float64
}

// tableGeometryFor returns the recorded geometry for the grid, or nil when
// the grid has no columns or its preamble cannot be read with certainty.
func tableGeometryFor(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int, nested bool, fit *tableFitResult, defaultPad ...float64) *tableGeometry {
	if columns <= 0 {
		return nil
	}
	left, right, ok := suppressedSides(preambleOf(grid), columns)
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
	geometry := &tableGeometry{scale: scale, nested: nested, suppressLeft: left, suppressRight: right, defaultPadPT: padPT}
	geometry.setWidths(grid, cells, columns, nested, fit)
	geometry.nestedRows = nestedRowSet(cells)
	geometry.brokenRows = brokenRowSet(cells)
	geometry.rows = deepened(recordedRows(cells), grid)
	geometry.spaces = recordedRowSpaces(grid)
	geometry.turns = recordedTurns(grid)
	geometry.places = recordedPlaces(grid, geometry.turns)
	geometry.baselines = cellBaselines(grid)
	geometry.linePitch = linePitchOf(geometry.baselines)
	geometry.aligns = tableAlignments(cells, columns)
	geometry.setInsetAndStrut(cells, nested)
	return geometry
}

func preambleOf(grid *paperdoc.Grid) string {
	preamble, _ := grid.Extra["native_preamble"].(string)
	return preamble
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

// brokenRowSet is the set of rows holding a cell of several lines: a forced line break or wrapped text.
func brokenRowSet(cells []*paperdoc.Cell) map[int]bool {
	rows := map[int]bool{}
	for _, cell := range cells {
		if cell != nil && (cellBreaksLines(cell) || cellWraps(cell)) {
			rows[ReqInt(cell.Row, "row")] = true
		}
	}
	return rows
}

// cellBreaksLines reports whether a cell's content holds a forced line break.
func cellBreaksLines(cell *paperdoc.Cell) bool {
	return slices.ContainsFunc(cell.Content, func(span *paperdoc.Span) bool { return span != nil && span.LineBreak })
}

const (
	// meanRuneEm is a letter's mean width in ems, with which cellWraps estimates how long a text is on one line.
	meanRuneEm = 0.5
	// wrappedCellRunes and wrappedCellEms: a cell with a line's worth of text whose recorded box is taller than three
	// of its type sizes holds more than one line.
	wrappedCellRunes = 40
	wrappedCellEms   = 3
)

// cellWraps reports whether the text of a cell stands on several lines without a forced break, whatever its recorded
// depth says: LaTeX centres an m column and a paragraph box, whose lines are half above and half below the baseline.
// In a column of fixed width the text is then too long for one line of the cell, and the cell is recorded taller than
// two lines' letters; elsewhere (the paragraph box of an author block set in a tabular, papers6/0644) a line's worth
// of text is recorded taller than three.
func cellWraps(cell *paperdoc.Cell) bool {
	long, largest, runes := cellTextMeasure(cell)
	tall := spPoints(cell.Extra["height_sp"]) + spPoints(cell.Extra["depth_sp"])
	if wrap, _ := cell.Extra["wrap"].(bool); wrap && cell.Extra["width_sp"] != nil {
		return long > spPoints(cell.Extra["width_sp"]) && tall > 2*largest
	}
	return runes >= wrappedCellRunes && tall > wrappedCellEms*largest
}

// cellTextMeasure is a cell's text: its estimated length on one line, its largest type size (in points) and its runes.
func cellTextMeasure(cell *paperdoc.Cell) (long, largest float64, runes int) {
	for _, span := range cell.Content {
		if span == nil || span.Type != "text" {
			continue
		}
		size := pagesetup.DefaultTextSizePt
		if span.Style != nil && span.Style.SizeSP != nil {
			size = spPoints(*span.Style.SizeSP)
		}
		largest = max(largest, size)
		count := text.Size(text.PtrText(span.Text))
		runes += count
		long += float64(float64(count) * size * meanRuneEm)
	}
	return long, largest, runes
}

// cellTextLength is the estimated length of a cell's text on one line, in points.
func cellTextLength(cell *paperdoc.Cell) float64 {
	long, _, _ := cellTextMeasure(cell)
	return long
}

// setInsetAndStrut records the table's default horizontal inset and, for a
// top-level table, the recorded line strut.
func (geometry *tableGeometry) setInsetAndStrut(cells []*paperdoc.Cell, nested bool) {
	tall := maps.Clone(geometry.nestedRows) // rows whose height is no single line's
	maps.Copy(tall, geometry.brokenRows)
	maps.Copy(tall, rowsOfLines(geometry.rows, geometry.linePitch))
	height, depth, ok := tableStrut(geometry.rows, tall)
	if !ok {
		height, depth, ok = strutOfLines(geometry.rows, geometry.linePitch)
	}
	if !ok && len(tall) == len(geometry.rows) && geometry.linePitch > 0 {
		height, depth, ok = strutHeightShare*geometry.linePitch, (1-strutHeightShare)*geometry.linePitch, true
	}
	if ok {
		geometry.hasStrut = true
		geometry.strutHeight, geometry.strutDepth = height, depth
	}
	if len(cells) > 0 && (!nested || geometry.widths != nil || geometry.hasStrut) {
		geometry.defaultInset = modalInset(geometry, cells)
		geometry.hasDefault = true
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
// rows holding a nested grid or a forced line break). TeX's \strut is the floor every row carries, so
// the strut is the smallest recorded height/depth that occurs in at least two
// single-line rows; when no value repeats (a table with one single-line row),
// the smallest single-line row. A table with no single-line row (every row
// wrapped, or none recording metrics) has no strut of its own: strutOfLines reads
// it from the lines, and without them the caller keeps Typst's line box.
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
// a wrapped cell, or one with a forced line break, takes the table's recorded
// strut height and depth on every line (so the recorded height of several lines
// is not multiplied out). Emitting
// top-edge and bottom-edge with zero paragraph leading makes one line exactly
// its recorded height+depth and N lines N times the recorded pitch, whatever
// the font.
func (geometry *tableGeometry) cellTextEdges(cell *paperdoc.Cell) (top, bottom float64, ok bool) {
	if geometry == nil || cell == nil || !geometry.hasStrut {
		return 0, 0, false
	}
	row := ReqInt(cell.Row, "row")
	if geometry.raised(cell) || geometry.turn(cell) != 0 {
		return geometry.strutHeight * geometry.scale, geometry.strutDepth * geometry.scale, true
	}
	if geometry.nestedRows[row] {
		return geometry.strutHeight * geometry.scale, geometry.strutDepth * geometry.scale, !cellHoldsNestedGrid(cell)
	}
	metrics, known := geometry.rows[row]
	if !known {
		return 0, 0, false
	}
	if geometry.oneLine(cell) {
		top, bottom = metrics.height, max(metrics.depth, 0)
		if top <= 0 {
			top = geometry.strutHeight
		}
		return top * geometry.scale, bottom * geometry.scale, true
	}
	return geometry.strutHeight * geometry.scale, geometry.strutDepth * geometry.scale, true
}

// oneLine reports a cell recorded with one line of text: its own height and depth, or its row's where it has none, are
// a line's, and its content has no several lines.
func (geometry *tableGeometry) oneLine(cell *paperdoc.Cell) bool {
	if geometry.stacks[cell] {
		return true
	}
	metrics := geometry.rows[ReqInt(cell.Row, "row")]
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
	return oneLine && !cellBreaksLines(cell) && !cellWraps(cell) && !geometry.printedOnLines(cell)
}

// tightLine reports a cell of a fixed-width column that LaTeX set on one line and that fills its column so far that
// Typst could break it: a text about as long as the column is wide, or one with a formula, whose length is not estimated.
func (geometry *tableGeometry) tightLine(cell *paperdoc.Cell) bool {
	wrap, _ := cell.Extra["wrap"].(bool)
	if !wrap || cell.Extra["width_sp"] == nil || cellHoldsNestedGrid(cell) || !geometry.oneLine(cell) {
		return false
	}
	formula := slices.ContainsFunc(cell.Content, func(span *paperdoc.Span) bool { return span != nil && span.Type == "math" })
	return formula || cellTextLength(cell) >= surelyOneLine*spPoints(cell.Extra["width_sp"])
}

// rowBox is a zero-width box of the row's recorded model height, for a cell
// with no line box of its own (an empty or placeholder cell) so its row never
// collapses; "" when the model records no height for the row. A row the next one was moved up over is as high as the
// way to that row (the proofs of slides/0031, drawn with \[-12pt]).
func (geometry *tableGeometry) rowBox(row int) string {
	if geometry == nil || geometry.nestedRows[row] {
		return ""
	}
	metrics, ok := geometry.rows[row]
	height := metrics.total - geometry.spaces[row].overlap
	if !ok || height <= 0 {
		return ""
	}
	return "#box(height: " + insetLength(height*geometry.scale) + ")"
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
// top-level table's vertical inset is the space between its rows (verticalInset); a table with no recorded strut
// (wrapped-only, or a nested grid) keeps Typst's default vertical inset
// through a partial inset dictionary.
func (geometry *tableGeometry) cellInset(cell *paperdoc.Cell) cellInset {
	if geometry == nil || cell == nil {
		return cellInset{}
	}
	side, known := geometry.sides[text.PtrText(cell.ID)]
	if !known {
		side = geometry.padding(cell)
	}
	top, bottom := geometry.verticalInset(cell)
	return cellInset{left: round2(side.left * geometry.scale), right: round2(side.right * geometry.scale),
		top: round2(top * geometry.scale), bottom: round2(bottom * geometry.scale)}
}

// padding is the recorded \tabcolsep on each side of a cell that the preamble leaves it.
func (geometry *tableGeometry) padding(cell *paperdoc.Cell) sideInset {
	pad := max(cellPaddingPT(cell, geometry.defaultPadPT), 0)
	side := sideInset{pad, pad}
	first := ReqInt(cell.Column, "column")
	last := first + ReqInt(cell.Colspan, "colspan") - 1
	if first >= 0 && first < len(geometry.suppressLeft) && geometry.suppressLeft[first] {
		side.left = 0
	}
	if last >= 0 && last < len(geometry.suppressRight) && geometry.suppressRight[last] {
		side.right = 0
	}
	return side
}

// verticalInset is the space above and below a cell's text beyond its line box: what LaTeX left round the rows it
// stands in, and the height a turned or raised text gave its row (lineBox). 0 in a table with no recorded strut.
func (geometry *tableGeometry) verticalInset(cell *paperdoc.Cell) (top, bottom float64) {
	if !geometry.hasStrut {
		return 0, 0
	}
	row := ReqInt(cell.Row, "row")
	last := row + ReqInt(cell.Rowspan, "rowspan") - 1
	top, bottom = geometry.spaces[row].above, geometry.spaces[last].below
	if geometry.raised(cell) {
		metrics := geometry.rows[row]
		top += max(metrics.height-geometry.strutHeight, 0)
		if last == row && !geometry.brokenRows[row] && !geometry.nestedRows[row] {
			bottom += max(metrics.depth-geometry.strutDepth, 0)
		}
	}
	return top, bottom
}

// raisedShare is how many struts tall or deep a row is past which its height is no line's: LaTeX turned a head on its
// side, raised a text beside a picture or put space after the row (\[6pt]).
const raisedShare = 1.4

// raised reports a cell of one line of plain text in a row much taller or deeper than the strut. Its line keeps the
// strut, and the rest of the row's height is space round it: a line box of that height is one for every line, when
// Typst breaks the text (papers5/1187 Table 2: heads turned by LaTeX, 60pt from line to line).
func (geometry *tableGeometry) raised(cell *paperdoc.Cell) bool {
	row := ReqInt(cell.Row, "row")
	metrics, known := geometry.rows[row]
	tall := metrics.height > raisedShare*geometry.strutHeight || metrics.depth > raisedShare*max(geometry.strutDepth, 1)
	if !known || !tall || geometry.turn(cell) != 0 || !plainText(cell) || cellWraps(cell) {
		return false
	}
	wrap, _ := cell.Extra["wrap"].(bool)
	return !wrap || cellTextLength(cell) < surelyOneLine*spPoints(cell.Extra["width_sp"])
}

// surelyOneLine is the share of a paragraph column's width up to which an estimated length is one line.
const surelyOneLine = 0.8

// plainText reports a cell that holds text and nothing else, with no forced line break.
func plainText(cell *paperdoc.Cell) bool {
	return len(cell.Content) > 0 && !slices.ContainsFunc(cell.Content, func(span *paperdoc.Span) bool {
		return span != nil && (span.Type != "text" || span.LineBreak || span.Grid != nil)
	})
}

// dropRow takes the spacer row out of the rows' recorded space, as dropSpacerRowAt took it out of the cells.
func (geometry *tableGeometry) dropRow(dropped int, cells []*paperdoc.Cell) {
	if geometry == nil || dropped < 0 {
		return
	}
	spaces := map[int]rowSpace{}
	for row, space := range geometry.spaces {
		switch {
		case row < dropped:
			spaces[row] = space
		case row > dropped:
			spaces[row-1] = space
		}
	}
	geometry.spaces = spaces
	geometry.setInsetAndStrut(cells, geometry.nested)
}

// zeroVertical reports whether the table style and its cell overrides must
// write top/bottom zero: a whole table whose rows carry the recorded strut
// edges, or the fixed-column geometry whose table style is inset 0pt.
func (geometry *tableGeometry) zeroVertical() bool {
	return geometry != nil && (geometry.widths != nil || geometry.hasStrut)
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
	if arg := blankColumnsArg(grid, cells, columns, body); arg != "" {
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
// only) keeps Typst's default vertical inset; full writes top and bottom too, for
// a table whose cell text carries the recorded strut edges.
func (inset cellInset) arg(full bool) string {
	out := "(left: " + insetLength(inset.left) + ", right: " + insetLength(inset.right)
	if full {
		out += ", top: " + insetLength(inset.top) + ", bottom: " + insetLength(inset.bottom)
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
// read with certainty reports no geometry. It may declare more columns than the rows use.
func suppressedSides(preamble string, columns int) (left, right []bool, ok bool) {
	runes := []rune(preamble)
	state := preambleColumns{}
	end, ok := state.parse(runes)
	if !ok || end != len(runes) || len(state.left) < columns {
		return nil, nil, false
	}
	return state.left[:columns], state.right[:columns], true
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
	case unicode.IsLetter(ch):
		// The author's own type (\newcolumntype) is one column with its arguments; suppressedSides checks the count.
		p.addColumn()
		after, _ := skipDeclarationArgs(runes, index+1)
		return after, true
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

// repeat reads *{n}{spec} as spec n times. The spec of one letter needs no braces: *{12}c.
func (p *preambleColumns) repeat(runes []rune, index int) (int, bool) {
	start, after, ok := preambleGroup(runes, index+1, '{', '}')
	if !ok {
		return index, false
	}
	count, err := strconv.Atoi(strings.TrimSpace(string(runes[start : after-1])))
	if err != nil || count <= 0 || count > 1000 {
		return index, false
	}
	letter := skipSpaces(runes, after)
	specStart, specAfter, ok := preambleGroup(runes, after, '{', '}')
	var spec []rune
	switch {
	case ok:
		spec = runes[specStart : specAfter-1]
	case letter < len(runes) && unicode.IsLetter(runes[letter]):
		spec, specAfter = runes[letter:letter+1], letter+1
	default:
		return index, false
	}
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
