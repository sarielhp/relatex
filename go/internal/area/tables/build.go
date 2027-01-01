package tables

import (
	"fmt"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"math"
	"slices"
)

// buildGrid is the rich grid of a table: its executed cells in logical rows, with the
// columns its cells were observed to start and end at.
func (e *rich) buildGrid(table any, rows []*NativeRow, content map[string][]*Span, order []string) *RichGrid {
	logical := e.logicalRows(rows)
	noalign := noalignCellSet(rows)
	anchors, anchorIDs, columnCount := e.collectAnchors(rows, noalign)
	// Content of a cell outside the captured rows would be dropped.
	anchored := map[string]bool{}
	for _, anchor := range anchorIDs {
		anchored[key(anchor)] = true
	}
	for _, id := range order {
		if !anchored[id] {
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
	seen := map[string]bool{}
	for _, row := range rows {
		for _, entry := range row.Cells {
			cell := e.cell(entry.Cell)
			extent := add(sub(cell.Column, int64(1)), cell.Colspan)
			allExtents = append(allExtents, extent)
			name := key(entry.Cell)
			if !noalign[name] {
				extents = append(extents, extent)
			}
			if !seen[name] {
				seen[name] = true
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
	e.markFlushParagraphs(table, rows, cells)
	e.markCentredParagraphs(table, rows, cells)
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
	grid := &RichGrid{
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
	if meta := e.preambles[key(table)]; meta != nil {
		grid.VRules = slices.Clone(meta.VRules)
		grid.RuleWidthSP = meta.RuleWidthSP
		grid.DoubleRuleSepSP = meta.DoubleRuleSepSP
		grid.BooktabsRules = meta.BooktabsRules
	}
	return grid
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
		if span <= 1 {
			continue // no other row is in it; a table of 3000 rows has 6000 cells
		}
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
	placed := map[string]bool{}
	for _, row := range rows {
		name := key(row.LogicalRow)
		if placed[name] {
			continue
		}
		placed[name] = true
		if isNoalign[name] {
			noalign = append(noalign, row.LogicalRow)
		} else {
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
// printed, in the shipout sequence of the native rows (printedOrder, the order the fragments
// keep). Section order puts a longtable's repeated head right after its first head and a
// caption written after the rows before them, but both print interleaved with (or after) the
// body rows, and the document's spans follow the grid's row order, so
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
// (printedOrder), each once, with each row's position in that list.
func shipoutRows(rows []*NativeRow) ([]any, map[string]int) {
	shipout := []any{}
	placed := map[string]int{}
	for _, row := range printedOrder(rows) {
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
