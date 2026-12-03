package tables

import (
	"strings"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

func (e *rich) pageDecoration(rows []*NativeRow) bool {
	owners := []any{}
	for _, row := range rows {
		for _, cell := range row.Cells {
			for _, run := range cell.Runs {
				if !containsEql(owners, run.Owner) {
					owners = append(owners, run.Owner)
				}
			}
		}
	}
	for _, owner := range owners {
		if containsEql(e.readOwners, owner) {
			return false
		}
	}
	return len(owners) > 0
}

func decorative(sp *Span) bool {
	return sp.Type == "text" && stripSpace(strings.ReplaceAll(sp.Text, "[rule]", "")) == ""
}

func (e *rich) verifyNativeCoverage(table any, rows []*NativeRow) {
	presences := []RichEvent{}
	for _, row := range e.events {
		if row.Type == "presence" && equalValues(row.Table, table) {
			presences = append(presences, row)
		}
	}
	byPage := map[string][]*NativeRow{}
	pages := []any{}
	for _, row := range rows {
		page := row.Page
		if _, ok := byPage[key(page)]; !ok {
			pages = append(pages, page)
		}
		byPage[key(page)] = append(byPage[key(page)], row)
	}
	presencePages := make([]any, len(presences))
	for i, presence := range presences {
		presencePages[i] = presence.Page
	}
	if !equalValues(tablemodel.SortValues(presencePages), tablemodel.SortValues(pages)) {
		fail("Rich table physical pages differ")
	}
	for _, presence := range presences {
		page := presence.Page
		pageRows, ok := byPage[key(page)]
		if !ok {
			missing(page)
		}
		cells := []*NativeRowCell{}
		fills := int64(0)
		for _, row := range pageRows {
			cells = append(cells, row.Cells...)
			fills += row.BlankFills
		}
		e.verifyPresence(table, presence, cells, fills)
	}
}

// verifyPresence: fills are the colour fills of empty cells (colortbl's \rowcolor across a
// \multirow), row paint that no cell entry holds.
func (e *rich) verifyPresence(table any, presence RichEvent, cells []*NativeRowCell, fills int64) {
	page := presence.Page
	glyphCounts := make([]any, len(cells))
	ruleCounts := make([]any, len(cells))
	for i, cell := range cells {
		glyphCounts[i] = cell.Glyphs
		ruleCounts[i] = cell.Rules
	}
	expectedGlyphs := tablemodel.Sum(glyphCounts)
	expectedRules := add(tablemodel.Sum(ruleCounts), fills)
	counts := presence.Counts
	// Every row glyph is in a cell; glyphs outside the rows are read as prose.
	if !(number(counts.Glyphs) >= number(expectedGlyphs)) || !equalValues(counts.RowGlyphs, expectedGlyphs) ||
		!equalValues(counts.RowRules, expectedRules) || !(number(counts.Rules) >= number(expectedRules)) {
		fail("Rich table native nodes are not fully attributed to cells and decorations")
	}
	outside := int64(0)
	ink := []any{}
	for _, row := range e.events {
		if row.Type == "rule" && equalValues(row.Table, table) && equalValues(row.Page, page) &&
			row.Rule != nil && equalValues(row.Rule.InRow, false) {
			outside++
		}
		if row.Type == "glyphs" && equalValues(row.Table, table) && equalValues(row.Page, page) {
			ink = append(ink, row.paintedGlyphCount())
		}
	}
	if !equalValues(sub(counts.Rules, expectedRules), outside) {
		fail("Uncovered rich table decorations")
	}
	if !equalValues(tablemodel.Sum(ink), counts.Glyphs) {
		fail("Rich table glyph paint coverage differs")
	}
	for _, cell := range cells {
		e.verifyCellSlots(cell, table)
	}
}

// insertedText: text an `@{...}` column insertion sets inside the cell's box (`l@{\quad=\quad}l`: the "=" is part of the
// first column's v-part, after the cell's own hook ended): its item names the table and no cell of it. The cell's runs are
// built from the glyphs inside its box, so such an item in them is the cell's (papers3/0655's nomenclature longtable*).
// The cell it names, if any, is an enclosing table's whose hook is still open (a tabular nested in a cell,
// 20261125-cov-tables-tree-note-nested); cellTable is the table of a declared cell (nil: none).
func insertedText(item FlowItem, table any, cellTable func(any) any) bool {
	if !item.HasTable || !equalValues(item.Table, table) {
		return false
	}
	if !item.HasTableCell {
		return true
	}
	owner := cellTable(item.TableCell)
	return owner != nil && !equalValues(owner, table)
}

// cellTable is the table a declared cell belongs to (nil: no such cell).
func (e *rich) cellTable(id any) any {
	if cell, ok := e.cells[key(id)]; ok {
		return cell.Table
	}
	return nil
}

func (e *rich) verifyCellSlots(cell *NativeRowCell, table any) {
	source := e.cell(cell.Cell)
	if !equalValues(source.Table, table) {
		fail("Cell belongs to another table")
	}
	if !isZero(cell.UnownedGlyphs) {
		fail("Unbound native rich cell glyphs")
	}
	seen := e.countCellRunSlots(cell, table, source.ID)
	missingRules := cell.UnownedRules
	layoutGlyphs := defaultZero(cell.LayoutGlyphs)
	rules := cell.Rules
	coverage := sub(sub(add(cell.Glyphs, rules), missingRules), layoutGlyphs)
	// A picture's ink is covered by the picture's one slot.
	coverage = add(sub(coverage, defaultZero(cell.GraphicInk)), defaultZero(cell.Graphics))
	if number(missingRules) >= 0 && number(missingRules) <= number(rules) && equalValues(int64(seen), coverage) {
		return
	}
	fail("Rich cell scalar/native node coverage differs")
}

func defaultZero(value any) any {
	if value == nil {
		return int64(0)
	}
	return value
}

func (e *rich) countCellRunSlots(cell *NativeRowCell, table, sourceID any) int {
	seen := map[string]bool{}
	for _, run := range cell.Runs {
		items := e.owner(run.Owner).Items
		if !positive(run.First) || number(run.First) > number(run.Last) || number(run.Last) > float64(len(items)) {
			fail("Invalid native cell flow range")
		}
		for index := asInt(run.First); index <= asInt(run.Last); index++ {
			item := fetchIndex(items, index-1)
			native := (item.HasTable && item.HasTableCell && equalValues(item.Table, table) && equalValues(item.TableCell, sourceID)) ||
				insertedText(item, table, e.cellTable)
			name := key(run.Owner, index)
			unique := !seen[name]
			seen[name] = true
			if !native || !unique {
				fail("Repeated or foreign rich cell slot")
			}
		}
	}
	return len(seen)
}

func (e *rich) removeProvenDiagnostics(table any) {
	observed, observedValues := e.observedRunningRules(table)
	captured := e.capturedRunningRules(table)
	if !equalValues(tablemodel.SortValues(observedValues), tablemodel.SortValues(captured)) {
		fail("Uncovered running rich table rules")
	}
	unsupported := []*Diagnostic{}
	unsupportedSlots := []any{}
	for _, row := range e.diagnostics {
		if row.Code == "unsupported_reading_node" && equalValues(row.Table, table) {
			unsupported = append(unsupported, row)
			unsupportedSlots = append(unsupportedSlots, []any{row.Owner, row.Slot})
		}
	}
	if !equalValues(tablemodel.SortValues(e.scalarRuleSlots(table)), tablemodel.SortValues(unsupportedSlots)) {
		fail("Uncovered scalar rich table rules")
	}
	drop := map[*Diagnostic]bool{}
	for _, d := range observed {
		drop[d] = true
	}
	for _, d := range unsupported {
		drop[d] = true
	}
	kept := make([]*Diagnostic, 0, len(e.diagnostics))
	for _, row := range e.diagnostics {
		if !drop[row] {
			kept = append(kept, row)
		}
	}
	e.diagnostics = kept
}

func (e *rich) observedRunningRules(table any) ([]*Diagnostic, []any) {
	observed := []*Diagnostic{}
	values := []any{}
	for _, row := range e.diagnostics {
		if row.Code == "unclassified_running_rule" && equalValues(row.Table, table) {
			observed = append(observed, row)
			values = append(values, []any{row.Page, row.Width, row.Height, row.Depth, row.BoxHeight, row.BoxDepth, row.BoxKind})
		}
	}
	return observed, values
}

func (e *rich) capturedRunningRules(table any) []any {
	// Leaders are counted with the table's paint; only rule nodes are audited as running rules.
	captured := []any{}
	for _, row := range e.events {
		if row.Type != "rule" || row.Rule == nil || !equalValues(row.Table, table) {
			continue
		}
		r := row.Rule
		if (equalValues(r.Height, int64(runningSize)) || equalValues(r.Depth, int64(runningSize))) && !truthy(r.NativeLeader) {
			captured = append(captured, []any{r.Page, r.Width, r.Height, r.Depth, r.BoxHeight, r.BoxDepth, r.BoxKind})
		}
	}
	return captured
}

// scalarRuleSlots is the [owner, slot] of each captured rule the flow retained as an
// unsupported item.
func (e *rich) scalarRuleSlots(table any) []any {
	slots := []any{}
	for _, row := range e.events {
		if row.Type != "rule" || row.Rule == nil || !equalValues(row.Table, table) ||
			!row.Rule.HasOwner || !row.Rule.HasSlot {
			continue
		}
		item := fetchIndex(e.owner(row.Rule.Owner).Items, number64(row.Rule.Slot)-1)
		if item.Type == "unsupported" {
			slots = append(slots, []any{row.Rule.Owner, row.Rule.Slot})
		}
	}
	return slots
}
