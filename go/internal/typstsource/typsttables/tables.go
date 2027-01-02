package typsttables

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// ReqInt returns the pointed integer, failing on a missing key.
func ReqInt(value *int64, name string) int {
	if value == nil {
		markup.LookupFail(fmt.Sprintf("key not found: %q", name))
	}
	return int(*value)
}

// tableRule is one rule of a grid as the document model records it, in points: a
// horizontal or vertical segment over whole columns or rows (start and end are column
// or row indexes), at the boundary y (a horizontal rule sits between rows y-1 and y,
// a vertical one before column y), with its thickness. A double rule carries the
// thickness of each of its two lines in line and the gap between them in gap; dashed
// and dotted rules carry their style, and a coloured rule its ink.
type tableRule struct {
	axis       string
	start, end int
	y          int
	thickness  float64
	line       float64
	line2      float64 // a double's second line thickness (its own, where the lines differ)
	gap        float64
	style      string
	color      string
	offset     float64 // the segment's offset from its cell edge, in points
	side       string  // the cell edge the segment sits on (top/bottom/left/right)
	// trimStart and trimEnd are how far the rule stops short of the reached
	// columns' edges, in points (\cmidrule(lr) and \cline pieces end short of
	// the boundary they abut).
	trimStart float64
	trimEnd   float64
	// lvl and lvl2 are the fake-row levels a rule's line (a double's second
	// line) prints at: lines below that many inserted rows at the boundary.
	lvl  int
	lvl2 int
	// inRow marks a trimmed piece drawn as a line in its boundary's row of pieces.
	inRow bool
	// bars are the bar of an author within a cell that the rule stands for, and the lines at it (innerbars.go).
	bars *cellBars
	// atRight places a single vertical rule remainder on the right track of a
	// double-rule gap column (vFake) at its boundary so it stays flush with
	// the right line of the double rule beside it.
	atRight bool
	// overHead marks a line over the head that Typst repeats (markOverHead).
	overHead bool
}

// Write renders a grid as a Typst table carrying the rules the model records: the
// per-boundary rules (table.hline/table.vline with their column and row ranges) the
// HTML writer draws from the same segments. A grid nested in a cell keeps its own
// recorded rules but gains none: no inserted rows or columns for a double rule, and
// no rule the LaTeX does not draw. A grid the model records as rule-less (a rich
// grid, or a classic one carrying its border lists) prints no rules; only a grid
// whose shape the model does not record at all keeps the old shape (a rule at the
// top, under the head and at the bottom). It names the cells a coloured box is left out of (LostBox), which the caller
// declares.
func Write(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid) (written string, lost []string) {
	if grid == nil {
		markup.LookupFail(`key not found: "grid"`)
	}
	printed := grid
	grid = withoutPagination(ctx, grid)
	columns := ReqInt(grid.ColumnCount, "column_count")
	cells := slices.Clone(grid.Cells)
	sort.SliceStable(cells, func(a, b int) bool {
		rowA, rowB := ReqInt(cells[a].Row, "row"), ReqInt(cells[b].Row, "row")
		if rowA != rowB {
			return rowA < rowB
		}
		return ReqInt(cells[a].Column, "column") < ReqInt(cells[b].Column, "column")
	})
	env.TableDepth++
	nested := env.TableDepth > 1
	var fit *tableFitResult
	if !nested {
		fit = tableFit(ctx, env, grid, cells, columns)
	}
	recordedSize := 0.0
	if fit == nil {
		recordedSize = scaledTableSize(ctx, recordedTextSize(grid, cells, columns))
		if recordedSize == 0 && !nested {
			recordedSize = reducedTableSize(ctx, grid, cells)
		}
	}
	headerRows := headerRowIndexes(grid)
	rowCount := gridRowCount(grid, cells)
	plan := wholeTablePlan{mode: tableMayBreak}
	span := textSpanFor(ctx, env, grid)
	if !nested && span == spanColumn {
		plan = wholeTablePlanFor(ctx, env, grid)
	}
	// Typst repeats a table.header at column breaks as well as page breaks. In
	// a multi-column body a long table already flows across columns within a
	// page and its grid can carry the repeated head observed at page breaks;
	// repeating those rows again grows the table past the page, so only
	// single-column flow repeats the header, and a table whose repeated head was left out of its grid (withoutPagination).
	repeatHeader := env.TableDepth == 1 && plan.mode == tableMayBreak && TableBreakable(grid) &&
		(ctx.Page.Columns < 2 || span == spanPages || grid != printed) && len(headerRows) > 0 && len(headerRows) < rowCount
	scaledStrokes := plan.mode == tableSetWholeScaled
	rules, ok := gridRules(ctx, grid, cells, columns)
	grid, cells = joinRaised(grid, cells, rules, headerRows)
	var rendered string
	if ok {
		rendered, lost = ruledTable(ctx, env, grid, &cells, rules, columns, headerRows, fit, repeatHeader, scaledStrokes)
	} else {
		rendered, lost = plainTable(ctx, env, grid, cells, columns, headerRows, repeatHeader, fit)
	}
	rendered = fit.wrap(rendered)
	if recordedSize > 0 {
		rendered = "#block[#set text(size: " + text.FormatPoints(recordedSize) + "); " + rendered + "]"
	}
	// A table set whole on one page (wholeTablePlanFor, tablefit.go), else breakable.
	if wrapped := plan.wrap(ctx, env, rendered); wrapped != "" {
		return wrapped, lost
	}
	return span.wrap(ctx, rendered, recordedWidthPt(grid), tableWraps(grid, cells)), lost
}

// headerRowIndexes returns the grid's header row indexes, sorted and unique,
// ignoring negative indexes.
func headerRowIndexes(grid *paperdoc.Grid) []int {
	seen := map[int]bool{}
	rows := []int{}
	for _, raw := range grid.HeaderRows {
		row := int(raw)
		if row < 0 || seen[row] {
			continue
		}
		seen[row] = true
		rows = append(rows, row)
	}
	sort.Ints(rows)
	return rows
}

// gridRowCount is the grid's row count: its recorded row count when present,
// else the rows its cells and spans reach.
func gridRowCount(grid *paperdoc.Grid, cells []*paperdoc.Cell) int {
	count := 0
	if grid.RowCount != nil {
		count = int(*grid.RowCount)
	}
	for _, cell := range cells {
		count = max(count, ReqInt(cell.Row, "row")+ReqInt(cell.Rowspan, "rowspan"))
	}
	return count
}

// plainTable renders a grid the model records no rules for: none where the
// shape is known rule-less (or nested), else the old shape, a rule at the top
// and the bottom.
func plainTable(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int, headerRows []int, repeatHeader bool, fit *tableFitResult) (string, []string) {
	header := len(headerRows)
	defaults := tableRuleDefaultsFor(ctx, grid)
	geometry := tableGeometryFor(grid, cells, columns, env.TableDepth > 1, fit, defaults.paddingPT())
	geometry.keepSides(ctx, grid, cells)
	geometry.keepStacks(ctx, cells)
	paint := geometry.keepPaint(grid, cells)
	columnsArg, stroke := tableColumns(geometry, fit, grid, cells, columns, nil, strconv.Itoa(columns))
	alignments := strings.Join(tableAlignments(cells, columns), ", ")
	wrapRows := headerRows
	if !repeatHeader {
		wrapRows = nil
	}
	if env.TableDepth > 1 || rulesKnownAbsent(grid) {
		head := header
		if rulesKnownAbsent(grid) {
			head = 0
		}
		rows := tableRows(ctx, env, cells, columns, head, wrapRows, nil, geometry)
		return fmt.Sprintf("#table(\n  columns: %s, align: (%s,), %s\n  %s\n)", columnsArg, alignments, stroke, strings.Join(rows, "\n  ")), paint.lost
	}
	rows := tableRows(ctx, env, cells, columns, header, wrapRows, nil, geometry)
	return fmt.Sprintf("#table(\n  columns: %s, align: (%s,), %s\n  table.hline(),\n  %s\n  table.hline(),\n)", columnsArg, alignments, stroke, strings.Join(rows, "\n  ")), paint.lost
}

// ruledTable renders a grid the model recorded rules for. A double rule
// whose lines bracket an empty spacer row (a \vspace row between two \hline
// of a bottom double) arrives at adjacent boundaries: pair it and drop the
// spacer row, renumbering what stands below it (the caller's cells and header
// follow the drop).
func ruledTable(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid, cells *[]*paperdoc.Cell, rules []tableRule, columns int, headerRows []int, fit *tableFitResult, repeatHeader, scaledStrokes bool) (string, []string) {
	bars := map[int64][]innerBar{}
	if _, _, known := suppressedSides(preambleOf(grid), columns); known { // without the table's geometry a bar stays a line of its column
		rules, bars = takeInnerBars(rules)
	}
	dropped := -1
	if env.TableDepth == 1 {
		var gap float64
		whole := mergeRules(rules) // a line may be recorded in a piece for every cell
		if dropped, gap = spacerDoubleRow(whole, tableLayout(ctx, grid), *cells, printedPlaces(grid)); dropped >= 0 {
			*cells = dropSpacerRowAt(*cells, dropped)
			headerRows = adjustHeaderRows(headerRows, dropped)
			rules = pairAdjacentDoubles(whole, dropped, gap)
		}
	}
	if repeatHeader && len(headerRows) > 0 {
		rules = markOverHead(rules, headerRows[0])
	}
	defaults := tableRuleDefaultsFor(ctx, grid)
	geometry := tableGeometryFor(grid, *cells, columns, env.TableDepth > 1, fit, defaults.paddingPT())
	geometry.keepBars(bars)
	geometry.keepSides(ctx, grid, *cells)
	geometry.keepStacks(ctx, *cells)
	paint := geometry.keepPaint(grid, *cells)
	geometry.dropRow(dropped, *cells)
	cellRows := 0
	for _, cell := range *cells {
		cellRows = max(cellRows, ReqInt(cell.Row, "row")+ReqInt(cell.Rowspan, "rowspan"))
	}
	body := typstTableBodyScaled(rules, columns, cellRows, *cells, env.TableDepth > 1, env.TableDepth == 1 && TableBreakable(grid), fragmentJoinBoundaries(grid), scaledStrokes, defaults)
	body.geometry = geometry
	body.headEndsDouble = len(headerRows) > 0 && doubleUnderHead(grid, headerRows[len(headerRows)-1])
	if len(headerRows) == 0 || len(headerRows) >= max(cellRows, body.origRows) {
		repeatHeader = false
	}
	wrapRows := headerRows
	if !repeatHeader {
		wrapRows = nil
	}
	rows := tableRows(ctx, env, *cells, columns, len(headerRows), wrapRows, body, geometry)
	columnsArg, stroke := tableColumns(geometry, fit, grid, *cells, columns, body, body.columnsArg)
	alignments := strings.Join(body.alignments(tableAlignments(*cells, columns)), ", ")
	if body.rowsArg != "" {
		return fmt.Sprintf("#table(\n  columns: %s, rows: %s, align: (%s,), %s\n  %s\n)", columnsArg, body.rowsArg,
			alignments, stroke, strings.Join(rows, "\n  ")), paint.lost
	}
	return fmt.Sprintf("#table(\n  columns: %s, align: (%s,), %s\n  %s\n)", columnsArg,
		alignments, stroke, strings.Join(rows, "\n  ")), paint.lost
}

// fragmentJoinBoundaries is the set of boundaries where a native fragment
// begins (the first row of every fragment after the first). A top-side rule at
// such a boundary is the new fragment's own first line; elsewhere a top-side
// single over a bottom double is one native line attached to both cells.
func fragmentJoinBoundaries(grid *paperdoc.Grid) map[int]bool {
	joins := map[int]bool{}
	fragments, ok := grid.Extra["native_fragments"].([]any)
	if !ok {
		return joins
	}
	for _, raw := range fragments {
		fragment, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		rows, ok := fragment["rows"].([]any)
		if !ok || len(rows) == 0 {
			continue
		}
		first, ok := rows[0].(map[string]any)
		if !ok {
			continue
		}
		if row, present := first["row"]; present && row != nil {
			joins[int(rubynum.Float(row))] = true
		}
	}
	// The first fragment's start is the table's top, not a join.
	joins[0] = false
	return joins
}

// rulesKnownAbsent reports whether the grid's shape is one the model records in
// full, so an empty rule list means the author drew no rules: a rich grid (its
// rules are the layout's segments, and an empty layout is an empty list), or a
// classic grid carrying its horizontal_borders list. A grid of neither shape
// keeps the legacy top-and-bottom rules.
func rulesKnownAbsent(grid *paperdoc.Grid) bool {
	if grid.Rich() {
		return true
	}
	_, classic := grid.Extra["horizontal_borders"]
	return classic
}

// gridRules reads a grid's rules as the HTML writer reads them: the rule segments of
// the table model's layout (tablemodel.Layout.RulesFor, the segments attached to each
// cell's edges), merged back into the rules they came from. Where the layout cannot
// be built (a classic grid the model does not project, a test fixture), the grid's
// own recorded borders stand in: horizontal_borders and the cells' borders. ok is
// false where neither source records any border at all.
func gridRules(ctx *core.Ctx, grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int) (rules []tableRule, ok bool) {
	defer func() {
		if recover() != nil {
			rules, ok = nil, false
		}
	}()
	if layout := tableLayout(ctx, grid); layout != nil {
		defaults := tableRuleDefaultsFor(ctx, grid)
		if layoutRules := markInnerBars(layoutRules(layout, cells, defaults.paddingPT()), grid, layout); len(layoutRules) > 0 {
			return afterCells(onUpperRow(layoutRules, rowGaps(grid)), grid, cells, layout), true
		}
	}
	if classic := classicRules(grid, cells, columns); len(classic) > 0 {
		return classic, true
	}
	if !rulesKnownAbsent(grid) {
		if vrules := tableRuleDefaultsFor(ctx, grid).vruleFallbackRules(columns, gridRowCount(grid, cells)); len(vrules) > 0 {
			return vrules, true
		}
	}
	return nil, false
}

// boundaryAt is the cumulative layout height standing after the first y
// rows: boundary y's edge, clamped to the last recorded row edge.
func boundaryAt(edges []float64, y int) float64 {
	if y <= 0 || len(edges) == 0 {
		return 0
	}
	return edges[min(y, len(edges))-1]
}

// spacerDoubleRow finds a double rule whose two lines bracket an empty spacer
// row: two horizontal singles at adjacent boundaries whose absolute positions
// (the layout's cumulative row heights plus each segment's offset) stand one
// double-rule spacing apart. It returns the spacer row's index, or -1. The
// layout is the one gridRules already built its rules from, rebuilt here for
// its row heights; a nil layout or a pair that does not fit gives -1. Where the rows' places on the page are recorded,
// they are the positions: a row moved up over the line before it (AASTeX's deluxetable, papers5/1210) is no taller
// than what LaTeX left between the lines.
func spacerDoubleRow(rules []tableRule, layout *tablemodel.Layout, cells []*paperdoc.Cell, places map[int]printed) (int, float64) {
	if layout == nil || len(layout.RowHeights) == 0 {
		return -1, 0
	}
	edges := []float64{}
	total := 0.0
	for _, height := range layout.RowHeights {
		total += spPoints(height)
		edges = append(edges, total)
	}
	absolute := func(rule tableRule) float64 { return boundaryAt(edges, rule.y) + rule.offset }
	for index, upper := range rules {
		if !wholeSingle(upper) {
			continue
		}
		for _, lower := range rules[index+1:] {
			if !wholeSingle(lower) || lower.y != upper.y+1 || lower.start != upper.start || lower.end != upper.end ||
				lower.color != upper.color || math.Abs(lower.thickness-upper.thickness) > 0.05 {
				continue
			}
			apart := absolute(lower) - absolute(upper)
			if from, to, known := printedHeights(upper, lower, places); known {
				apart = to - from
			}
			gap := apart - upper.thickness
			if apart > 0.05 && apart <= 4.5 && gap > 0.03 && emptySpacerRow(upper.y, cells) {
				return upper.y, round2(gap)
			}
		}
	}
	return -1, 0
}

// wholeSingle reports a horizontal line that is no double rule and reaches the edges of its columns.
func wholeSingle(rule tableRule) bool {
	return rule.axis == "horizontal" && rule.style != "double" && rule.trimStart <= 0 && rule.trimEnd <= 0
}

// emptySpacerRow reports whether row holds no content and no span crossing it:
// dropping a row that carries text or is covered by a rowspan would lose or
// misalign cells.
func emptySpacerRow(row int, cells []*paperdoc.Cell) bool {
	for _, cell := range cells {
		start := ReqInt(cell.Row, "row")
		span := ReqInt(cell.Rowspan, "rowspan")
		if start == row {
			if cellHasContent(cell) || len(cell.Children) > 0 || span != 1 {
				return false
			}
			continue
		}
		if start < row && row < start+span {
			return false
		}
	}
	return true
}

// adjustHeaderRows renumbers header row indexes after a spacer row is dropped.
func adjustHeaderRows(rows []int, dropped int) []int {
	adjusted := make([]int, 0, len(rows))
	for _, row := range rows {
		switch {
		case row == dropped:
			continue
		case row > dropped:
			adjusted = append(adjusted, row-1)
		default:
			adjusted = append(adjusted, row)
		}
	}
	return adjusted
}

// pairAdjacentDoubles joins the two lines bracketing the dropped spacer row
// into one double rule at the upper boundary, and renumbers the rules below
// the dropped row.
func pairAdjacentDoubles(rules []tableRule, dropped int, gap float64) []tableRule {
	result := []tableRule{}
	paired := false
	for _, rule := range rules {
		if rule.axis == "horizontal" && !paired && rule.y == dropped+1 && rule.style != "double" &&
			pairSpacerLines(result, dropped, rule, gap) {
			paired = true
			continue
		}
		renumberBelow(&rule, dropped)
		result = append(result, rule)
	}
	return result
}

// pairSpacerLines joins rule (the lower line) into a double with the matching
// upper line already collected, reporting whether it paired.
func pairSpacerLines(result []tableRule, dropped int, rule tableRule, gap float64) bool {
	for index := range result {
		upper := &result[index]
		if upper.axis == "horizontal" && upper.y == dropped && upper.style != "double" &&
			upper.start == rule.start && upper.end == rule.end && upper.color == rule.color &&
			math.Abs(upper.thickness-rule.thickness) <= 0.05 {
			upper.style = "double"
			upper.line = upper.thickness
			upper.line2 = rule.thickness
			upper.gap = gap
			upper.thickness = round2(2*upper.thickness + gap)
			upper.offset = 0
			return true
		}
	}
	return false
}

// renumberBelow shifts a rule's row references up one past the dropped row.
func renumberBelow(rule *tableRule, dropped int) {
	if rule.axis == "horizontal" {
		if rule.y > dropped {
			rule.y--
		}
		return
	}
	if rule.start > dropped {
		rule.start--
	}
	if rule.end > dropped {
		rule.end--
	}
}

// dropSpacerRowAt removes the spacer row's cells (copies, never the document's)
// and renumbers the rows below it. Header rows are renumbered by
// adjustHeaderRows.
func dropSpacerRowAt(cells []*paperdoc.Cell, dropped int) []*paperdoc.Cell {
	kept := []*paperdoc.Cell{}
	for _, cell := range cells {
		row := ReqInt(cell.Row, "row")
		if row == dropped {
			continue
		}
		copied := *cell
		if row > dropped {
			shifted := int64(row - 1)
			copied.Row = &shifted
		}
		kept = append(kept, &copied)
	}
	return kept
}

// layoutRules reads the layout's rule segments for the grid's cells, each
// segment placed by its cell's row and column. A horizontal segment that
// stops well short of both edges of its cell is cell content (an \underline's
// ink, whose trimmed ends are the cell's padding), not a rule: dropped.
func layoutRules(layout *tablemodel.Layout, cells []*paperdoc.Cell, defaultPad ...float64) []tableRule {
	byID := map[string]*tablemodel.Cell{}
	byPlace := map[[2]int64]*tablemodel.Cell{}
	for _, cell := range layout.Model.Data.Cells {
		byID[cell.ID] = cell
		byPlace[[2]int64{cell.Row, cell.Column}] = cell
	}
	rules := []tableRule{}
	for _, cell := range cells {
		model := byID[text.PtrText(cell.ID)]
		if model == nil {
			model = byPlace[[2]int64{int64(ReqInt(cell.Row, "row")), int64(ReqInt(cell.Column, "column"))}]
		}
		if model == nil {
			continue
		}
		for _, segment := range wholeDashes(cell, layout.RulesFor(model), layout) {
			if rule, good := segmentRule(cell, segment, layout, defaultPad...); good {
				rules = append(rules, rule)
			}
		}
	}
	return rules
}

// tableLayout is the grid's tablemodel layout, or nil where the model does not
// validate it (the caller then falls back to the recorded borders).
func tableLayout(ctx *core.Ctx, grid *paperdoc.Grid) (layout *tablemodel.Layout) {
	defer func() {
		if recover() != nil {
			layout = nil
		}
	}()
	if ctx.Doc.Root == "" || !grid.Rich() {
		return nil
	}
	typed, ok := paperGridToModel(grid)
	if !ok {
		return nil
	}
	sourceNodes := ctx.Doc.Nodes
	if ctx.Doc.Document != nil {
		sourceNodes = ctx.Doc.Document.Nodes
	}
	nodeTypes := make(map[string]string, len(sourceNodes))
	for id, node := range sourceNodes {
		if node != nil {
			nodeTypes[id] = node.Type
		}
	}
	table, err := tablemodel.ReadTypedTable(typed, nodeTypes)
	if err != nil {
		return nil
	}
	layout, err = tablemodel.NewLayout(table)
	if err != nil {
		return nil
	}
	return layout
}

// segmentRule is one layout segment as a whole-column or whole-row rule: the
// segment's start and end are fractions of its cell's edge, rounded to the columns
// or rows of the cell they cover (a \cline's range, a partial vertical rule).
// Thickness is the segment's thickness in sp, in points. A horizontal segment
// also carries its edge trims in points (how far it stops short of its cell's
// edges, against the layout's column widths); one stopping well short of both
// edges is cell content, no rule.
func segmentRule(cell *paperdoc.Cell, segment tablemodel.RuleSegment, layout *tablemodel.Layout, defaultPad ...float64) (tableRule, bool) {
	row := ReqInt(cell.Row, "row")
	column := ReqInt(cell.Column, "column")
	colspan := ReqInt(cell.Colspan, "colspan")
	rowspan := ReqInt(cell.Rowspan, "rowspan")
	start, end := rubynum.Float(segment.Start), rubynum.Float(segment.End)
	rule := tableRule{
		axis:      segment.Axis,
		thickness: round2(spPoints(segment.ThicknessSP)),
		style:     segment.Look.Style,
		color:     segment.Look.Color,
		offset:    round2(spPoints(segment.OffsetSP)),
		side:      segment.Side,
	}
	if segment.Look.HasLineSP {
		rule.line = round2(spPoints(segment.Look.LineSP))
	}
	if segment.Look.HasGapSP {
		rule.gap = round2(spPoints(segment.Look.GapSP))
	}
	if rule.style == "double" && segment.Look.HasGapSP && rule.gap <= touchingPT {
		// Two lines with nothing between them are one line as thick as both.
		rule.style, rule.line, rule.gap = "", 0, 0
	}
	switch segment.Axis {
	case "horizontal":
		rule.y, rule.start, rule.end = edgeRange(row, rowspan, segment.Side == "top", column, colspan, start, end)
		if layout != nil {
			if from, to, ok := layoutHorizontalRange(layout, column, colspan, start, end); ok {
				rule.start, rule.end = from, to
			}
			rule.trimStart, rule.trimEnd = segmentTrims(layout, column, colspan, start, end, rule.start, rule.end)
		}
		// An \underline's ink stops short of both cell edges by the cell
		// padding and sits inside the cell, off its edge by the depth of
		// the text: a trimmed \cmidrule piece stops short too but stands
		// on the edge (offset of a line's half thickness).
		inside := (segment.Side == "bottom" && rule.offset < -0.5) || (segment.Side == "top" && rule.offset > 0.5)
		// A cell without padding (its trims are zero) has no ink margin to read: a rule that fills it is a rule.
		pad := max(cellPaddingPT(cell, defaultPad...)-0.5, 1.0)
		if rule.trimStart >= pad && rule.trimEnd >= pad && ((start >= 0.2 && end <= 0.8) || inside) {
			return tableRule{}, false
		}
	case "vertical":
		rule.y, rule.start, rule.end = edgeRange(column, colspan, segment.Side == "left", row, rowspan, start, end)
	default:
		return tableRule{}, false
	}
	return rule, rule.end > rule.start
}

// segmentTrims is a horizontal segment's edge trims in points. They are
// measured from the rounded column boundaries the rule actually starts and
// ends at (from/to), not from the cell's own edges: a rule beginning inside a
// spanning cell rounds to an inner column boundary, and a trim measured from
// the cell edge shifts the drawn line a full column to the right (pieceCell
// offsets it from the segment's first column). A trim is never negative: ink
// starting just before the boundary draws from the boundary.
func segmentTrims(layout *tablemodel.Layout, column, colspan int, start, end float64, from, to int) (float64, float64) {
	widths := layout.ColumnWidths
	if len(widths) < column+colspan || from < 0 || to > column+colspan {
		return 0, 0
	}
	prefix := make([]float64, column+colspan+1)
	for index := 0; index < column+colspan; index++ {
		prefix[index+1] = prefix[index] + spPoints(widths[index])
	}
	width := prefix[column+colspan] - prefix[column]
	if width <= 0 {
		return 0, 0
	}
	trimStart := round2(max(float64(start*width)+prefix[column]-prefix[from], 0))
	trimEnd := round2(max(prefix[to]-(float64(end*width)+prefix[column]), 0))
	return trimStart, trimEnd
}
