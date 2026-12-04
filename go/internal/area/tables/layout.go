package tables

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// layout holds what RichTableLayout's checks need: the reading evidence builds the layout
// every output draws (its browser grid and display rows) only so that a table it cannot draw
// falls back alone. The segments, row heights and rule identities it computes are not part of
// the reading, so only the checks that can fail are ported.
type layout struct {
	occupancy    [][]string
	cells        map[string]*GridCell
	columnWidths []any
}

// checkGridLayout is RichTableLayout.new(model) followed by #browser_grid and #display_rows.
func checkGridLayout(root string, grid *RichGrid) {
	occupancy := validateRichModel(root, grid)
	l := &layout{occupancy: occupancy, cells: map[string]*GridCell{}}
	for _, cell := range grid.Cells {
		l.cells[cell.ID] = cell
	}
	if grid.HasColumnWidths {
		l.columnWidths = grid.ColumnWidthsSP
	} else {
		count := grid.ColumnCount
		widthVal := any(3_276_800 * count)
		if grid.HasWidthSP {
			widthVal = grid.WidthSP
		}
		width := number(widthVal) / float64(count)
		for range count {
			l.columnWidths = append(l.columnWidths, width)
		}
	}
	for _, fragment := range grid.NativeFragments {
		for _, row := range fragment.Rows {
			add(row.Height, row.Depth)
		}
	}
	for _, fragment := range grid.NativeFragments {
		l.nativeRules(fragment)
	}
	// browser_grid: a nested rich grid is read back by its own layout unless it is classic.
	for _, cell := range grid.Cells {
		for _, sp := range cell.Content {
			if sp.Type == "table_grid" && sp.Grid != nil && sp.Grid.SchemaVersion == tablemodel.Version && !classicReadable(root, sp.Grid) {
				checkGridLayout(root, sp.Grid)
			}
		}
	}
}

func (l *layout) nativeRules(fragment *NativeFragment) {
	for _, rule := range fragment.Rules {
		if truthy(rule.Math) || isCellFillRule(rule) {
			continue
		}
		rect := rule.RectSP
		x, y, width, height := rect[0], rect[1], rect[2], rect[3]
		if number(width) >= number(height) {
			l.horizontal(fragment, x, y, width, height)
		} else {
			l.vertical(fragment, x, y, width, height)
		}
	}
}

// sourceGridCell is the grid cell a native cell entry belongs to, or nil.
func (l *layout) sourceGridCell(source any) *GridCell {
	if source == nil {
		return nil
	}
	for _, cell := range l.cells {
		if cell.HasSourceCell && equalValues(cell.SourceCell, source) {
			return cell
		}
	}
	return nil
}

// rowLeft is the left edge of a native row's first grid column: its origin plus its leftmost
// cell, unless column 0 holds no entry (an empty cell under a \multirow prints no tagged node).
// A \noalign row sits at the left edge of the table's grid (its own box may lack \LTleft glue).
func (l *layout) rowLeft(fragment *NativeFragment, native *NativeRow) float64 {
	if native.Noalign {
		for _, candidate := range fragment.Rows {
			if !candidate.Noalign {
				return l.rowLeft(fragment, candidate)
			}
		}
	}
	lefts := []any{}
	column, start := int64(-1), 0.0
	for _, entry := range native.Cells {
		lefts = append(lefts, entry.Left)
		if cell := l.sourceGridCell(entry.Cell); cell != nil && (column < 0 || cell.Column < column) {
			x0, _ := l.cellExtent(cell)
			column, start = cell.Column, number(entry.Left)-x0
		}
	}
	left := number(minimum(lefts))
	if column >= 0 {
		left = start
	}
	return number(fetchIndex(native.OriginSP, 0)) + left
}

func (l *layout) horizontal(fragment *NativeFragment, ruleX, ruleY, width, height any) {
	center := number(ruleY) + float64(number(height)/2.0)
	var native *NativeRow
	var side string
	best := 0.0
	for _, row := range fragment.Rows {
		origin := row.OriginSP
		top := number(origin[len(origin)-1])
		bottom := number(add(add(origin[len(origin)-1], row.Height), row.Depth))
		for _, choice := range []struct {
			side string
			edge float64
		}{{"top", top}, {"bottom", bottom}} {
			if distance := abs(choice.edge - center); native == nil || distance < best {
				native, side, best = row, choice.side, distance
			}
		}
	}
	left := l.rowLeft(fragment, native)
	pageEdge := interruptedAt(fragment.Rows, center)
	from := number(ruleX) - left
	to := number(ruleX) + number(width) - left
	covered := 0.0
	extents := [][2]float64{}
	for _, cell := range l.ownersForNativeEdge(*native.RowIndex, side, pageEdge) {
		x0, x1 := l.cellExtent(cell)
		extents = append(extents, [2]float64{x0, x1})
		first, last := max(from, x0), min(to, x1)
		if first < last {
			covered += last - first
		}
	}
	total := number(tablemodel.Sum(l.columnWidths))
	covered += jointCover(fragment, left, max(from, 0), min(to, total), center, extents)
	expected := min(to, total) - max(from, 0)
	if abs(covered-max(expected, 0)) > 2 {
		fail("Native horizontal rule crosses a spanned cell interior")
	}
}

// cellExtent is the horizontal extent of RichTableLayout#cell_rect.
func (l *layout) cellExtent(cell *GridCell) (float64, float64) {
	column, colspan := cell.Column, cell.Colspan
	x := number(tablemodel.Sum(l.columnWidths[:min(column, int64(len(l.columnWidths)))]))
	end := min(column+colspan, int64(len(l.columnWidths)))
	return x, x + number(tablemodel.Sum(l.columnWidths[min(column, end):end]))
}

// ownersForNativeEdge are the cells with an edge on the row's side; at a page break (pageEdge,
// interruptedAt) every cell of the row, a \multirow continuing on the next page too.
func (l *layout) ownersForNativeEdge(row int64, side string, pageEdge bool) []*GridCell {
	occupied := fetchIndex(l.occupancy, row)
	ids := []string{}
	for _, id := range occupied {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	result := []*GridCell{}
	for _, id := range ids {
		cell := l.cell(id)
		var atEdge bool
		if side == "top" {
			atEdge = cell.Row == row
		} else {
			atEdge = cell.Row+cell.Rowspan == row+1
		}
		if atEdge || pageEdge {
			result = append(result, cell)
		}
	}
	return result
}

func (l *layout) cell(id string) *GridCell {
	cell, ok := l.cells[id]
	if !ok {
		missing(id)
	}
	return cell
}

func (l *layout) vertical(fragment *NativeFragment, ruleX, ruleY, width, height any) {
	positions := []float64{0}
	running := any(int64(0))
	for _, value := range l.columnWidths {
		running = add(running, value)
		positions = append(positions, number(running))
	}
	for _, native := range fragment.Rows {
		origin := native.OriginSP
		rowTop := origin[len(origin)-1]
		rowBottom := add(add(rowTop, native.Height), native.Depth)
		from := max(number(ruleY), number(rowTop))
		to := min(number(add(ruleY, height)), number(rowBottom))
		// \cline pulls the next row up by a rule width: a sliver of overlap is not a crossing.
		if !(to-from > min(65_536, number(half(height)))) {
			continue
		}
		left := l.rowLeft(fragment, native)
		boundary, best := 0, 0.0
		for index, position := range positions {
			distance := abs(position + left - number(ruleX) - float64(number(width)/2.0))
			if index == 0 || distance < best {
				boundary, best = index, distance
			}
		}
		column := max(boundary-1, 0)
		row := fetchIndex(l.occupancy, *native.RowIndex)
		cell := l.cell(fetchIndex(row, int64(column)))
		expected := cell.Column
		if boundary != 0 {
			expected += cell.Colspan
		}
		if int64(boundary) != expected {
			fail("Native vertical rule cuts a spanned cell")
		}
	}
}

// classicReadable reports whether ClassicTableProjection.read returns a grid for a rich grid:
// a strict compatibility view for already supported classic native tables.
func classicReadable(root string, grid *RichGrid) (readable bool) {
	_, failed := rescue(func() { readable = classicProjection(root, grid) })
	return readable && !failed
}

func classicProjection(root string, grid *RichGrid) bool {
	_, body := grid.Sections["body"]
	preamble, _ := grid.NativePreamble.(string)
	if len(grid.NativeFragments) != 1 || len(grid.Sections) != 1 || !body || !tablemodel.ClassicPreamble.MatchString(preamble) {
		return false
	}
	for _, cell := range grid.Cells {
		if !classicCell(cell) {
			return false
		}
	}
	fragment := grid.NativeFragments[0]
	ordered := slices.Clone(fragment.Rows)
	slices.SortStableFunc(ordered, func(a, b *NativeRow) int { return compareNumbers(*a.RowIndex, *b.RowIndex) })
	for index, row := range ordered {
		if row.Noalign || *row.RowIndex != int64(index) {
			return false
		}
	}
	if int64(len(ordered)) != grid.RowCount {
		return false
	}
	cells := map[string]*GridCell{}
	for _, cell := range grid.Cells {
		cells[key(cell.SourceCell)] = cell
	}
	rows := make([][]*classicCellRecord, len(ordered))
	borderCount := 0
	for index, row := range ordered {
		native, borders := nativeRow(row, cells)
		borderCount += borders
		rows[index] = native
	}
	horizontal := []*classicHorizontalBorder{}
	for _, rule := range fragment.Rules {
		if !truthy(rule.InRow) {
			horizontal = append(horizontal, horizontalBorder(rule, ordered))
		}
	}
	if len(fragment.Rules) != len(horizontal)+borderCount {
		fail("Classic table projection lost native rules")
	}
	validateClassicShape(root, &ClassicGrid{Preamble: preamble, WidthSP: ordered[0].Width, Rows: rows, HorizontalBorders: horizontal})
	return true
}

func classicCell(cell *GridCell) bool {
	if !cell.HasSourceCell || cell.Rowspan != 1 || cell.Colspan != 1 || (cell.Role != "" && cell.Role != "body") {
		return false
	}
	for _, sp := range cell.Content {
		if !isClassicTextSpan(sp) {
			return false
		}
	}
	return true
}

func nativeRow(row *NativeRow, cells map[string]*GridCell) ([]*classicCellRecord, int) {
	result := make([]*classicCellRecord, len(row.Cells))
	borderCount := 0
	for index, entry := range row.Cells {
		cell, ok := cells[key(entry.Cell)]
		if !ok {
			missing(entry.Cell)
		}
		runs := trimRuns(mapArray(cell.Content, spanRunWithoutType))
		var text strings.Builder
		styled := false
		for _, run := range runs {
			text.WriteString(run.Text)
			_, nullStyle := run.extra["style"]
			styled = styled || run.Style != nil || nullStyle
		}
		if entry.Borders == nil {
			fail("expected native cell border array")
		}
		borders := entry.Borders
		native := &classicCellRecord{
			Text: text.String(), WidthSP: entry.Width, HeightSP: entry.Height,
			DepthSP: entry.Depth, FontSize: entry.FontSize, Borders: borders,
		}
		if styled {
			native.Runs = runs
		}
		borderCount += len(borders)
		result[index] = native
	}
	return result, borderCount
}

func trimRuns(runs []*classicRun) []*classicRun {
	for len(runs) > 0 && stripSpace(runs[0].Text) == "" {
		runs = runs[1:]
	}
	for len(runs) > 0 && stripSpace(runs[len(runs)-1].Text) == "" {
		runs = runs[:len(runs)-1]
	}
	if len(runs) == 0 {
		return runs
	}
	runs[0].Text = lstripSpace(runs[0].Text)
	runs[len(runs)-1].Text = rstripSpace(runs[len(runs)-1].Text)
	return runs
}

func horizontalBorder(rule *NativeRule, rows []*NativeRow) *classicHorizontalBorder {
	if truthy(rule.Math) {
		fail("Classic table projection encountered cell math")
	}
	if !isZero(rule.Depth) || !positive(rule.Height) {
		fail("Classic table projection encountered non-horizontal rule")
	}
	rect := rule.RectSP
	x, y, width, height := rect[0], rect[1], rect[2], rect[3]
	first := rows[0]
	if !equalValues(width, first.Width) || abs(number(x)-number(fetchIndex(first.OriginSP, 0))) > 1 {
		fail("Classic table projection encountered a partial rule")
	}
	center := number(y) + float64(number(height)/2.0)
	after := int64(0)
	for _, row := range rows {
		origin := row.OriginSP
		if number(add(add(origin[len(origin)-1], row.Height), row.Depth)) <= center {
			after++
		}
	}
	return &classicHorizontalBorder{HorizontalBorder: tablemodel.HorizontalBorder{AfterRow: after, Width: rule.Width, Height: rule.Height, Depth: rule.Depth}}
}
