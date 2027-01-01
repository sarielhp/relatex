// Formerly package tablelayout: the document model's table layout (RichTable as the views read it and
// RichTableLayout, decision 102): the rule segments attached to cell edges, display rows and the
// column header rows (decision 088), shared by the page writer, the Typst writer, the browser
// checks and the accessibility report.

package tablemodel

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// NewLayout builds the shared rule geometry and header layout of a validated table.
func NewLayout(model *Table) (*Layout, error) {
	grid := model.Data
	l := &Layout{Model: model, segments: map[string][]RuleSegment{}, cells: map[string]*Cell{}}
	for _, cell := range grid.Cells {
		l.cells[cell.ID] = cell
	}
	l.ColumnWidths = columnWidths(grid)
	l.RowHeights = rowHeights(model)
	for _, fragment := range l.fragmentsFlowing() {
		if err := l.nativeRules(fragment); err != nil {
			return nil, err
		}
	}
	if grid.SourceVersion == "legacy-grid" {
		if err := l.classicRules(); err != nil {
			return nil, err
		}
	}
	if err := l.identifySegments(); err != nil {
		return nil, err
	}
	return l, nil
}

func columnWidths(grid *Grid) []any {
	if grid.HasColumnWidthsSP {
		return slices.Clone(grid.ColumnWidthsSP)
	}
	count := grid.ColumnCount
	width := any(3_276_800 * count)
	if grid.HasWidthSP {
		width = grid.WidthSP
	}
	result := make([]any, 0, count)
	for range count {
		result = append(result, rubynum.Fdiv(width, count))
	}
	return result
}

// rowHeights: each row's tallest cell (a spanning cell's share), a native row's own height,
// 786432sp (12pt) for an empty row; a row taken back has what the print leaves of it.
func rowHeights(model *Table) []any {
	heights := make([]any, model.Data.RowCount)
	for row := range heights {
		heights[row] = int64(0)
	}
	for row, cells := range model.Rows {
		if height := tallestCellHeight(cells); height != nil {
			heights[row] = height
		}
	}
	for _, fragment := range model.Data.NativeFragments {
		if fragment == nil {
			continue
		}
		for _, native := range fragment.Rows {
			heights[native.Row] = rubynum.Add(native.Height, native.Depth)
			if native.TakenSP != nil {
				heights[native.Row] = *native.TakenSP
			}
		}
	}
	for index, value := range heights {
		if !rubynum.Positive(value) {
			heights[index] = int64(786_432)
		}
	}
	return heights
}

func tallestCellHeight(cells []*Cell) any {
	var height any
	for _, cell := range cells {
		hSP := any(int64(0))
		if cell.HasHeightSP {
			hSP = cell.HeightSP
		}
		dSP := any(int64(0))
		if cell.HasDepthSP {
			dSP = cell.DepthSP
		}
		value := rubynum.Fdiv(rubynum.Add(hSP, dSP), cell.Rowspan)
		if height == nil || rubynum.Less(height, value) {
			height = value
		}
	}
	return height
}

// identifySegments drops repeated rules of a cell and names each by its content.
func (l *Layout) identifySegments() error {
	for id, rules := range l.segments {
		unique := make([]RuleSegment, 0, len(rules))
		for _, rule := range rules {
			if !slices.ContainsFunc(unique, func(seen RuleSegment) bool { return reflect.DeepEqual(seen, rule) }) {
				unique = append(unique, rule)
			}
		}
		for index := range unique {
			digest, err := canonjson.Digest(segmentDigestMap(unique[index]))
			if err != nil {
				return stagefail.Failure{Message: err.Error()}
			}
			unique[index].ID = digest
		}
		l.segments[id] = unique
	}
	return nil
}

func span(values []any, from, count int) []any {
	if from > len(values) {
		return nil
	}
	return values[from:min(from+count, len(values))]
}

// CellRect returns the cell's edges in scaled points.
func (l *Layout) CellRect(cell *Cell) CellRect {
	column, row := int(cell.Column), int(cell.Row)
	x := rubynum.Sum(span(l.ColumnWidths, 0, column))
	y := rubynum.Sum(span(l.RowHeights, 0, row))
	width := rubynum.Sum(span(l.ColumnWidths, column, int(cell.Colspan)))
	height := rubynum.Sum(span(l.RowHeights, row, int(cell.Rowspan)))
	return CellRect{Left: x, Top: y, Right: rubynum.Add(x, width), Bottom: rubynum.Add(y, height)}
}

// RulesFor returns the rule segments attached to cell.
func (l *Layout) RulesFor(cell *Cell) []RuleSegment { return l.segments[cell.ID] }

func rowRoleTyped(cells []*Cell) string {
	if len(cells) == 0 || !cells[0].HasRole || cells[0].Role == "" {
		return "body"
	}
	return cells[0].Role
}

// DisplayRows returns the displayed rows in printed order.
func (l *Layout) DisplayRows() ([]DisplayRow, error) { return l.Model.DisplayRows() }

// DisplayRows returns the table's rows in printed fragment order, its grid rows without fragments.
func (t *Table) DisplayRows() ([]DisplayRow, error) {
	fragments := t.Data.NativeFragments
	result := []DisplayRow{}
	if len(fragments) == 0 {
		for row, cells := range t.Rows {
			result = append(result, DisplayRow{Row: row, Page: int64(0), Occurrence: 0, Role: rowRoleTyped(cells), Cells: cells})
		}
		return result, nil
	}
	counts := map[int]int{}
	for part, fragment := range t.printedParts() {
		for _, item := range fragment.Rows {
			row := int(item.Row)
			if row < 0 || row >= len(t.Rows) {
				return nil, stagefail.Failure{Message: fmt.Sprintf("index %d outside of array bounds", row), Lookup: true}
			}
			cells := t.Rows[row]
			result = append(result, DisplayRow{Row: row, Page: fragment.Page, Part: part, Occurrence: counts[row], Role: rowRoleTyped(cells), Cells: cells})
			counts[row]++
		}
	}
	return result, nil
}

func (l *Layout) nativeRules(fragment *NativeFragment) error {
	rules, err := paintedRules(fragment)
	if err != nil {
		return err
	}
	for _, painted := range rules {
		var err error
		if !painted.vertical {
			err = l.horizontal(fragment, painted)
		} else {
			err = l.vertical(fragment, painted)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// rowLeft is the left edge of a native row's first grid column.
func (l *Layout) rowLeft(fragment *NativeFragment, native *NativeRow) any {
	if native.Noalign {
		for _, candidate := range fragment.Rows {
			if !candidate.Noalign {
				return l.rowLeft(fragment, candidate)
			}
		}
	}
	var left, start any
	column := int64(-1)
	for _, entry := range native.Cells {
		item := entry.Left
		if left == nil || rubynum.Less(item, left) {
			left = item
		}
		if cell := sourceCell(l.cells, entry.Cell); cell != nil && (column < 0 || cell.Column < column) {
			column, start = cell.Column, rubynum.Sub(item, l.CellRect(cell).Left)
		}
	}
	if start != nil {
		left = start
	}
	return rubynum.Add(native.OriginSP[0], left)
}

type edgeChoice struct {
	native *NativeRow
	side   string
	edge   any
}

func (l *Layout) nearestHorizontalEdge(rows []*NativeRow, center any) *edgeChoice {
	var chosen *edgeChoice
	var best float64
	for _, native := range rows {
		top := native.OriginSP[len(native.OriginSP)-1]
		bottom := rubynum.Add(rubynum.Add(top, native.Height), native.Depth)
		for _, choice := range []edgeChoice{{native, "top", top}, {native, "bottom", bottom}} {
			distance := rubynum.Float(rubynum.Abs(rubynum.Sub(choice.edge, center)))
			if chosen == nil || distance < best {
				copied := choice
				chosen, best = &copied, distance
			}
		}
	}
	return chosen
}

func (l *Layout) horizontal(fragment *NativeFragment, painted paintedRule) error {
	ruleX, ruleY, width, height, look := painted.rect[0], painted.rect[1], painted.rect[2], painted.rect[3], painted.look
	center := rubynum.Add(ruleY, rubynum.Fdiv(height, 2.0))
	chosen := l.nearestHorizontalEdge(fragment.Rows, center)
	if chosen == nil {
		return errors.New("undefined method for nil")
	}
	left := l.rowLeft(fragment, chosen.native)
	from, to := rubynum.Sub(ruleX, left), rubynum.Sub(rubynum.Add(ruleX, width), left)
	covered := any(int64(0))
	extents := [][2]float64{}
	row := int(chosen.native.Row)
	owners := l.ownersForNativeEdge(row, chosen.side)
	if interruptedAt(fragment.Rows, rubynum.Float(center)) {
		covered, extents = l.coverContinuing(row, owners, from, to, covered, extents)
	}
	for _, cell := range owners {
		rect := l.CellRect(cell)
		extents = append(extents, [2]float64{rubynum.Float(rect.Left), rubynum.Float(rect.Right)})
		first, last := rubynum.Maximum(from, rect.Left), rubynum.Minimum(to, rect.Right)
		if !rubynum.Less(first, last) {
			continue
		}
		covered = rubynum.Add(covered, rubynum.Sub(last, first))
		extent := rubynum.Sub(rect.Right, rect.Left)
		l.appendRule(cell, RuleSegment{
			Axis:        "horizontal",
			Side:        chosen.side,
			Start:       rubynum.Fdiv(rubynum.Sub(first, rect.Left), extent),
			End:         rubynum.Fdiv(rubynum.Sub(last, rect.Left), extent),
			ThicknessSP: height,
			OffsetSP:    rubynum.Sub(center, chosen.edge),
			Look:        look,
			AreaFill:    painted.areaFill,
		})
	}
	total := rubynum.Sum(l.ColumnWidths)
	joints, err := JointCover(fragment.Rules, rubynum.Float(left), max(rubynum.Float(from), 0), min(rubynum.Float(to), rubynum.Float(total)), rubynum.Float(center), extents)
	if err != nil {
		return err
	}
	covered = rubynum.Add(covered, joints)
	expected := rubynum.Sub(rubynum.Minimum(to, total), rubynum.Maximum(from, int64(0)))
	if rubynum.Less(int64(2), rubynum.Abs(rubynum.Sub(covered, rubynum.Maximum(expected, int64(0))))) {
		return stagefail.Failure{Message: "Native horizontal rule crosses a spanned cell interior"}
	}
	return nil
}

func (l *Layout) coverContinuing(row int, owners []*Cell, from, to, covered any, extents [][2]float64) (any, [][2]float64) {
	for _, cell := range l.continuing(row, owners) {
		rect := l.CellRect(cell)
		extents = append(extents, [2]float64{rubynum.Float(rect.Left), rubynum.Float(rect.Right)})
		if first, last := rubynum.Maximum(from, rect.Left), rubynum.Minimum(to, rect.Right); rubynum.Less(first, last) {
			covered = rubynum.Add(covered, rubynum.Sub(last, first))
		}
	}
	return covered, extents
}

func (l *Layout) ownersForNativeEdge(row int, side string) []*Cell {
	result := []*Cell{}
	seen := map[string]bool{}
	for _, id := range l.Model.Occupancy[row] {
		if seen[id] {
			continue
		}
		seen[id] = true
		cell := l.cell(id)
		atEdge := cell.Row == int64(row)
		if side != "top" {
			atEdge = cell.Row+cell.Rowspan == int64(row+1)
		}
		if atEdge {
			result = append(result, cell)
		}
	}
	return result
}

// continuing are the cells of the row that are not among its edge owners: the \multirow cells spanning past it.
func (l *Layout) continuing(row int, owners []*Cell) []*Cell {
	result := []*Cell{}
	seen := map[string]bool{}
	for _, owner := range owners {
		seen[owner.ID] = true
	}
	for _, id := range l.Model.Occupancy[row] {
		if !seen[id] {
			seen[id] = true
			result = append(result, l.cell(id))
		}
	}
	return result
}

// interruptedAt reports whether a horizontal rule centred at center sits where the printed table breaks off.
func interruptedAt(rows []*NativeRow, center float64) bool {
	var above, below *NativeRow
	top := func(row *NativeRow) float64 {
		return rubynum.Float(row.OriginSP[len(row.OriginSP)-1])
	}
	for _, row := range rows {
		if row == nil || !row.RowValid {
			continue
		}
		bottom := top(row) + rubynum.Float(row.Height) + rubynum.Float(row.Depth)
		if bottom <= center+2 && (above == nil || top(row) > top(above)) {
			above = row
		}
		if top(row) >= center-2 && (below == nil || top(row) < top(below)) {
			below = row
		}
	}
	return above == nil || below == nil || below.Row != above.Row+1
}

func (l *Layout) cell(id string) *Cell {
	cell, ok := l.cells[id]
	if !ok {
		failLookup("key not found: " + rubyInspect(id))
	}
	return cell
}

type ownerSide struct {
	cell *Cell
	side string
}

func (l *Layout) ownersAtHorizontal(boundary int) []ownerSide {
	result := []ownerSide{}
	rowCount := int(l.Model.Data.RowCount)
	for column := range int(l.Model.Data.ColumnCount) {
		var found *ownerSide
		if boundary < rowCount {
			if below := l.cell(l.Model.Occupancy[boundary][column]); below.Row == int64(boundary) {
				found = &ownerSide{below, "top"}
			}
		}
		if found == nil && boundary > 0 {
			above := l.cell(l.Model.Occupancy[boundary-1][column])
			if above.Row+above.Rowspan == int64(boundary) {
				found = &ownerSide{above, "bottom"}
			}
		}
		if found != nil && !slices.ContainsFunc(result, func(seen ownerSide) bool {
			return seen.cell == found.cell && seen.side == found.side
		}) {
			result = append(result, *found)
		}
	}
	return result
}

func (l *Layout) vertical(fragment *NativeFragment, painted paintedRule) error {
	ruleY, height := painted.rect[1], painted.rect[3]
	for _, native := range fragment.Rows {
		rowTop := native.OriginSP[len(native.OriginSP)-1]
		rowBottom := rubynum.Add(rubynum.Add(rowTop, native.Height), native.Depth)
		from, to := rubynum.Maximum(ruleY, rowTop), rubynum.Minimum(rubynum.Add(ruleY, height), rowBottom)
		// \cline pulls the next row up by a rule width: a sliver of overlap is not a crossing.
		if !rubynum.Less(rubynum.Minimum(int64(65_536), rubynum.Div(height, int64(2))), rubynum.Sub(to, from)) {
			continue
		}
		if err := l.verticalSegment(fragment, native, painted, rowTop, from, to); err != nil {
			return err
		}
	}
	return nil
}

func (l *Layout) verticalSegment(fragment *NativeFragment, native *NativeRow, painted paintedRule, rowTop, from, to any) error {
	ruleX, width, look := painted.rect[0], painted.rect[2], painted.look
	left := l.rowLeft(fragment, native)
	positions := make([]any, 0, len(l.ColumnWidths)+1)
	positions = append(positions, int64(0))
	var running any
	for _, value := range l.ColumnWidths {
		if running == nil {
			running = rubynum.Add(int64(0), value)
		} else {
			running = rubynum.Add(running, value)
		}
		positions = append(positions, running)
	}
	boundary, best := 0, math.Inf(1)
	for index, pos := range positions {
		distance := math.Abs(rubynum.Float(rubynum.Sub(rubynum.Sub(rubynum.Add(pos, left), ruleX), rubynum.Fdiv(width, 2.0))))
		if distance < best {
			boundary, best = index, distance
		}
	}
	column := max(boundary-1, 0)
	row := int(native.Row)
	cell := l.cell(l.Model.Occupancy[row][column])
	side := "right"
	expected := cell.Column + cell.Colspan
	if boundary == 0 {
		side, expected = "left", cell.Column
	}
	if int64(boundary) != expected {
		return stagefail.Failure{Message: "Native vertical rule cuts a spanned cell"}
	}
	rect := l.CellRect(cell)
	logicalTop := rubynum.Sum(span(l.RowHeights, 0, row))
	extent := rubynum.Sub(rect.Bottom, rect.Top)
	start := rubynum.Fdiv(rubynum.Sub(rubynum.Sub(rubynum.Add(logicalTop, from), rowTop), rect.Top), extent)
	finish := rubynum.Fdiv(rubynum.Sub(rubynum.Sub(rubynum.Add(logicalTop, to), rowTop), rect.Top), extent)
	offset := rubynum.Sub(rubynum.Sub(rubynum.Add(ruleX, rubynum.Fdiv(width, 2.0)), left), positions[boundary])
	l.appendRule(cell, RuleSegment{
		Axis:        "vertical",
		Side:        side,
		Start:       start,
		End:         finish,
		ThicknessSP: width,
		OffsetSP:    offset,
		Look:        look,
		AreaFill:    painted.areaFill,
	})
	return nil
}

func (l *Layout) appendRule(cell *Cell, segment RuleSegment) {
	first, last := rubynum.RoundDigits(segment.Start, 9), rubynum.RoundDigits(segment.End, 9)
	if !rubynum.Less(first, last) || l.hairline(cell, segment.Axis, first, last) {
		return
	}
	segment.Start, segment.End = first, last
	l.segments[cell.ID] = append(l.segments[cell.ID], segment)
}

// minimumRuleSP is the shortest rule a browser can paint: a layout unit, 1/64 CSS px (about 771 sp).
const minimumRuleSP = 771

// hairline: whether the rule between the fractions first and last of the cell edge is shorter than a layout unit. A rule beside
// a row that has no height of its own (\\[-12pt] draws the next row over it) is: its length is a part of the row's height, and
// the rows around it hold the rest of the line.
func (l *Layout) hairline(cell *Cell, axis string, first, last any) bool {
	rect := l.CellRect(cell)
	extent := rubynum.Sub(rect.Right, rect.Left)
	if axis == "vertical" {
		extent = rubynum.Sub(rect.Bottom, rect.Top)
	}
	if axis == "vertical" && rubynum.Float(extent) < minimumRuleSP {
		return true
	}
	return rubynum.Float(rubynum.Mul(rubynum.Sub(last, first), extent)) < minimumRuleSP
}

func (l *Layout) classicRules() error {
	for _, cells := range l.Model.Rows {
		for _, cell := range cells {
			for _, rule := range cell.Borders {
				side := "right"
				if rubynum.Less(rule.X, rubynum.Div(cell.WidthSP, int64(2))) {
					side = "left"
				}
				offset := rubynum.Add(rule.X, rubynum.Fdiv(rule.Width, 2.0))
				if side == "right" {
					offset = rubynum.Sub(offset, cell.WidthSP)
				} else {
					offset = rubynum.Sub(offset, int64(0))
				}
				l.appendRule(cell, RuleSegment{Axis: "vertical", Side: side, Start: 0.0, End: 1.0, ThicknessSP: rule.Width, OffsetSP: offset})
			}
		}
	}
	for _, rule := range l.Model.Data.HorizontalBorders {
		afterRow, ok := asNumber(rule.AfterRow)
		if !ok {
			return stagefail.Failure{Message: Inspect(rule.AfterRow) + " can't be coerced into Integer"}
		}
		for _, owner := range l.ownersAtHorizontal(int(afterRow)) {
			l.appendRule(owner.cell, RuleSegment{Axis: "horizontal", Side: owner.side, Start: 0.0, End: 1.0, ThicknessSP: rule.Height, OffsetSP: int64(0)})
		}
	}
	return nil
}
