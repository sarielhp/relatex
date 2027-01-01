package typsttables

import (
	"cmp"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Classic and merged table rules, geometry helpers, stroke formatting and cell emission.

// defaultPaddingPT is LaTeX's \tabcolsep, the cell padding where the model
// records none.
const defaultPaddingPT = 6.0

// cellPaddingPT is the cell's recorded padding on each side, in points, falling
// back to defaultPad (the document's \tabcolsep when observed, else 6pt).
func cellPaddingPT(cell *paperdoc.Cell, defaultPad ...float64) float64 {
	if value, ok := cell.Extra["padding_sp"]; ok {
		return spPoints(value)
	}
	if len(defaultPad) > 0 && defaultPad[0] >= 0 {
		return defaultPad[0]
	}
	return defaultPaddingPT
}

// tableRuleDefaults holds observed LaTeX table rule and padding dimensions in
// points, preferring per-table preamble metadata over document page.geometry
// registers and falling back to zero when absent (older probes).
type tableRuleDefaults struct {
	tabColSepPT     float64
	hasTabColSep    bool
	ruleWidthPT     float64
	doubleRuleSepPT float64
	heavyRulePT     float64
	lightRulePT     float64
	cmidRulePT      float64
	vrules          []int64
}

func tableRuleDefaultsFor(ctx *core.Ctx, grid *paperdoc.Grid) tableRuleDefaults {
	var d tableRuleDefaults
	if ctx != nil && ctx.Doc.Document != nil && ctx.Doc.Document.PageGeometry != nil {
		d = d.applyPageGeometry(ctx.Doc.Document.PageGeometry)
	}
	if grid != nil && grid.Extra != nil {
		d = d.applyGridExtra(grid.Extra)
	}
	return d
}

func (d tableRuleDefaults) applyPageGeometry(pg *paperdoc.PageGeometry) tableRuleDefaults {
	if pg.TabColSepSP != nil && *pg.TabColSepSP >= 0 {
		d.tabColSepPT, d.hasTabColSep = spPoints(*pg.TabColSepSP), true
	}
	setPositiveSP(&d.ruleWidthPT, pg.ArrayRuleWidthSP)
	setPositiveSP(&d.doubleRuleSepPT, pg.DoubleRuleSepSP)
	setPositiveSP(&d.heavyRulePT, pg.HeavyRuleWidthSP)
	setPositiveSP(&d.lightRulePT, pg.LightRuleWidthSP)
	setPositiveSP(&d.cmidRulePT, pg.CmidRuleWidthSP)
	return d
}

func (d tableRuleDefaults) applyGridExtra(extra map[string]any) tableRuleDefaults {
	if v, ok := extra["rule_width_sp"].(int64); ok && v > 0 {
		d.ruleWidthPT = spPoints(v)
	}
	if v, ok := extra["double_rule_sep_sp"].(int64); ok && v > 0 {
		d.doubleRuleSepPT = spPoints(v)
	}
	if bt, ok := extra["booktabs_rules"].(map[string]any); ok {
		if parsed := tablemodel.DecodeBooktabsRules(bt); parsed != nil {
			setPositiveSP(&d.heavyRulePT, parsed.HeavyRuleWidthSP)
			setPositiveSP(&d.lightRulePT, parsed.LightRuleWidthSP)
			setPositiveSP(&d.cmidRulePT, parsed.CmidRuleWidthSP)
		}
	}
	if nums, _, ok := strictIntList(extra, "vrules"); ok && len(nums) > 0 {
		d.vrules = nums
	}
	return d
}

func setPositiveSP(dst *float64, sp *int64) {
	if sp != nil && *sp > 0 {
		*dst = spPoints(*sp)
	}
}

func (d tableRuleDefaults) paddingPT() float64 {
	if d.hasTabColSep {
		return d.tabColSepPT
	}
	return defaultPaddingPT
}

// vruleFallbackRules synthesizes vertical rules from observed preamble vrules
// when a non-rich table carries no painted rule segments.
func (d tableRuleDefaults) vruleFallbackRules(columns, rowCount int) []tableRule {
	if len(d.vrules) != columns+1 || rowCount <= 0 {
		return nil
	}
	thickness := 0.4
	if d.ruleWidthPT > 0 {
		thickness = round2(d.ruleWidthPT)
	}
	var rules []tableRule
	for col, count := range d.vrules {
		switch {
		case count == 1:
			rules = append(rules, tableRule{axis: "vertical", start: 0, end: rowCount, y: col, thickness: thickness})
		case count >= 2:
			gap := 2.0
			if d.doubleRuleSepPT > 0 {
				gap = round2(d.doubleRuleSepPT)
			}
			rules = append(rules, tableRule{
				axis: "vertical", start: 0, end: rowCount, y: col, style: "double",
				line: thickness, line2: thickness, gap: gap, thickness: round2(2*thickness + gap),
			})
		}
	}
	return rules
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
func spPoints(value any) float64 { return float64(rubynum.Float(value) / 65536.0) }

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
		row := ReqInt(cell.Row, "row")
		column := ReqInt(cell.Column, "column")
		width := rubynum.Float(cell.Extra["width_sp"])
		for _, entry := range borders {
			border, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			y := column + ReqInt(cell.Colspan, "colspan")
			if width == 0 || rubynum.Float(border["x"]) < width/2 {
				y = column
			}
			rules = append(rules, tableRule{
				axis: "vertical", start: row, end: row + ReqInt(cell.Rowspan, "rowspan"), y: y,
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

// fakeRowsInSpan is how many inserted hFake rows fall inside the original rows
// [row, row+rowspan) (inserted rows before row or after its last row do not).
func (body *tableBody) fakeRowsInSpan(row, rowspan int) int {
	total := 0
	for at, stack := range body.hFake {
		if row < at && at < row+rowspan {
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
func doubleGap(rule tableRule, fallbackSepPT ...float64) float64 {
	if rule.gap > 0 {
		return rule.gap
	}
	if len(fallbackSepPT) > 0 && fallbackSepPT[0] > 0 {
		return round2(fallbackSepPT[0])
	}
	if gap := rule.thickness - 2*doubleLine(rule); gap > 0.03 {
		return round2(gap)
	}
	return 0.2
}

// doubleLine is the thickness of each line of a double rule.
func doubleLine(rule tableRule, fallbackRulePT ...float64) float64 {
	if rule.line > 0 {
		return rule.line
	}
	if len(fallbackRulePT) > 0 && fallbackRulePT[0] > 0 && fallbackRulePT[0]*2 < rule.thickness {
		return round2(fallbackRulePT[0])
	}
	return round2(rule.thickness * 0.35)
}

func strokeArgLineScaled(rule tableRule, scaled bool, fallbackRulePT ...float64) string {
	other := rule
	other.thickness = doubleLine(rule, fallbackRulePT...)
	other.style = ""
	return strokeArgScaled(other, scaled)
}

// strokeArgLine2Scaled is a double rule's second line: its own thickness where
// the source's lines differ, else the shared line thickness.
func strokeArgLine2Scaled(rule tableRule, scaled bool, fallbackRulePT ...float64) string {
	other := rule
	if rule.line2 > 0 {
		other.thickness = rule.line2
	} else {
		other.thickness = doubleLine(rule, fallbackRulePT...)
	}
	other.style = ""
	return strokeArgScaled(other, scaled)
}

// strokeArgScaled formats a rule's stroke; a scaled whole table multiplies
// its thickness by relatex-rule-scale so the uniform scale's shrink is undone.
func strokeArgScaled(rule tableRule, scaled bool) string {
	thickness := text.FormatPoints(rule.thickness)
	if scaled {
		thickness += " * relatex-rule-scale"
	}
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

func (body *tableBody) strokeArg(rule tableRule) string {
	return strokeArgScaled(rule, body.strokeScale)
}

func (body *tableBody) strokeArgLine(rule tableRule) string {
	return strokeArgLineScaled(rule, body.strokeScale, body.defaults.ruleWidthPT)
}

func (body *tableBody) strokeArgLine2(rule tableRule) string {
	return strokeArgLine2Scaled(rule, body.strokeScale, body.defaults.ruleWidthPT)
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
			if ReqInt(item.Column, "column") == column && ReqInt(item.Colspan, "colspan") == 1 && text.PtrText(item.Role) != "header" {
				cell = item
				break
			}
		}
		if cell == nil {
			for _, item := range cells {
				if ReqInt(item.Column, "column") == column {
					cell = item
					break
				}
			}
		}
		alignment := ""
		if cell != nil {
			alignment = text.Prefix(text.PtrText(cell.Alignment), 1)
		}
		found, ok := markup.CellAlignments[alignment]
		if !ok {
			found = "left"
		}
		result[column] = found
	}
	return result
}

// emptyCellArg is a placeholder cell: its row's recorded model height as a box
// when the model records one, else Typst's plain empty cell.
func emptyCellArg(geometry *tableGeometry, row int) string {
	if box := geometry.rowBox(row); box != "" {
		return "[" + box + "]"
	}
	return "[]"
}

// rowColumn is one original column of a ruled row as final cells: an inserted
// column as an empty cell, a present cell widened over the inserted columns
// inside it, a column covered from above skipped, else an empty cell. last is
// the column the sweep continues from.
func rowColumn(ctx *core.Ctx, env core.Env, column, row int, present map[int]*paperdoc.Cell, covered [][2]int, body *tableBody) (string, int, bool) {
	parts := []string{}
	if _, ok := body.vFake[column]; ok && !spanCovers(column, covered, true) {
		parts = append(parts, vFakeCellArg(body, row, column))
	}
	if cell, ok := present[column]; ok {
		extra := 0
		for at := range body.vFake {
			if column < at && at < column+ReqInt(cell.Colspan, "colspan") {
				extra++
			}
		}
		extraRows := 0
		if rowspan := ReqInt(cell.Rowspan, "rowspan"); rowspan > 1 {
			extraRows = body.fakeRowsInSpan(row, rowspan)
		}
		stroke := ""
		if cell.ID != nil {
			stroke = body.cellStrokes[*cell.ID]
		}
		parts = append(parts, tableCellSpan(ctx, env, cell, extra, extraRows, stroke, body.geometry))
		return strings.Join(parts, ", "), column + ReqInt(cell.Colspan, "colspan") - 1, true
	}
	if spanCovers(column, covered, false) {
		return strings.Join(parts, ", "), column, len(parts) > 0
	}
	parts = append(parts, emptyCellArg(body.geometry, row))
	return strings.Join(parts, ", "), column, true
}

func tableCellSpan(ctx *core.Ctx, env core.Env, cell *paperdoc.Cell, extraCols, extraRows int, bottomStroke string, geometry *tableGeometry) string {
	fill := cmp.Or(geometry.cellColour(cell), contrast.CellFillOf(cell))
	if fill != "" {
		env.Ground = fill
	}
	// The cell's text opens its content block: a line-start marker there is markup, and an
	// anchor before it ends with ">", putting the marker mid-line, so protect the text
	// itself before any anchors are prepended (slides/0018).
	content := text.ProtectStart(ctx.Scope.Nested(func() string { return geometry.cellMarkup(ctx, env, cell) }))
	content = geometry.dressed(cell, content)
	if cell.ID != nil {
		content = ctx.Labels.AnchorsOf(ctx.Labels.Of(*cell.ID), "") + content
	}
	spans := []string{}
	if bottomStroke != "" {
		spans = append(spans, "stroke: (bottom: "+bottomStroke+")")
	}
	if fill != "" { // \cellcolor, \rowcolor, \columncolor, tabularray's
		spans = append(spans, "fill: rgb("+strconv.Quote(fill)+")")
	}
	if colspan := ReqInt(cell.Colspan, "colspan") + extraCols; colspan > 1 {
		spans = append(spans, fmt.Sprintf("colspan: %d", colspan))
	}
	if rowspan := ReqInt(cell.Rowspan, "rowspan") + extraRows; rowspan > 1 {
		spans = append(spans, fmt.Sprintf("rowspan: %d", rowspan))
	}
	if align := geometry.alignArg(cell); align != "" {
		spans = append(spans, "align: "+align)
	}
	if geometry != nil {
		if inset := geometry.cellInsetArg(cell); inset != "" {
			spans = append(spans, "inset: "+inset)
		}
	}
	if len(spans) == 0 {
		return "[" + content + "]"
	}
	return "table.cell(" + strings.Join(spans, ", ") + ")[" + content + "]"
}

// TableCell renders one grid cell.
func TableCell(ctx *core.Ctx, env core.Env, cell *paperdoc.Cell) string {
	return tableCellSpan(ctx, env, cell, 0, 0, "", nil)
}
