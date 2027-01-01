package tables

import (
	"fmt"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"math"
	"slices"
)

func (e *rich) checkRows(rows []*NativeRow) {
	for _, row := range rows {
		roles := []string{}
		for _, entry := range row.Cells {
			if !equalValues(e.cell(entry.Cell).Row, row.LogicalRow) {
				fail("Native row differs from executed cell row")
			}
		}
		for _, entry := range row.Cells {
			if role := e.role(entry.Cell); !slices.Contains(roles, role) {
				roles = append(roles, role)
			}
		}
		if len(roles) != 1 {
			fail("Native row mixes table section roles")
		}
	}
}

func (e *rich) gridCell(entry *NativeRowCell, logical []any, content map[string][]*Span) *GridCell {
	declaration := e.cell(entry.Cell)
	kind := declaration.Kind
	id := declaration.ID
	vertical := declaration.VerticalAlign
	// A \multirow in a paragraph column says itself where it stands in its rows.
	if alignment, ok := paragraphAlignments[kind]; ok && asInt(declaration.Rowspan) == 1 {
		vertical = alignment
	}
	var rowIndex int64
	for index, num := range logical {
		if equalValues(num, declaration.Row) {
			rowIndex = int64(index)
			break
		}
	}
	cellContent := []*Span{}
	if spans, ok := content[key(id)]; ok {
		cellContent = spans
	}
	cell := &GridCell{
		ID:            "cell-" + tablemodel.Inspect(id),
		Row:           rowIndex,
		Column:        asInt(sub(declaration.Column, int64(1))),
		Rowspan:       asInt(declaration.Rowspan),
		Colspan:       asInt(declaration.Colspan),
		Alignment:     alignments[kind],
		VerticalAlign: vertical,
		WidthSP:       wholeSP(entry.Width),
		HeightSP:      wholeSP(entry.Height),
		DepthSP:       wholeSP(entry.Depth),
		SourceCell:    id,
		HasSourceCell: true,
		Wrap:          paragraphKind(kind) || e.wrapsInTeX(declaration),
		PaddingSP:     declaration.PaddingSP,
		Role:          e.role(id),
		Content:       cellContent,
	}
	if lists, ok := e.cellLists[key(id)]; ok {
		cell.Lists = lists
	}
	if blocks, ok := e.cellBlockList[key(id)]; ok {
		cell.Blocks = blocks
	}
	return cell
}

// wholeSP is a measured size as whole scaled points: stretched glue (tabularx, \extracolsep{\fill})
// leaves a cell a fractional width, and the grid schema holds integers.
func wholeSP(value any) any {
	if fraction, ok := value.(canonjson.Float); ok {
		return int64(math.Round(float64(fraction)))
	}
	return value
}

// sections is each section role's logical row indices, sorted.
func (e *rich) sections(rows []*NativeRow, logical []any) map[string][]any {
	result := map[string][]any{}
	for index, num := range logical {
		role := e.role(e.firstCell(rows, num))
		result[role] = append(result[role], int64(index))
	}
	for role, indices := range result {
		result[role] = tablemodel.SortValues(indices)
	}
	return result
}

// collapseCoveredCells drops the placeholder cells inside another cell's span.
func collapseCoveredCells(cells []*GridCell) []*GridCell {
	sorted := slices.Clone(cells)
	slices.SortStableFunc(sorted, func(a, b *GridCell) int {
		if a.Row != b.Row {
			return compareNumbers(a.Row, b.Row)
		}
		return compareNumbers(a.Column, b.Column)
	})
	occupied := map[string]bool{}
	result := []*GridCell{}
	for _, cell := range sorted {
		if occupied[key(cell.Row, cell.Column)] {
			if hasContent(cell) {
				fail("Spanned placeholder contains independent content")
			}
			continue
		}
		markCellOccupied(occupied, cell)
		result = append(result, cell)
	}
	return result
}

func markCellOccupied(occupied map[string]bool, cell *GridCell) {
	for y := cell.Row; y < cell.Row+cell.Rowspan; y++ {
		for x := cell.Column; x < cell.Column+cell.Colspan; x++ {
			if occupied[key(y, x)] {
				fail("Overlapping executed rich table spans")
			}
			occupied[key(y, x)] = true
		}
	}
}

// missingCells: a row may end before the last column (a & b \\ in a three-column table);
// its remaining positions are empty cells with no native counterpart.
func missingCells(cells []*GridCell, rowCount int64, boundaries []int64) []*GridCell {
	columns := int64(len(boundaries) - 1)
	occupied := map[string]bool{}
	for _, cell := range cells {
		for y := cell.Row; y < cell.Row+cell.Rowspan; y++ {
			for x := cell.Column; x < cell.Column+cell.Colspan; x++ {
				occupied[key(y, x)] = true
			}
		}
	}
	result := []*GridCell{}
	for y := range rowCount {
		for x := range columns {
			if occupied[key(y, x)] {
				continue
			}
			result = append(result, emptyCell(cells, y, x, boundaries))
		}
	}
	return result
}

func emptyCell(cells []*GridCell, y, x int64, boundaries []int64) *GridCell {
	row := []*GridCell{}
	for _, cell := range cells {
		if cell.Row == y && cell.Rowspan == 1 {
			row = append(row, cell)
		}
	}
	role := "body"
	if len(row) > 0 && row[0].Role != "" {
		role = row[0].Role
	}
	heights, depths := make([]any, 0, len(row)), make([]any, 0, len(row))
	for _, cell := range row {
		heights = append(heights, cell.HeightSP)
		depths = append(depths, cell.DepthSP)
	}
	orZero := func(value any) any {
		if value == nil {
			return int64(0)
		}
		return value
	}
	return &GridCell{
		ID: fmt.Sprintf("cell-empty-%d-%d", y, x), Row: y, Column: x, Rowspan: 1, Colspan: 1,
		Alignment: "l", VerticalAlign: "top", WidthSP: max(boundaries[x+1]-boundaries[x], 1),
		HeightSP: orZero(maximum(heights)), DepthSP: orZero(maximum(depths)),
		Wrap: false, PaddingSP: int64(0), Role: role, Content: []*Span{},
	}
}

// columnBoundaries: a boundary is where the cells of a column start; stretched glue between
// columns (tabular* with \extracolsep{\fill}) belongs to the column before it. The last
// boundary, or one no cell starts at, is where cells end.
func (e *rich) columnBoundaries(anchors []*NativeRowCell, columns int64, noalign map[string]bool) []int64 {
	starts := map[int64][]any{}
	ends := map[int64][]any{}
	hasRegular := slices.ContainsFunc(anchors, func(entry *NativeRowCell) bool { return !noalign[key(entry.Cell)] })
	for _, entry := range anchors {
		if hasRegular && noalign[key(entry.Cell)] {
			continue
		}
		cell := e.cell(entry.Cell)
		column := asInt(cell.Column) - 1
		starts[column] = append(starts[column], entry.Left)
		end := column + asInt(cell.Colspan)
		ends[end] = append(ends[end], add(entry.Left, entry.Width))
	}
	result := make([]int64, 0, columns+1)
	for column := int64(0); column <= columns; column++ {
		observed, started := starts[column]
		if column >= columns || !started {
			observed = ends[column]
		}
		if len(observed) == 0 {
			// Nothing starts or ends there and a spanning cell crosses it in every row: the print
			// shows no such boundary. The column before it has no width of its own (one scaled
			// point, as orderedBoundaries and dropHiddenColumns expect); a rule printed inside the
			// spanning cells still fails in cutAtCrossingRules.
			if column == 0 || column >= columns {
				fail("Unobserved native column boundary")
			}
			result = append(result, result[column-1]+1)
			continue
		}
		if number(maximum(observed))-number(minimum(observed)) > 2 {
			fail("Inconsistent native column boundary")
		}
		result = append(result, fdivRound(tablemodel.Sum(observed), len(observed)))
	}
	return orderedBoundaries(result, starts)
}

// orderedBoundaries keeps the boundaries strictly increasing. A declared column no cell starts
// in, crossed only by wider spans, can have no width at all (deluxetable's {cccccccc} over seven
// filled columns; fifth cohort 1210): it measures one scaled point, as dropHiddenColumns expects.
func orderedBoundaries(result []int64, starts map[int64][]any) []int64 {
	for index := 1; index < len(result); index++ {
		_, started := starts[int64(index-1)]
		// A spanning cell wider than the columns it spans (\multicolumn{3}{p{6cm}} under a row of five
		// cells, columns six and seven printed nowhere) ends within a scaled point of the boundary
		// before the empty columns, which were already given one scaled point each (papers6/0538).
		if gap := result[index-1] - result[index]; !started && gap >= 0 && gap <= 2 {
			result[index] = result[index-1] + 1
		}
		if result[index-1] >= result[index] {
			fail("Invalid native column order")
		}
	}
	return result
}

// fragments is the table's native rows, glyphs and rules, page by page.
func (e *rich) fragments(table any, rows []*NativeRow, logical []any) []*NativeFragment {
	byPage := map[string][]*NativeRow{}
	pages := []any{}
	for _, row := range rows {
		page := row.Page
		if _, ok := byPage[key(page)]; !ok {
			pages = append(pages, page)
		}
		byPage[key(page)] = append(byPage[key(page)], row)
	}
	result := make([]*NativeFragment, 0, len(pages))
	inks := e.ruleInks()
	for _, page := range pages {
		glyphs, rules := e.pageGlyphsAndRules(table, page, inks)
		entries := make([]*NativeRow, 0, len(byPage[key(page)]))
		for _, entry := range byPage[key(page)] {
			cp := *cloneNativeRow(entry)
			cp.RowIndex = nil
			cp.inFragment = true
			for index, num := range logical {
				if equalValues(num, entry.LogicalRow) {
					idx := int64(index)
					cp.RowIndex = &idx
					break
				}
			}
			entries = append(entries, &cp)
		}
		result = append(result, &NativeFragment{Page: page, Rows: entries, Glyphs: glyphs, Rules: rules})
	}
	return result
}

func (e *rich) pageGlyphsAndRules(table, page any, inks map[string]string) ([]NativeGlyph, []*NativeRule) {
	glyphs := []NativeGlyph{}
	rules := []*NativeRule{}
	for _, event := range e.events {
		if !equalValues(event.Table, table) || !equalValues(event.Page, page) {
			continue
		}
		switch event.Type {
		case "rule":
			rules = append(rules, ruleWithColor(event.Rule, inks))
		case "glyphs":
			for _, glyph := range event.Glyphs {
				glyphs = append(glyphs, cloneNativeGlyph(glyph))
			}
		}
	}
	return glyphs, rules
}

func ruleWithColor(rule *NativeRule, inks map[string]string) *NativeRule {
	cp := cloneNativeRule(rule)
	cp.Owner, cp.HasOwner = nil, false
	cp.Slot, cp.HasSlot = nil, false
	cp.Color, cp.HasColor = "", false
	if color, painted := inks[key(rule.Owner, rule.Slot)]; painted && rule.Cell == nil {
		cp.Color, cp.HasColor = color, true
	} else if own := paintedColor(rule); own != "" {
		cp.Color, cp.HasColor = own, true
	}
	return cp
}

// paintedColor is the colour the collector read where it painted a rule with no rule_paint record (a table's running
// vertical rules have no flow slot), #rrggbb. Black is the default and is not recorded; a cell's fill is the cell's.
func paintedColor(rule *NativeRule) string {
	if !rule.HasColor || rule.Cell != nil || rule.Color == "#000000" {
		return ""
	}
	return rule.Color
}

// ruleInks is the ink of each rule the collector painted in a colour (rule_paint: its fill, #rrggbb), by its flow owner
// and slot; black is recorded only for the ground of a black box. A rule whose records name two inks has none (it stays
// unbound).
func (e *rich) ruleInks() map[string]string {
	if e.ruleColors != nil {
		return e.ruleColors
	}
	inks, conflicts := map[string]string{}, map[string]bool{}
	for _, paint := range e.rulePaints {
		name := key(paint.Owner, paint.Slot)
		if known, seen := inks[name]; seen && known != paint.Color {
			conflicts[name] = true
		}
		inks[name] = paint.Color
	}
	for name, color := range inks {
		if color == "" || conflicts[name] {
			delete(inks, name)
		}
	}
	e.ruleColors = inks
	return inks
}

// wrapsInTeX is true where TeX itself broke the cell's text over lines: a minipage or parbox cell in an
// l, c or r column has a definite width in TeX, so its text wraps in the browser as well. Lines are
// glyph rows of the cell's largest size at least 0.9 of that size apart (scripts sit closer).
func (e *rich) wrapsInTeX(declaration *CellDecl) bool {
	table, id := declaration.Table, declaration.ID
	var lines []float64
	biggest := 0.0
	for _, event := range e.events {
		if event.Type != "glyphs" || !equalValues(event.Table, table) {
			continue
		}
		for _, glyph := range event.Glyphs {
			if !equalValues(glyph.Cell, id) {
				continue
			}
			size := number(glyph.SizeSP)
			if size > biggest {
				biggest, lines = size, nil
			}
			if size == biggest {
				lines = append(lines, number(glyph.BaselineSP[1]))
			}
		}
	}
	return len(lines) > 0 && slices.Max(lines)-slices.Min(lines) >= 0.9*biggest
}
