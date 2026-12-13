package tables

import (
	"fmt"
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// buildGrid is the rich grid of a table: its executed cells in logical rows, with the
// columns its cells were observed to start and end at.
func (e *rich) buildGrid(table any, rows []*NativeRow, content map[string][]*Span, order []string) *RichGrid {
	logical := e.logicalRows(rows)
	noalign := noalignCellSet(rows)
	anchors, anchorIDs, columnCount := e.collectAnchors(rows, noalign)
	// Content of a cell outside the captured rows would be dropped.
	for _, id := range order {
		if !slices.ContainsFunc(anchorIDs, func(anchor any) bool { return key(anchor) == id }) {
			fail("Rich table content outside captured rows")
		}
	}
	e.checkRows(rows)
	cells := e.buildGridCells(table, rows, anchors, logical, content, int(asInt(columnCount)), noalign)
	boundaries := e.columnBoundaries(anchors, asInt(columnCount), noalign)
	fragments := e.fragments(table, rows, logical)
	for _, cut := range cutAtOccupiedRows(cells) {
		e.cutMultirows = append(e.cutMultirows, e.cutMultirowDiagnostic(table, cut))
	}
	for _, cut := range cutAtCrossingRules(cells, fragments, boundaries) {
		e.cutMultirows = append(e.cutMultirows, e.ruleCutDiagnostic(table, cut, logical))
	}
	cells = collapseCoveredCells(cells)
	recognizeSpannedCellFills(cells, fragments)
	// A cell followed by stretched column glue spans that glue as part of its column;
	// a \noalign row spans the full table width regardless of its box's natural width.
	for _, cell := range cells {
		spanned := boundaries[cell.Column+cell.Colspan] - boundaries[cell.Column]
		if noalign[key(cell.SourceCell)] || number(sub(spanned, cell.WidthSP)) > 4 {
			cell.WidthSP = spanned
		}
	}
	cells = append(cells, missingCells(cells, int64(len(logical)), boundaries)...)
	if dropped := droppedColumnNumbers(hiddenColumns(cells, boundaries)); len(dropped) > 0 {
		e.droppedColumns = append(e.droppedColumns, &Diagnostic{Code: "dropped_columns", Table: table, HasTable: true, Columns: dropped})
	}
	cells, boundaries = dropHiddenColumns(cells, boundaries)
	return e.assembleRichGrid(table, rows, logical, cells, boundaries, fragments)
}

func noalignCellSet(rows []*NativeRow) map[string]bool {
	result := map[string]bool{}
	for _, row := range rows {
		if !row.Noalign {
			continue
		}
		for _, entry := range row.Cells {
			result[key(entry.Cell)] = true
		}
	}
	return result
}

func (e *rich) collectAnchors(rows []*NativeRow, noalign map[string]bool) ([]*NativeRowCell, []any, any) {
	extents := []any{}
	allExtents := []any{}
	anchors := []*NativeRowCell{}
	anchorIDs := []any{}
	for _, row := range rows {
		for _, entry := range row.Cells {
			cell := e.cell(entry.Cell)
			extent := add(sub(cell.Column, int64(1)), cell.Colspan)
			allExtents = append(allExtents, extent)
			if !noalign[key(entry.Cell)] {
				extents = append(extents, extent)
			}
			if !containsEql(anchorIDs, entry.Cell) {
				anchorIDs = append(anchorIDs, entry.Cell)
				anchors = append(anchors, entry)
			}
		}
	}
	if len(extents) == 0 {
		extents = allExtents
	}
	return anchors, anchorIDs, maximum(extents)
}

func (e *rich) buildGridCells(table any, rows []*NativeRow, anchors []*NativeRowCell, logical []any, content map[string][]*Span, cols int, noalign map[string]bool) []*GridCell {
	cells := make([]*GridCell, 0, len(anchors))
	fills := e.cellFills(table)
	for _, entry := range anchors {
		cell := withFill(e.gridCell(entry, logical, content), fills)
		if noalign[key(entry.Cell)] {
			cell.Column = 0
			cell.Colspan = int64(cols)
		}
		cells = append(cells, cell)
	}
	preamble := any("")
	if rows[0].HasPreamble {
		preamble = rows[0].Preamble
	}
	e.markDecimalCells(table, cells, preamble, cols, noalign)
	e.markPrintedAlignments(table, rows, cells)
	// A \multirow may reach past the table's last row; it spans the rows that exist.
	for _, cell := range cells {
		room := int64(len(logical)) - cell.Row
		if cell.Rowspan > room {
			cell.Rowspan = room
			e.clamped = append(e.clamped, table)
		}
	}
	return cells
}

func (e *rich) assembleRichGrid(table any, rows []*NativeRow, logical []any, cells []*GridCell, boundaries []int64, fragments []*NativeFragment) *RichGrid {
	columnCount := int64(len(boundaries) - 1)
	sections := e.sections(rows, logical)
	widths := make([]any, 0, len(boundaries)-1)
	for index := 1; index < len(boundaries); index++ {
		widths = append(widths, boundaries[index]-boundaries[index-1])
	}
	section := func(name string) []any {
		if list, ok := sections[name]; ok {
			return list
		}
		return []any{}
	}
	if !rows[0].HasPreamble {
		missing("preamble")
	}
	return &RichGrid{
		SchemaVersion:      tablemodel.Version,
		RowCount:           int64(len(logical)),
		ColumnCount:        columnCount,
		Cells:              cells,
		ColumnWidthsSP:     widths,
		HasColumnWidths:    true,
		WidthSP:            boundaries[len(boundaries)-1] - boundaries[0],
		HasWidthSP:         true,
		NativeFragments:    fragments,
		NativeTable:        table,
		SourceVersion:      "tables-0.2",
		Sections:           sections,
		HasSections:        true,
		NativePreamble:     rows[0].Preamble,
		HasNativePreamble:  true,
		BodyRows:           section("body"),
		HeaderRows:         tablemodel.SortValues(append(slices.Clone(section("first_head")), section("repeat_head")...)),
		FooterRows:         tablemodel.SortValues(append(slices.Clone(section("repeat_foot")), section("last_foot")...)),
		DeclaredHeaderRows: e.declaredHeaderRows(table, len(logical)),
	}
}

// occupiedCut is a \multirow cell cutAtOccupiedRows shortened: the span it had and the first
// cell inside it that holds content in its columns.
type occupiedCut struct {
	cell, occupant *GridCell
	before         int64
}

// cutAtOccupiedRows ends a \multirow cell before the first row inside its span whose own cell
// in those columns holds content, and returns the cells it shortened. \multirow reserves nothing:
// its text is lowered into the rows below, and a later row that fills the column (a
// \multirow{2}{*}{} header above a body row, a \multirow{3} whose section has two rows) prints its
// own text there as well. The grid keeps both by letting the multirow span only the rows it
// leaves free (author's decision, 2026-11-22: declared, cutMultirowDiagnostic).
func cutAtOccupiedRows(cells []*GridCell) []occupiedCut {
	cuts := []occupiedCut{}
	for _, cell := range cells {
		row, span := cell.Row, cell.Rowspan
		before := span
		first, last := cell.Column, cell.Column+cell.Colspan
		var occupant *GridCell
		for _, other := range cells {
			y, x := other.Row, other.Column
			if y <= row || y >= row+span || x+other.Colspan <= first || x >= last || !hasContent(other) {
				continue
			}
			span, occupant = y-row, other
		}
		cell.Rowspan = span
		if occupant != nil {
			cuts = append(cuts, occupiedCut{cell: cell, occupant: occupant, before: before})
		}
	}
	return cuts
}

// cutMultirowDiagnostic declares a cut span in TeX's terms (its table, cell, row and column, the
// rows it spans of those it named, the row that prints in its columns): the floats check accepts
// exactly this form.
func (e *rich) cutMultirowDiagnostic(table any, cut occupiedCut) *Diagnostic {
	declared := e.cell(cut.cell.SourceCell)
	return &Diagnostic{
		Code: "cut_multirow", Table: table, HasTable: true, Cell: cut.cell.SourceCell,
		Row: declared.Row, Column: declared.Column, Rowspan: cut.before,
		Kept: cut.cell.Rowspan, PrintedRow: e.cell(cut.occupant.SourceCell).Row,
	}
}

// ruleCutDiagnostic declares a \multirow cut at a rule printed across its columns (cutAtCrossingRules) in TeX's terms:
// its table, cell, row and column, the rows it spans of those it named, and the TeX row the rule follows.
func (e *rich) ruleCutDiagnostic(table any, cut crossingCut, logical []any) *Diagnostic {
	declared := e.cell(cut.cell.SourceCell)
	return &Diagnostic{
		Code: "cut_multirow", Table: table, HasTable: true, Cell: cut.cell.SourceCell,
		Row: declared.Row, Column: declared.Column, Rowspan: cut.before,
		Kept: cut.cell.Rowspan, RuleAfter: logical[cut.after],
	}
}

// hasContent: a cell holds something besides blank text.
func hasContent(cell *GridCell) bool {
	for _, sp := range cell.Content {
		if sp.Type != "text" || stripSpace(sp.Text) != "" {
			return true
		}
	}
	return false
}

// logicalRows is the table's logical row numbers, in section order then by number, with any
// \noalign spanning rows placed in exact vertical order between their surrounding rows. A
// caption or a repeated head or foot row is then placed where it printed (see
// placePrintedSections): the section order alone would print those copies out of sequence.
func (e *rich) logicalRows(rows []*NativeRow) []any {
	regular := []any{}
	noalign := []any{}
	isNoalign := map[string]bool{}
	for _, row := range rows {
		if row.Noalign {
			isNoalign[key(row.LogicalRow)] = true
		}
	}
	for _, row := range rows {
		if isNoalign[key(row.LogicalRow)] {
			if !containsEql(noalign, row.LogicalRow) {
				noalign = append(noalign, row.LogicalRow)
			}
			continue
		}
		if !containsEql(regular, row.LogicalRow) {
			regular = append(regular, row.LogicalRow)
		}
	}
	ranks := map[string]int{}
	for _, row := range rows {
		num := row.LogicalRow
		if _, seen := ranks[key(num)]; !seen {
			ranks[key(num)] = slices.Index(tablemodel.SectionRoles, e.role(e.firstCell(rows, num)))
		}
	}
	slices.SortStableFunc(regular, func(a, b any) int {
		if order := ranks[key(a)] - ranks[key(b)]; order != 0 {
			return order
		}
		return compareNumbers(a, b)
	})
	for _, num := range noalign {
		at := noalignInsertIndex(regular, rows, ranks, num)
		regular = slices.Insert(regular, at, num)
	}
	return e.placePrintedSections(rows, regular)
}

// placePrintedSections puts each caption row and repeated head or foot row at the place it
// printed, in the shipout sequence of the native rows (page, then top down: rowOrder, the
// order the fragments keep). Section order puts a longtable's repeated head right after its
// first head and a caption written after the rows before them, but both print interleaved
// with (or after) the body rows, and the document's spans follow the grid's row order, so
// glyph_partition would refuse them (papers5/1210, papers2/1182). A move that would split
// a cell's rowspan across sections is not made: the logical order stands for that row. A
// table whose header rows an author setting numbers is not moved either, as those numbers
// count the rows as authored.
func (e *rich) placePrintedSections(rows []*NativeRow, ordered []any) []any {
	if len(rows) == 0 {
		return ordered
	}
	if _, declared := e.declared[key(rows[0].Table)]; declared {
		return ordered
	}
	shipout, placed := shipoutRows(rows)
	roleOf := func(num any) string { return e.role(e.firstCell(rows, num)) }
	for _, num := range shipout {
		switch roleOf(num) {
		case "caption", "repeat_head", "repeat_foot":
		default:
			continue
		}
		candidate := movedToPrinted(ordered, shipout[:placed[key(num)]], num)
		if candidate != nil && e.spansStayWhole(rows[0].Table, candidate, roleOf) {
			ordered = candidate
		}
	}
	return ordered
}

// shipoutRows lists the table's logical rows in the order their native rows shipped out
// (rowOrder), each once, with each row's position in that list.
func shipoutRows(rows []*NativeRow) ([]any, map[string]int) {
	sorted := slices.Clone(rows)
	slices.SortStableFunc(sorted, func(a, b *NativeRow) int { return compareLists(rowOrder(a), rowOrder(b)) })
	shipout := []any{}
	placed := map[string]int{}
	for _, row := range sorted {
		if _, seen := placed[key(row.LogicalRow)]; !seen {
			placed[key(row.LogicalRow)] = len(shipout)
			shipout = append(shipout, row.LogicalRow)
		}
	}
	return shipout, placed
}

// movedToPrinted returns ordered with num moved right after the last row printed before it
// (printedBefore) that ordered holds, or to the front when none is; nil when num is absent or
// already there.
func movedToPrinted(ordered, printedBefore []any, num any) []any {
	indexOf := func(list []any, value any) int {
		return slices.IndexFunc(list, func(item any) bool { return equalValues(item, value) })
	}
	at := indexOf(ordered, num)
	if at < 0 {
		return nil
	}
	anchor, anchorAt := any(nil), -1
	for _, cand := range printedBefore {
		if idx := indexOf(ordered, cand); idx >= 0 && cand != num {
			anchor, anchorAt = cand, idx
		}
	}
	if anchor == nil && at == 0 || anchor != nil && at == anchorAt+1 {
		return nil // already where it printed
	}
	candidate := slices.Delete(slices.Clone(ordered), at, at+1)
	insertAt := 0
	if anchor != nil {
		insertAt = indexOf(candidate, anchor) + 1
	}
	return slices.Insert(candidate, insertAt, num)
}

// spansStayWhole reports whether every spanning cell of the table still spans rows of its
// own section in the candidate order: a rowspan may not be split by a row of another section
// inserted between the rows it covers, nor end in one.
func (e *rich) spansStayWhole(table any, ordered []any, roleOf func(any) string) bool {
	index := map[string]int{}
	for at, num := range ordered {
		index[key(num)] = at
	}
	for _, decl := range e.cells {
		if !equalValues(decl.Table, table) {
			continue
		}
		span := int64(math.Round(math.Abs(number(decl.Rowspan))))
		if span <= 1 {
			continue
		}
		at, ok := index[key(decl.Row)]
		if !ok {
			continue
		}
		if at+int(span) > len(ordered) {
			return false
		}
		role := roleOf(ordered[at])
		for step := int64(1); step < span; step++ {
			if roleOf(ordered[at+int(step)]) != role {
				return false
			}
		}
	}
	return true
}

func noalignInsertIndex(ordered []any, rows []*NativeRow, ranks map[string]int, num any) int {
	rank := ranks[key(num)]
	target := firstNativeRow(rows, num)
	targetY := rowTop(target)
	secStart, secEnd := sectionBounds(ordered, ranks, rank)
	insertAt := -1
	for i := secStart; i < secEnd; i++ {
		cand := nativeRowOnPage(rows, ordered[i], target.Page)
		if cand == nil {
			// Every regular row of this section may be on a later page (a \noalign row
			// before a page break): match the floats check's body_row_order, which inserts
			// the \noalign row before the first row on a later page.
			cand = firstNativeRow(rows, ordered[i])
			if cand != nil && number(cand.Page) > number(target.Page) && rowsOverlapX(cand, target) {
				return i
			}
			continue
		}
		if !rowsOverlapX(cand, target) {
			continue
		}
		if rowTop(cand) > targetY {
			return i
		}
		insertAt = i + 1
	}
	if insertAt >= 0 {
		return insertAt
	}
	return secEnd
}

func sectionBounds(ordered []any, ranks map[string]int, rank int) (int, int) {
	start, end := 0, len(ordered)
	for i, num := range ordered {
		r := ranks[key(num)]
		if r < rank {
			start = i + 1
		}
		if r > rank {
			end = i
			break
		}
	}
	return start, end
}

func firstNativeRow(rows []*NativeRow, num any) *NativeRow {
	for _, row := range rows {
		if equalValues(row.LogicalRow, num) {
			return row
		}
	}
	return nil
}

func nativeRowOnPage(rows []*NativeRow, num, page any) *NativeRow {
	for _, row := range rows {
		if equalValues(row.LogicalRow, num) && equalValues(row.Page, page) {
			return row
		}
	}
	return nil
}

func rowsOverlapX(a, b *NativeRow) bool {
	ax0, aw := number(fetchIndex(a.OriginSP, 0)), number(a.Width)
	bx0, bw := number(fetchIndex(b.OriginSP, 0)), number(b.Width)
	if aw == 0 {
		return bx0 <= ax0 && ax0 <= bx0+bw
	}
	if bw == 0 {
		return ax0 <= bx0 && bx0 <= ax0+aw
	}
	return ax0 < bx0+bw && bx0 < ax0+aw
}

// firstCell is the cell id of the first entry of the first native row of a logical row.
func (e *rich) firstCell(rows []*NativeRow, num any) any {
	for _, row := range rows {
		if equalValues(row.LogicalRow, num) {
			return fetchIndex(row.Cells, 0).Cell
		}
	}
	panic(fmt.Sprintf("tables: undefined method 'fetch' for nil (logical row %s)", tablemodel.Inspect(num)))
}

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
	if alignment, ok := paragraphAlignments[kind]; ok {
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
		Wrap:          kind == "p" || kind == "m" || kind == "b" || e.wrapsInTeX(declaration),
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

// ruleInks is the ink of each rule the collector painted in a colour (rule_paint: its fill, #rrggbb; black is not
// recorded), by its flow owner and slot. A rule whose records name two inks has none (it stays unbound).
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
