package typstsource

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
)

func reqInt(value *int64, name string) int {
	if value == nil {
		lookupFail(fmt.Sprintf("key not found: %q", name))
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
}

// table renders a grid as a Typst table carrying the rules the model records: the
// per-boundary rules (table.hline/table.vline with their column and row ranges) the
// HTML writer draws from the same segments. A grid nested in a cell keeps its own
// recorded rules but gains none: no inserted rows or columns for a double rule, and
// no rule the LaTeX does not draw. A grid the model records as rule-less (a rich
// grid, or a classic one carrying its border lists) prints no rules; only a grid
// whose shape the model does not record at all keeps the old shape (a rule at the
// top, under the head and at the bottom).
func (e *exporter) table(grid *paperdoc.Grid) string {
	if grid == nil {
		lookupFail(`key not found: "grid"`)
	}
	columns := reqInt(grid.ColumnCount, "column_count")
	cells := slices.Clone(grid.Cells)
	sort.SliceStable(cells, func(a, b int) bool {
		rowA, rowB := reqInt(cells[a].Row, "row"), reqInt(cells[b].Row, "row")
		if rowA != rowB {
			return rowA < rowB
		}
		return reqInt(cells[a].Column, "column") < reqInt(cells[b].Column, "column")
	})
	e.tableDepth++
	defer func() { e.tableDepth-- }()
	nested := e.tableDepth > 1
	var fit *tableFit
	if !nested {
		fit = e.tableFit(grid, cells, columns)
	}
	recordedSize := 0.0
	if fit == nil {
		recordedSize = e.scaledTableSize(recordedTextSize(grid, cells, columns))
	}
	header := len(grid.HeaderRows)
	rules, ok := e.gridRules(grid, cells, columns)
	var rendered string
	if ok {
		rendered = e.ruledTable(grid, &cells, rules, columns, &header, fit)
	} else {
		rendered = e.plainTable(grid, cells, columns, header, fit)
	}
	rendered = fit.wrap(rendered)
	if recordedSize > 0 {
		rendered = "#block[#set text(size: " + formatPoints(recordedSize) + "); " + rendered + "]"
	}
	// A table set whole on one page (wholeTable, tablefit.go), else breakable.
	if wrapped := e.wholeTable(grid, rendered); wrapped != "" {
		return wrapped
	}
	return rendered
}

// plainTable renders a grid the model records no rules for: none where the
// shape is known rule-less (or nested), else the old shape, a rule at the top
// and the bottom.
func (e *exporter) plainTable(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns, header int, fit *tableFit) string {
	columnsArg := strconv.Itoa(columns)
	if fit != nil {
		columnsArg = fit.columnsArg(nil)
	}
	if fit == nil {
		if arg := recordedWidthsArg(grid, cells, columns, nil); arg != "" {
			columnsArg = arg
		}
	}
	alignments := strings.Join(tableAlignments(cells, columns), ", ")
	if e.tableDepth > 1 || rulesKnownAbsent(grid) {
		head := header
		if rulesKnownAbsent(grid) {
			head = 0
		}
		rows := e.tableRows(cells, columns, head, nil)
		return fmt.Sprintf("#table(\n  columns: %s, align: (%s,), stroke: none,\n  %s\n)", columnsArg, alignments, strings.Join(rows, "\n  "))
	}
	rows := e.tableRows(cells, columns, header, nil)
	return fmt.Sprintf("#table(\n  columns: %s, align: (%s,), stroke: none,\n  table.hline(),\n  %s\n  table.hline(),\n)", columnsArg, alignments, strings.Join(rows, "\n  "))
}

// ruledTable renders a grid the model recorded rules for. A double rule
// whose lines bracket an empty spacer row (a \vspace row between two \hline
// of a bottom double) arrives at adjacent boundaries: pair it and drop the
// spacer row, renumbering what stands below it (the caller's cells and header
// follow the drop).
func (e *exporter) ruledTable(grid *paperdoc.Grid, cells *[]*paperdoc.Cell, rules []tableRule, columns int, header *int, fit *tableFit) string {
	if e.tableDepth == 1 {
		if dropped, gap := spacerDoubleRow(rules, e.tableLayout(grid)); dropped >= 0 {
			*cells, *header = dropSpacerRowAt(*cells, dropped, *header)
			rules = pairAdjacentDoubles(rules, dropped, gap)
		}
	}
	cellRows := 0
	for _, cell := range *cells {
		cellRows = max(cellRows, reqInt(cell.Row, "row")+reqInt(cell.Rowspan, "rowspan"))
	}
	body := typstTableBody(rules, columns, cellRows, *cells, e.tableDepth > 1, e.tableDepth == 1 && tableBreakable(grid), fragmentJoinBoundaries(grid))
	rows := e.tableRows(*cells, columns, *header, body)
	columnsArg := body.columnsArg
	if fit != nil {
		columnsArg = fit.columnsArg(body)
	}
	if fit == nil {
		if arg := recordedWidthsArg(grid, *cells, columns, body); arg != "" {
			columnsArg = arg
		}
	}
	alignments := strings.Join(body.alignments(tableAlignments(*cells, columns)), ", ")
	if body.rowsArg != "" {
		return fmt.Sprintf("#table(\n  columns: %s, rows: %s, align: (%s,), stroke: none,\n  %s\n)", columnsArg, body.rowsArg,
			alignments, strings.Join(rows, "\n  "))
	}
	return fmt.Sprintf("#table(\n  columns: %s, align: (%s,), stroke: none,\n  %s\n)", columnsArg,
		alignments, strings.Join(rows, "\n  "))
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
func (e *exporter) gridRules(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int) (rules []tableRule, ok bool) {
	defer func() {
		if recover() != nil {
			rules, ok = nil, false
		}
	}()
	if layout := e.tableLayout(grid); layout != nil {
		if layoutRules := layoutRules(layout, cells); len(layoutRules) > 0 {
			return layoutRules, true
		}
	}
	if classic := classicRules(grid, cells, columns); len(classic) > 0 {
		return classic, true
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
// its row heights; a nil layout or a pair that does not fit gives -1.
func spacerDoubleRow(rules []tableRule, layout *tablemodel.Layout) (int, float64) {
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
		if upper.axis != "horizontal" || upper.style == "double" || upper.trimStart > 0 || upper.trimEnd > 0 {
			continue
		}
		for _, lower := range rules[index+1:] {
			if lower.axis != "horizontal" || lower.style == "double" || lower.trimStart > 0 || lower.trimEnd > 0 {
				continue
			}
			if lower.y != upper.y+1 || lower.start != upper.start || lower.end != upper.end ||
				lower.color != upper.color || math.Abs(lower.thickness-upper.thickness) > 0.05 {
				continue
			}
			apart := absolute(lower) - absolute(upper)
			gap := apart - upper.thickness
			if apart > 0.05 && apart <= 4.5 && gap > 0.03 {
				return upper.y, round2(gap)
			}
		}
	}
	return -1, 0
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
// and renumbers the rows below it, returning the grid's header count after
// the drop.
func dropSpacerRowAt(cells []*paperdoc.Cell, dropped, header int) ([]*paperdoc.Cell, int) {
	kept := []*paperdoc.Cell{}
	for _, cell := range cells {
		row := reqInt(cell.Row, "row")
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
	if header > dropped {
		header--
	}
	return kept, header
}

// layoutRules reads the layout's rule segments for the grid's cells, each
// segment placed by its cell's row and column. A horizontal segment that
// stops well short of both edges of its cell is cell content (an \underline's
// ink, whose trimmed ends are the cell's padding), not a rule: dropped.
func layoutRules(layout *tablemodel.Layout, cells []*paperdoc.Cell) []tableRule {
	byID := map[string]*tablemodel.Cell{}
	byPlace := map[[2]int64]*tablemodel.Cell{}
	for _, cell := range layout.Model.Data.Cells {
		byID[cell.ID] = cell
		byPlace[[2]int64{cell.Row, cell.Column}] = cell
	}
	rules := []tableRule{}
	for _, cell := range cells {
		model := byID[ptrText(cell.ID)]
		if model == nil {
			model = byPlace[[2]int64{int64(reqInt(cell.Row, "row")), int64(reqInt(cell.Column, "column"))}]
		}
		if model == nil {
			continue
		}
		for _, segment := range layout.RulesFor(model) {
			if rule, good := segmentRule(cell, segment, layout); good {
				rules = append(rules, rule)
			}
		}
	}
	return rules
}

// tableLayout is the grid's tablemodel layout, or nil where the model does not
// validate it (the caller then falls back to the recorded borders).
func (e *exporter) tableLayout(grid *paperdoc.Grid) (layout *tablemodel.Layout) {
	defer func() {
		if recover() != nil {
			layout = nil
		}
	}()
	if e.root == "" || !grid.Rich() {
		return nil
	}
	nodes := map[string]any{}
	if e.document != nil {
		for id, node := range e.document.Nodes {
			if node != nil {
				nodes[id] = node.Map()
			}
		}
	} else if raw, ok := e.rawDocument()["nodes"].(map[string]any); ok {
		nodes = raw
	}
	table, _, err := tablemodel.ReadTable(e.root, grid.Map(), nodes)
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
func segmentRule(cell *paperdoc.Cell, segment tablemodel.RuleSegment, layout *tablemodel.Layout) (tableRule, bool) {
	row := reqInt(cell.Row, "row")
	column := reqInt(cell.Column, "column")
	colspan := reqInt(cell.Colspan, "colspan")
	rowspan := reqInt(cell.Rowspan, "rowspan")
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
	switch segment.Axis {
	case "horizontal":
		rule.y, rule.start, rule.end = edgeRange(row, rowspan, segment.Side == "top", column, colspan, start, end)
		if layout != nil {
			rule.trimStart, rule.trimEnd = segmentTrims(layout, column, colspan, start, end, rule.start, rule.end)
		}
		// An \underline's ink stops short of both cell edges by the cell
		// padding and sits inside the cell, off its edge by the depth of
		// the text: a trimmed \cmidrule piece stops short too but stands
		// on the edge (offset of a line's half thickness).
		inside := (segment.Side == "bottom" && rule.offset < -0.5) || (segment.Side == "top" && rule.offset > 0.5)
		// A cell without padding (its trims are zero) has no ink margin to read: a rule that fills it is a rule.
		pad := max(cellPaddingPT(cell)-0.5, 1.0)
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
	trimStart := round2(max(start*width+prefix[column]-prefix[from], 0))
	trimEnd := round2(max(prefix[to]-(end*width+prefix[column]), 0))
	return trimStart, trimEnd
}

// defaultPaddingPT is LaTeX's \tabcolsep, the cell padding where the model
// records none.
const defaultPaddingPT = 6.0

// cellPaddingPT is the cell's recorded padding on each side, in points.
func cellPaddingPT(cell *paperdoc.Cell) float64 {
	if value, ok := cell.Extra["padding_sp"]; ok {
		return spPoints(value)
	}
	return defaultPaddingPT
}

// edgeRange places one segment on its edge: the edge index is minIndex when the
// segment sits on the near side of its cell and +span past a far side, and the
// covered range is rounded to the columns or rows of the segment's cell.
func edgeRange(minIndex, span int, near bool, rangeBase, rangeSpan int, start, end float64) (int, int, int) {
	edge := minIndex
	if !near {
		edge = minIndex + span
	}
	from := rangeBase + int(math.Round(start*float64(rangeSpan)))
	to := rangeBase + int(math.Round(end*float64(rangeSpan)))
	return edge, from, to
}

func round2(points float64) float64 { return math.Round(points*100) / 100 }

// spPoints is a scaled-point measurement in points (65536 sp to the point).
func spPoints(value any) float64 { return rubynum.Float(value) / 65536.0 }

// classicRules are a grid's recorded classic borders: its horizontal_borders
// (after_row, the rule's height) and each cell's vertical borders (x and width
// within the cell, against the cell's width_sp).
func classicRules(grid *paperdoc.Grid, cells []*paperdoc.Cell, columns int) []tableRule {
	rules := []tableRule{}
	if borders, ok := grid.Extra["horizontal_borders"].([]any); ok {
		for _, entry := range borders {
			border, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			after, ok := border["after_row"].(int64)
			if !ok || after < 0 {
				continue
			}
			rules = append(rules, tableRule{
				axis: "horizontal", start: 0, end: columns, y: int(after),
				thickness: round2(spPoints(border["height"])),
			})
		}
	}
	for _, cell := range cells {
		borders, ok := cell.Extra["borders"].([]any)
		if !ok {
			continue
		}
		row := reqInt(cell.Row, "row")
		column := reqInt(cell.Column, "column")
		width := rubynum.Float(cell.Extra["width_sp"])
		for _, entry := range borders {
			border, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			y := column + reqInt(cell.Colspan, "colspan")
			if width == 0 || rubynum.Float(border["x"]) < width/2 {
				y = column
			}
			rules = append(rules, tableRule{
				axis: "vertical", start: row, end: row + reqInt(cell.Rowspan, "rowspan"), y: y,
				thickness: round2(spPoints(border["width"])),
			})
		}
	}
	return rules
}

// mergeRules deduplicates the segments (adjacent cells of one rule carry the
// same segment) and merges ranges that continue one another on one boundary.
// Two pieces that merely touch at a boundary merge only when their trims at
// the junction together stop short of the acceptance's piece gap (3.5pt here,
// its 3pt with a margin for measured noise): pieces trimmed at the junction
// (\cmidrule(lr) pieces, \cline pieces an \extracolsep separates) stay apart,
// and the right piece is marked to print below the junction's fake row.
func mergeRules(rules []tableRule) []tableRule {
	seen := map[tableRule]bool{}
	unique := []tableRule{}
	for _, rule := range rules {
		if rule.end <= rule.start || seen[rule] {
			continue
		}
		seen[rule] = true
		unique = append(unique, rule)
	}
	sort.SliceStable(unique, func(a, b int) bool {
		if unique[a].axis != unique[b].axis {
			return unique[a].axis == "horizontal"
		}
		if unique[a].y != unique[b].y {
			return unique[a].y < unique[b].y
		}
		if unique[a].start != unique[b].start {
			return unique[a].start < unique[b].start
		}
		return unique[a].end < unique[b].end
	})
	merged := []tableRule{}
	for _, rule := range unique {
		if !absorbRule(&merged, &rule) {
			merged = append(merged, rule)
		}
	}
	return pairDoubles(merged)
}

// absorbRule folds rule into the first merged rule on its track that it
// continues (overlapping or touching until the junction's trims say the
// pieces stay apart), reporting whether it was absorbed.
func absorbRule(merged *[]tableRule, rule *tableRule) bool {
	for index := range *merged {
		prev := &(*merged)[index]
		if !prev.sameTrack(*rule) || prev.start > rule.end || rule.start > prev.end {
			continue
		}
		if rule.start == prev.end && prev.trimEnd+rule.trimStart > 3.5 {
			// A trimmed junction: the pieces do not continue one another.
			continue
		}
		if rule.start < prev.start {
			prev.trimStart = rule.trimStart
		}
		if rule.end > prev.end {
			prev.trimEnd = rule.trimEnd
		}
		if prev.side != rule.side {
			prev.side = ""
		}
		prev.start = min(prev.start, rule.start)
		prev.end = max(prev.end, rule.end)
		return true
	}
	return false
}

// dropDuplicateTopSingles removes a top-side single that is one native line
// attached to both cells sharing its boundary: where the cell above carries
// the line as part of a bottom double (the single's thickness is the double's
// line), the single is that line again and prints nothing more. At a fragment
// join the top single is the next fragment's own first line and stands; the
// collision separation in typstTableBody keeps it apart from the last line
// above.
func dropDuplicateTopSingles(rules []tableRule, joins map[int]bool) []tableRule {
	kept := []tableRule{}
	for _, rule := range rules {
		if rule.axis == "horizontal" && rule.side == "top" && rule.style != "double" && !joins[rule.y] {
			duplicate := false
			for _, other := range rules {
				if other.axis == "horizontal" && other.side == "bottom" && other.style == "double" && other.y == rule.y &&
					rule.start < other.end && other.start < rule.end &&
					math.Abs(rule.thickness-doubleLine(other)) <= 0.05 {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
		}
		kept = append(kept, rule)
	}
	return kept
}

// trackKey is the identity of one printed track: axis, edge, thickness, look
// and offset. Two rules on one track continue each other's line.
type trackKey struct {
	axis      string
	edge      int
	thickness float64
	line      float64
	gap       float64
	style     string
	color     string
	offset    float64
}

func (rule tableRule) track() trackKey {
	return trackKey{
		axis: rule.axis, edge: rule.y, thickness: rule.thickness, line: rule.line,
		gap: rule.gap, style: rule.style, color: rule.color, offset: rule.offset,
	}
}

func (rule tableRule) sameTrack(other tableRule) bool { return rule.track() == other.track() }

// rowLineAt finds the trimmed piece starting at final column col.
func rowLineAt(segs []lineSeg, col int) (lineSeg, bool) {
	for _, seg := range segs {
		if seg.start == col {
			return seg, true
		}
	}
	return lineSeg{}, false
}

// rowStrokeAt finds the segment covering final column col in a fake row.
func rowStrokeAt(segs []strokeSeg, col int) (strokeSeg, bool) {
	for _, seg := range segs {
		if seg.start <= col && col < seg.end {
			return seg, true
		}
	}
	return strokeSeg{}, false
}

// colShiftBelow is how many inserted columns stand before a boundary.
func (body *tableBody) colShiftBelow(boundary int) int {
	total := 0
	for at := range body.vFake {
		if at < boundary {
			total++
		}
	}
	return total
}

func (body *tableBody) rowShiftBelow(boundary int) int {
	total := 0
	for at, stack := range body.hFake {
		if at < boundary {
			total += len(stack)
		}
	}
	return total
}

func (body *tableBody) alignments(original []string) []string {
	if len(body.vFake) == 0 {
		return original
	}
	result := []string{}
	for index, alignment := range original {
		if _, ok := body.vFake[index]; ok {
			result = append(result, "left")
		}
		result = append(result, alignment)
	}
	if _, ok := body.vFake[len(original)]; ok {
		result = append(result, "left")
	}
	return result
}

// doubleGap is the space between the two lines of a double rule, in points.
func doubleGap(rule tableRule) float64 {
	if rule.gap > 0 {
		return rule.gap
	}
	if gap := rule.thickness - 2*doubleLine(rule); gap > 0.03 {
		return round2(gap)
	}
	return 0.2
}

// doubleLine is the thickness of each line of a double rule.
func doubleLine(rule tableRule) float64 {
	if rule.line > 0 {
		return rule.line
	}
	return round2(rule.thickness * 0.35)
}

func strokeArgLine(rule tableRule) string {
	other := rule
	other.thickness = doubleLine(rule)
	other.style = ""
	return strokeArg(other)
}

// strokeArgLine2 is a double rule's second line: its own thickness where the
// source's lines differ, else the shared line thickness.
func strokeArgLine2(rule tableRule) string {
	other := rule
	if rule.line2 > 0 {
		other.thickness = rule.line2
	} else {
		other.thickness = doubleLine(rule)
	}
	other.style = ""
	return strokeArg(other)
}

func strokeArg(rule tableRule) string {
	thickness := formatPoints(rule.thickness)
	if (rule.style != "" && rule.style != "double") || rule.color != "" {
		parts := []string{"thickness: " + thickness}
		if rule.style == "dashed" || rule.style == "dotted" {
			parts = append(parts, "dash: "+strconv.Quote(rule.style))
		}
		if rule.color != "" {
			parts = append(parts, "paint: rgb("+strconv.Quote(rule.color)+")")
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	return thickness
}

func formatPoints(points float64) string {
	if points <= 0 {
		points = 0.4
	}
	text := strconv.FormatFloat(points, 'f', 2, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	return text + "pt"
}

func hlineArg(y, start, end int, stroke string) string {
	args := []string{}
	if y > 0 {
		args = append(args, fmt.Sprintf("y: %d", y))
	}
	if start != 0 || end != 0 {
		args = append(args, fmt.Sprintf("start: %d, end: %d", start, end))
	}
	args = append(args, "stroke: "+stroke)
	return "table.hline(" + strings.Join(args, ", ") + ")"
}

func vlineArg(x, start, end int, stroke string) string {
	return fmt.Sprintf("table.vline(x: %d, start: %d, end: %d, stroke: %s)", x, start, end, stroke)
}

func tableAlignments(cells []*paperdoc.Cell, columns int) []string {
	result := make([]string, columns)
	for column := range columns {
		var cell *paperdoc.Cell
		for _, item := range cells {
			if reqInt(item.Column, "column") == column && reqInt(item.Colspan, "colspan") == 1 && ptrText(item.Role) != "header" {
				cell = item
				break
			}
		}
		if cell == nil {
			for _, item := range cells {
				if reqInt(item.Column, "column") == column {
					cell = item
					break
				}
			}
		}
		alignment := ""
		if cell != nil {
			alignment = prefix(ptrText(cell.Alignment), 1)
		}
		found, ok := cellAlignments[alignment]
		if !ok {
			found = "left"
		}
		result[column] = found
	}
	return result
}

// rowGroups groups a grid's cells by row, in row order, and the row count the
// spans reach.
func rowGroups(cells []*paperdoc.Cell) (map[int][]*paperdoc.Cell, []int, int) {
	groups := map[int][]*paperdoc.Cell{}
	order := []int{}
	maxRow := 0
	for _, cell := range cells {
		row := reqInt(cell.Row, "row")
		if _, ok := groups[row]; !ok {
			order = append(order, row)
		}
		groups[row] = append(groups[row], cell)
		maxRow = max(maxRow, row+reqInt(cell.Rowspan, "rowspan"))
	}
	sort.Ints(order)
	return groups, order, maxRow
}

// tableRows writes the grid's rows, with the body's rule lines before the row each
// stands at and its inserted empty rows and columns in their places. A nil body
// writes the rows bare (the no-rule shape, header rule included by the caller).
func (e *exporter) tableRows(cells []*paperdoc.Cell, columns, header int, body *tableBody) []string {
	groups, order, maxRow := rowGroups(cells)
	if body == nil {
		return e.bareRows(groups, order, columns, header)
	}
	return e.ruledRows(groups, columns, maxRow, body)
}

// bareRows is the no-rule shape: each row's cells, padded to the column count,
// with a rule under the header rows.
func (e *exporter) bareRows(groups map[int][]*paperdoc.Cell, order []int, columns, header int) []string {
	covered := map[int]int{}
	lines := []string{}
	for _, row := range order {
		used := covered[row]
		for _, cell := range groups[row] {
			used += reqInt(cell.Colspan, "colspan")
		}
		for _, cell := range groups[row] {
			for offset := 1; offset < reqInt(cell.Rowspan, "rowspan"); offset++ {
				covered[row+offset] += reqInt(cell.Colspan, "colspan")
			}
		}
		parts := []string{}
		for _, cell := range groups[row] {
			parts = append(parts, e.tableCell(cell))
		}
		for range max(columns-used, 0) {
			parts = append(parts, "[]")
		}
		line := strings.Join(parts, ", ")
		if row == header && header > 0 {
			lines = append(lines, "table.hline(),\n  "+line+",")
		} else {
			lines = append(lines, line+",")
		}
	}
	return lines
}

// origOfFinal is the original row a final row holds: the inserted rows stand
// before the rows they follow.
func (body *tableBody) origOfFinal(final int) int {
	row := final
	for at := range body.fakeRows {
		if at < final {
			row--
		}
	}
	return row
}

// ruledRows sweeps the final rows of a ruled table: its rule lines, its inserted
// empty rows, and each original row with its inserted columns and the parts of
// rowspans from above left to the cells that cover them.
func (e *exporter) ruledRows(groups map[int][]*paperdoc.Cell, columns, maxRow int, body *tableBody) []string {
	origRows := max(maxRow, body.origRows)
	coveredBy := map[int][][2]int{} // final row -> covered original column intervals
	lines := []string{}
	for final := 0; final <= body.finalRows; final++ {
		for _, line := range body.before[final] {
			lines = append(lines, line+",")
		}
		if final == body.finalRows {
			break
		}
		if body.fakeRows[final] {
			// A cell Typst would place in a column a rowspan from above covers
			// spills the row's remaining cells into later rows; emit only the
			// uncovered columns, and nothing when a span covers them all.
			if line := fakeRowLine(body, final, coveredBy[final]); line != "" {
				lines = append(lines, line+",")
			}
			continue
		}
		row := body.origOfFinal(final)
		if row >= origRows {
			continue
		}
		// A row every column of which a rowspan from above covers prints no cells: an empty
		// entry would be a bare comma (papers6/0496: a second header row under \multirow cells).
		if cells := e.ruledRow(groups[row], coveredBy[final], columns, body, final, coveredBy); cells != "" {
			lines = append(lines, cells+",")
		}
	}
	return lines
}

// fakeRowLine is one inserted empty row: a plain empty cell per final column
// a rowspan from above does not cover (covered intervals are in original
// columns), or a stroked empty cell where the stroke scheme puts a rule piece
// on this row. It returns "" when a span covers every column: emitting a cell
// for a covered column would spill the row's cells into later rows.
func fakeRowLine(body *tableBody, final int, covered [][2]int) string {
	finalCovered := make([][2]int, 0, len(covered))
	for _, span := range covered {
		finalCovered = append(finalCovered, [2]int{span[0] + body.colShiftBelow(span[0]), span[1] + body.colShiftBelow(span[1])})
	}
	parts := []string{}
	for col := 0; col < body.finalCols; col++ {
		if spanCovers(col, finalCovered, false) {
			continue
		}
		if seg, ok := rowLineAt(body.rowLines[final], col); ok {
			parts = append(parts, pieceCell(seg))
			col = seg.end - 1
			continue
		}
		if seg, ok := rowStrokeAt(body.rowStrokes[final], col); ok {
			parts = append(parts, "table.cell(stroke: ("+seg.side+": "+seg.stroke+"))[ ]")
		} else {
			parts = append(parts, "[]")
		}
	}
	return strings.Join(parts, ", ")
}

// ruledRow is one original row as final cells: inserted columns as empty cells,
// rowspans from above skipped (their own cell covers them), and a spanning
// cell widened over the inserted columns inside it.
func (e *exporter) ruledRow(cells []*paperdoc.Cell, covered [][2]int, columns int, body *tableBody, final int, coveredBy map[int][][2]int) string {
	present := presentCells(cells, final, coveredBy)
	parts := []string{}
	for column := 0; column < columns; column++ {
		part, last, emitted := e.rowColumn(column, present, covered, body)
		if emitted {
			parts = append(parts, part)
		}
		column = last
	}
	if _, ok := body.vFake[columns]; ok {
		parts = append(parts, "[]")
	}
	return strings.Join(parts, ", ")
}

// presentCells indexes a row's cells by column and records the column ranges
// their rowspans cover in the rows below.
func presentCells(cells []*paperdoc.Cell, final int, coveredBy map[int][][2]int) map[int]*paperdoc.Cell {
	present := map[int]*paperdoc.Cell{}
	for _, cell := range cells {
		start := reqInt(cell.Column, "column")
		present[start] = cell
		for offset := 1; offset < reqInt(cell.Rowspan, "rowspan"); offset++ {
			coveredBy[final+offset] = append(coveredBy[final+offset], [2]int{start, start + reqInt(cell.Colspan, "colspan")})
		}
	}
	return present
}

// spanCovers reports whether column lies in one of the covered spans; strictly
// inside them when interior, at their start otherwise.
func spanCovers(column int, covered [][2]int, interior bool) bool {
	for _, span := range covered {
		if span[0] <= column && column < span[1] && (!interior || span[0] < column) {
			return true
		}
	}
	return false
}

// rowColumn is one original column of a ruled row as final cells: an inserted
// column as an empty cell, a present cell widened over the inserted columns
// inside it, a column covered from above skipped, else an empty cell. last is
// the column the sweep continues from.
func (e *exporter) rowColumn(column int, present map[int]*paperdoc.Cell, covered [][2]int, body *tableBody) (string, int, bool) {
	parts := []string{}
	if _, ok := body.vFake[column]; ok && !spanCovers(column, covered, true) {
		parts = append(parts, "[]")
	}
	if cell, ok := present[column]; ok {
		extra := 0
		for at := range body.vFake {
			if column < at && at < column+reqInt(cell.Colspan, "colspan") {
				extra++
			}
		}
		stroke := ""
		if cell.ID != nil {
			stroke = body.cellStrokes[*cell.ID]
		}
		parts = append(parts, e.tableCellSpan(cell, extra, stroke))
		return strings.Join(parts, ", "), column + reqInt(cell.Colspan, "colspan") - 1, true
	}
	if spanCovers(column, covered, false) {
		return strings.Join(parts, ", "), column, len(parts) > 0
	}
	parts = append(parts, "[]")
	return strings.Join(parts, ", "), column, true
}

func (e *exporter) tableCellSpan(cell *paperdoc.Cell, extraCols int, bottomStroke string) string {
	// The cell's text opens its content block: a line-start marker there is markup, and an
	// anchor before it ends with ">", putting the marker mid-line, so protect the text
	// itself before any anchors are prepended (slides/0018).
	text := protectStart(e.nested(func() string { return e.cellText(cell) }))
	if cell.ID != nil {
		text = e.anchorsOf(e.labelsByTarget[*cell.ID], "") + text
	}
	spans := []string{}
	if bottomStroke != "" {
		spans = append(spans, "stroke: (bottom: "+bottomStroke+")")
	}
	if colspan := reqInt(cell.Colspan, "colspan") + extraCols; colspan > 1 {
		spans = append(spans, fmt.Sprintf("colspan: %d", colspan))
	}
	if rowspan := reqInt(cell.Rowspan, "rowspan"); rowspan > 1 {
		spans = append(spans, fmt.Sprintf("rowspan: %d", rowspan))
	}
	if len(spans) == 0 {
		return "[" + text + "]"
	}
	return "table.cell(" + strings.Join(spans, ", ") + ")[" + text + "]"
}

func (e *exporter) tableCell(cell *paperdoc.Cell) string {
	return e.tableCellSpan(cell, 0, "")
}
