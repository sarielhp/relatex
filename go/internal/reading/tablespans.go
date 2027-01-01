package reading

// placeInTable reads the active item's cell from the print tree (the tables area): an item the tree places in a cell of
// its table takes that cell. The row's own text a column template sets beside the cells (an `@{...}` insertion) joins
// the cell whose alignment entry holds it; an inner table's insertion is its own cell's, not the outer cell whose hook
// was open (20261125-cov-tables-tree-note-nested). Without a tree (declared, table_membership_untreed), for an item
// that printed no glyph or one the tree gives no cell (a \noalign line), the item stays as the collector recorded it.
func (e *Evidence) placeInTable(page any) {
	if e.tables == nil || !truthy(e.activeTable) {
		return
	}
	owner, _ := e.activeOwner.(int64)
	place, placed := e.tables.Place(owner, e.activeSlot, asInt(page))
	if placed && place.Cell != 0 && equalValues(e.activeTable, place.Table) {
		e.activeCell = place.Cell
	}
}

// readTables builds the plugged tables area when the report starts (none: the tables read as their text).
func (e *Evidence) readTables() error {
	if e.tablesReader != nil {
		var err error
		e.tables, err = e.tablesReader(len(e.input.RichTablePresences) > 0, e.tree, e.glyphs)
		if err != nil {
			return err
		}
	}
	e.declareUntreedTables()
	return nil
}

// declareUntreedTables: a stream with native rich tables and no print tree cannot place the text a column template
// sets beside the cells; each table is declared once (table_membership_untreed, table.untreed), never a failure.
func (e *Evidence) declareUntreedTables() {
	if e.tables == nil || e.tables.Treed() || e.input == nil {
		return
	}
	declared := map[any]bool{}
	for _, record := range e.input.RichTablePresences {
		if table := record.Table; !declared[table] {
			declared[table] = true
			e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "table_membership_untreed", Table: table, HasTable: true})
		}
	}
}

// breakCellCode ends the line of code before the one that opens in the same cell: a grid joins the blocks of a cell, and two
// lines of code would read as one. The blank lines between them are line ends too.
func (e *Evidence) breakCellCode(owner *FlowCandidate) {
	part := e.readingPartition(owner)
	last := e.lastBlocks[part]
	if owner.Role != "code" || e.pending != nil || !truthy(e.activeCell) || last == nil || !equalValues(last.Entity, owner.Entity) ||
		equalValues(e.lastKeys[part].owner, owner.Owner) && e.paragraphStarts[ruleKey{owner.Owner, e.activeSlot}] == noLine {
		return
	}
	previous := lastSpan(last)
	if previous == nil || previous.LineBreak || !sameOrigin(e.origins[previous], e.tableOrigin()) {
		return
	}
	id, _ := owner.Owner.(int64)
	for range 1 + e.input.CodeBlanks[SlotKey{Owner: id, Slot: e.activeSlot}] {
		span := lineBreak()
		e.origins[span] = e.tableOrigin()
		push(last, span)
	}
}

func (e *Evidence) tableOrigin() *SpanOrigin {
	if !truthy(e.activeTable) {
		return &SpanOrigin{}
	}
	result := &SpanOrigin{Table: e.activeTable, HasTable: true, Copy: e.activeCopy, HasCopy: true}
	if truthy(e.activeCell) {
		result.Cell, result.HasCell = e.activeCell, true
	}
	if e.paragraphStart {
		result.ParagraphStart = true
		if e.captionStart != nil {
			result.CaptionStart, result.HasCaptionStart = e.captionStart, true
		}
	}
	return result
}

func sameOrigin(a, b *SpanOrigin) bool {
	if a == nil {
		a = &SpanOrigin{}
	}
	if b == nil {
		b = &SpanOrigin{}
	}
	return a.HasTable == b.HasTable && equalValues(a.Table, b.Table) &&
		a.HasCell == b.HasCell && equalValues(a.Cell, b.Cell) &&
		a.HasCopy == b.HasCopy && a.Copy == b.Copy &&
		a.HasLineIndent == b.HasLineIndent && a.LineIndentSP == b.LineIndentSP
}

func (e *Evidence) sameTableOrigin(span *Span) bool {
	current := e.tableOrigin()
	if current.ParagraphStart {
		return false
	}
	return sameOrigin(e.origins[span], current)
}

func (e *Evidence) rememberTableSpan(span *Span) *Span {
	if truthy(e.activeTable) {
		e.origins[span] = e.tableOrigin()
		e.paragraphStart = false
	}
	return span
}
