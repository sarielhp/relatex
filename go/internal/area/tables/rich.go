package tables

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// RichSource is RichTableEvidence::SOURCE (tablemodel.RichSource).
const RichSource = tablemodel.RichSource

var richTypes = []string{"cell", "row", "rule", "presence", "glyphs",
	"section", "caption", "nesting", "declared_header", "preamble"}

var alignments = map[string]string{"l": "l", "c": "c", "r": "r", "p": "l", "m": "l", "b": "l"}
var paragraphAlignments = map[string]string{"p": "top", "m": "middle", "b": "bottom"}

var cellFields = []string{"id", "table", "row", "column", "kind", "colspan", "rowspan", "vertical_align", "padding_sp"}

// rich is RichTableEvidence: executed array cells reconciled with the independently
// retained scalar flow slots. Native fragments remain explicit: pagination is not inferred
// from source text.
type rich struct {
	root            string
	tables02Enabled bool
	events          []RichEvent
	owners          map[string]FlowOwner
	readOwners      []any
	contexts        []ContextNode
	rulePaints      []RulePaint
	origins         map[*Span]*SpanOrigin
	cells           map[string]*CellDecl
	// upward are the upward_multirow diagnostics, one per \multirow{-n} cell (declare).
	upward  []*Diagnostic
	clamped []any
	// cutMultirows are the cut_multirow diagnostics of the table being projected (cutAtOccupiedRows),
	// reported once its grid stands.
	cutMultirows []*Diagnostic
	// droppedColumns are the dropped_columns diagnostics of the table being projected (dropHiddenColumns), reported with them.
	droppedColumns []*Diagnostic
	roles          map[string]string
	nesting        map[string]RichEvent
	// declared are the tagging project's header-rows settings by table (decision 111).
	declared    map[string]string
	preambles   map[string]*TablePreambleMeta
	blocks      []*Block
	diagnostics []*Diagnostic
	targets     []*Target
	// droppedMath are the occurrences of formulas in unprinted repeat cells a grid replaced:
	// no printed node reads them, so the document builds none.
	droppedMath []any
	// repeatedMath are the formula occurrences of the table being projected that the grid's canonical
	// copy of a repeated cell replaces (a longtable head on each page); dropped with the grid.
	repeatedMath []any
	// listScope reads the lists TeX set in the cells of the table being projected; cellLists are
	// they, by cell id (cellListScope.cellLists).
	listScope *cellListScope
	cellLists map[string][]*CellList
	// cellBlockList are the blocks of the cells of the table being projected, by cell id (cellBlocks).
	cellBlockList map[string][]*CellBlock
	// ruleColors is ruleInks, once read.
	ruleColors map[string]string
}

// ProjectRichTyped is the typed entry point for projecting native rich tables.
func ProjectRichTyped(in *RichInput) *RichOutput {
	e := newRich(in)
	projected := e.project()
	return &RichOutput{
		Blocks:      e.blocks,
		Diagnostics: e.diagnostics,
		Targets:     e.targets,
		DroppedMath: e.droppedMath,
		Projected:   projected,
	}
}

func newRich(in *RichInput) *rich {
	origins := in.Origins
	if origins == nil {
		origins = map[*Span]*SpanOrigin{}
	}
	e := &rich{
		root:            in.Root,
		tables02Enabled: in.Tables02Enabled,
		events:          in.Events,
		origins:         origins,
		owners:          map[string]FlowOwner{},
		readOwners:      in.ReadOwners,
		contexts:        in.Contexts,
		rulePaints:      in.RulePaints,
		cells:           map[string]*CellDecl{},
		nesting:         map[string]RichEvent{},
		declared:        map[string]string{},
		preambles:       map[string]*TablePreambleMeta{},
		blocks:          in.Blocks,
		diagnostics:     in.Diagnostics,
		targets:         in.Targets,
	}
	for _, owner := range in.FlowOwners {
		e.owners[key(owner.Owner)] = owner
	}
	for _, row := range e.events {
		if row.Type == "cell" {
			e.declare(row)
		}
	}
	e.roles = e.cellRoles()
	for _, row := range e.events {
		if row.Type == "nesting" {
			e.nesting[key(row.Table)] = row
		}
		if row.Type == "declared_header" {
			if !row.HasRows {
				fail("expected a string, got %T", row.rowsValue)
			}
			e.declared[key(row.Table)] = row.Rows
		}
		if row.Type == "preamble" && row.PreambleMeta != nil {
			e.preambles[key(row.Table)] = row.PreambleMeta
		}
	}
	return e
}

func (e *rich) project() (projected bool) {
	if len(e.events) == 0 {
		return false
	}
	message, failed := rescue(func() { projected = e.projectAll() })
	if failed {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unsupported_table_layout", Source: RichSource, Reason: message})
		return false
	}
	return projected
}

func (e *rich) projectAll() bool {
	if !e.tables02Enabled {
		fail("Rich tables require tables-0.2")
	}
	for _, row := range e.events {
		if row.Source != RichSource {
			fail("Unrecognized rich table provenance")
		}
	}
	snapshots, expected := e.snapshots()
	e.diagnostics = append(e.diagnostics, e.upward...)
	// Each table models or falls back to plain text on its own; a nested table first, so its
	// grid (or its text) becomes the content of its parent's cell.
	grouped := map[string][]*NativeRow{}
	tables := []any{}
	for _, row := range snapshots {
		table := row.Table
		if _, ok := grouped[key(table)]; !ok {
			tables = append(tables, table)
		}
		grouped[key(table)] = append(grouped[key(table)], row)
	}
	for _, table := range expected {
		if !containsEql(tables, table) {
			tables = append(tables, table)
		}
	}
	projected := false
	for _, table := range e.nestedFirst(tables) {
		rows, ok := grouped[key(table)]
		if e.projectNested(table, rows, ok) {
			projected = true
		}
	}
	return projected
}

// snapshots is the captured native rows and the tables whose presence was recorded. A
// tabular holding only images (a grid of subfigures) has no glyphs or rules to place; its
// images read in the flow.
func (e *rich) snapshots() (kept []*NativeRow, expected []any) {
	rows := []*NativeRow{}
	for _, row := range e.events {
		if row.Type == "presence" && !containsEql(expected, row.Table) {
			expected = append(expected, row.Table)
		}
		if row.Type == "row" && row.RowSnapshot != nil {
			rows = append(rows, row.RowSnapshot)
		}
	}
	expected = tablemodel.SortValues(expected)
	for _, row := range rows {
		empty := true
		for _, cell := range row.Cells {
			empty = empty && toI(cell.Glyphs) == 0 && toI(cell.Rules) == 0
		}
		if !empty || contains(expected, row.Table) {
			kept = append(kept, row)
		}
	}
	return kept, expected
}

// nestedFirst orders tables by nesting depth, deepest first, then by number.
func (e *rich) nestedFirst(tables []any) []any {
	depths := map[string]int{}
	for _, table := range tables {
		depths[key(table)] = e.depth(table)
	}
	slices.SortStableFunc(tables, func(a, b any) int {
		if order := depths[key(b)] - depths[key(a)]; order != 0 {
			return order
		}
		return compareNumbers(a, b)
	})
	return tables
}

func (e *rich) cellRoles() map[string]string {
	result := map[string]string{}
	for _, row := range e.events {
		if row.Type != "section" {
			continue
		}
		role, _ := row.Role.(string)
		if !slices.Contains(tablemodel.SectionRoles, role) || role == "caption" || role == "body" {
			fail("Unknown native table section")
		}
		for _, id := range row.Cells {
			if !equalValues(e.cell(id).Table, row.Table) {
				fail("Section refers to a foreign table cell")
			}
			if prior, ok := result[key(id)]; ok && prior != role {
				fail("Cell has multiple native section roles")
			}
			result[key(id)] = role
		}
	}
	for _, row := range e.events {
		if row.Type != "caption" {
			continue
		}
		if !equalValues(e.cell(row.Cell).Table, row.Table) {
			fail("Caption refers to a foreign table cell")
		}
		result[key(row.Cell)] = "caption"
	}
	return result
}

func (e *rich) cell(id any) *CellDecl {
	cell, ok := e.cells[key(id)]
	if !ok {
		missing(id)
	}
	return cell
}

func (e *rich) owner(id any) FlowOwner {
	owner, ok := e.owners[key(id)]
	if !ok {
		missing(id)
	}
	return owner
}

func (e *rich) role(id any) string {
	if role, ok := e.roles[key(id)]; ok {
		return role
	}
	return "body"
}

func (e *rich) declare(record RichEvent) {
	if record.MalformedCell || record.CellDecl == nil {
		fail("Malformed rich cell declaration")
	}
	cell := *record.CellDecl
	if _, ok := e.cells[key(cell.ID)]; ok {
		fail("Duplicate rich cell declaration")
	}
	cell = wholeRowspan(cell)
	// \multirow{-n} spans the n rows ending at its own; the rows above keep their own cells,
	// so the content stays in its row.
	if rowspan, ok := cell.Rowspan.(int64); ok && rowspan < 0 {
		e.upward = append(e.upward, &Diagnostic{
			Code: "upward_multirow", Table: cell.Table, HasTable: true, Cell: cell.ID,
			Row: cell.Row, Column: cell.Column, Rowspan: -rowspan,
		})
		cell.Rowspan = int64(1)
	}
	for _, value := range []any{cell.ID, cell.Table, cell.Row, cell.Column, cell.Colspan, cell.Rowspan} {
		if !isPositive(value) {
			fail("Unsupported rich cell span or coordinates")
		}
	}
	if !cell.HasKind || alignments[cell.Kind] == "" {
		fail("Unsupported native column type")
	}
	e.cells[key(cell.ID)] = &cell
}

// wholeRowspan: \multirow takes a fractional row count to fine-tune the height its content is
// centred in (bigdelim's \rdelim\}{2.2}{3mm} sets a brace over 2.2 rows; tamarin lecture 1); the
// cell covers the nearest whole number of rows, at least one, in the count's direction.
func wholeRowspan(cell CellDecl) CellDecl {
	fraction, ok := cell.Rowspan.(canonjson.Float)
	if !ok || math.IsNaN(float64(fraction)) || math.IsInf(float64(fraction), 0) {
		return cell
	}
	rows := int64(math.Max(1, math.Round(math.Abs(float64(fraction)))))
	if fraction < 0 {
		rows = -rows
	}
	cell.Rowspan = rows
	return cell
}

// origin is the span's table origin (zero value when it has none).
func (e *rich) origin(sp *Span) SpanOrigin {
	if orig, ok := e.origins[sp]; ok && orig != nil {
		return *orig
	}
	return SpanOrigin{}
}

func (e *rich) spans() []*Span {
	result := []*Span{}
	for _, block := range e.blocks {
		result = append(result, block.Content...)
	}
	return result
}

func tableID(table any) string { return "rich-t" + tablemodel.Inspect(table) }

func (e *rich) depth(table any) int {
	nesting, ok := e.nesting[key(table)]
	if !ok || !truthy(nesting.Parent) {
		return 0
	}
	return 1 + e.depth(nesting.Parent)
}

// projectNested projects one table: false when it reads as text.
func (e *rich) projectNested(table any, rows []*NativeRow, captured bool) (projected bool) {
	defer e.adoptNested(table)
	message, failed := rescue(func() { projected = e.projectNestedTable(table, rows, captured) })
	if failed {
		if !e.plainLabel(table) {
			e.diagnostics = append(e.diagnostics, &Diagnostic{
				Code: "unsupported_table_layout", Source: RichSource, Reason: message, Table: table, HasTable: true,
			})
		}
		return false
	}
	return projected
}

// plainLabel is a table that is one cell and paints no rule: a label set in a tabular (an Inkscape
// pdf_tex figure puts every label in `\smash{\begin{tabular}[t]{l}..`). Reading it as text loses no
// grid, so it is not reported as an unmodeled table.
func (e *rich) plainLabel(table any) bool {
	cells, rules := 0, int64(0)
	for _, row := range e.events {
		if !equalValues(row.Table, table) && row.Type != "cell" {
			continue
		}
		switch row.Type {
		case "cell":
			if row.CellDecl != nil && equalValues(row.CellDecl.Table, table) {
				cells++
			}
		case "presence":
			if row.Counts != nil {
				rules += asInt(row.Counts.Rules) + asInt(row.Counts.RowRules)
			}
		}
	}
	return cells == 1 && rules == 0
}

func (e *rich) projectNestedTable(table any, rows []*NativeRow, captured bool) bool {
	for _, row := range e.diagnostics {
		if row.Code == "table_inside_formula" && equalValues(row.Table, table) {
			e.adoptNested(table)
			return false
		}
	}
	present := false
	for _, row := range e.events {
		present = present || (row.Type == "presence" && equalValues(row.Table, table))
	}
	if !captured || !present {
		fail("Uncaptured native rich table rows")
	}
	e.projectTable(table, rows)
	return true
}

// adoptNested: a nested table's grid, or its text when it reads as text, is its parent
// cell's content.
func (e *rich) adoptNested(table any) {
	nesting, ok := e.nesting[key(table)]
	if !ok {
		return
	}
	spans := e.spans()
	parent := &SpanOrigin{Table: nesting.Parent, HasTable: true, Cell: nesting.Cell, HasCell: true, Copy: int64(0), HasCopy: true}
	for _, sp := range spans {
		orig := e.origin(sp)
		if orig.HasTable && orig.HasCell && equalValues(orig.Table, parent.Table) && equalValues(orig.Cell, parent.Cell) {
			if !orig.HasCopy {
				missing("copy")
			}
			parent.Copy = orig.Copy
			break
		}
	}
	for _, sp := range spans {
		orig := e.origin(sp)
		if (orig.HasTable && equalValues(orig.Table, table)) || sp.ID == tableID(table) {
			cp := *parent
			e.origins[sp] = &cp
		}
	}
}

// selectedSpans are the reading spans of a table, less those of a cell no native row holds: a
// repeated head or foot cell a longtable measured but never printed (the table fits its first
// page) is returned apart as unprinted, so the grid replaces its text (its formulas are dropped
// with it, see droppedMath); any other cell outside the
// rows (the caption a class typesets in a table cell, as deluxetable does) stays in the flow as
// prose.
func (e *rich) selectedSpans(table any, rows []*NativeRow) (selected, unprinted []*Span) {
	captured := map[string]bool{}
	for _, row := range rows {
		for _, entry := range row.Cells {
			captured[key(entry.Cell)] = true
		}
	}
	for _, sp := range e.spans() {
		orig := e.origin(sp)
		if !orig.HasTable || !equalValues(orig.Table, table) {
			continue
		}
		switch {
		case !orig.HasCell || captured[key(orig.Cell)]:
			selected = append(selected, sp)
		case slices.Contains([]string{"repeat_head", "repeat_foot"}, e.role(orig.Cell)):
			unprinted = append(unprinted, sp)
		}
	}
	return selected, unprinted
}

func (e *rich) projectTable(table any, rows []*NativeRow) {
	rows = printedOrder(rows)
	e.verifyNativeCoverage(table, rows)
	selected, unprinted := e.selectedSpans(table, rows)
	if len(selected) == 0 && e.pageDecoration(rows) {
		return
	}
	if len(selected) == 0 {
		fail("Rich table has no retained reading body")
	}
	e.repeatedMath = nil
	e.listScope, e.cellLists, e.cellBlockList = e.newCellListScope(selected), map[string][]*CellList{}, map[string][]*CellBlock{}
	content, order := e.cellContent(selected)
	e.verifyKeptMath(selected, content, order)
	e.cutMultirows = nil
	e.droppedColumns = nil
	grid := e.buildGrid(table, rows, content, order)
	// The layout every output draws is computed here, so a table it cannot draw falls back alone.
	checkGridLayout(e.root, grid)
	// Text of the table outside its cells (notes set in its scope) stays in the flow as prose.
	inCells := slices.Clone(unprinted)
	for _, sp := range selected {
		if e.origin(sp).HasCell || decorative(sp) {
			inCells = append(inCells, sp)
		}
	}
	// Every check raises before the reading changes, so a table that fails leaves it intact.
	e.removeProvenDiagnostics(table)
	gridSpan := &Span{Type: "table_grid", ID: tableID(table), Grid: grid}
	e.replaceSpans(inCells, gridSpan)
	e.recordTableDiagnostics(table, unprinted)
}

func (e *rich) verifyKeptMath(selected []*Span, content map[string][]*Span, order []string) {
	kept := slices.Clone(e.repeatedMath)
	for _, id := range order {
		for _, sp := range content[id] {
			if sp.Type == "math" && truthy(sp.Occurrence) {
				kept = append(kept, sp.Occurrence)
			}
		}
	}
	for _, sp := range selected {
		if sp.Type == "math" && !contains(kept, sp.Occurrence) {
			fail("Rich table drops a formula of a repeated cell")
		}
	}
}

func (e *rich) recordTableDiagnostics(table any, unprinted []*Span) {
	for _, gone := range unprinted {
		if gone.Type == "math" && truthy(gone.Occurrence) {
			e.droppedMath = append(e.droppedMath, gone.Occurrence)
		}
	}
	e.droppedMath = append(e.droppedMath, e.repeatedMath...)
	if containsEql(e.clamped, table) {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "clamped_multirow", Table: table, HasTable: true})
	}
	e.diagnostics = append(e.diagnostics, e.cutMultirows...)
	e.diagnostics = append(e.diagnostics, e.droppedColumns...)
}

// rowOrder is a native row's sort key: [page, *origin_sp.reverse].
func rowOrder(row *NativeRow) []any {
	origin := slices.Clone(row.OriginSP)
	slices.Reverse(origin)
	return append([]any{row.Page}, origin...)
}

// cellContent is each cell's canonical content (its first copy, trimmed), by cell id in
// first-appearance order.
func (e *rich) cellContent(spans []*Span) (map[string][]*Span, []string) {
	blocks := e.spanBlocks()
	byCell := map[string][]*Span{}
	order := []string{}
	for _, sp := range spans {
		orig := e.origin(sp)
		if !orig.HasCell {
			continue
		}
		id := key(orig.Cell)
		if _, seen := byCell[id]; !seen {
			order = append(order, id)
		}
		byCell[id] = append(byCell[id], sp)
	}
	result := map[string][]*Span{}
	for _, id := range order {
		canonical := e.canonicalCellCopy(byCell[id])
		lines := e.rowLines(e.origin(canonical[0]).Cell, e.paragraphsApart(canonical, blocks))
		trimmed, offset := trimCellContent(lines)
		result[id] = trimmed
		lists := e.listScope.cellLists(lines[offset : offset+len(trimmed)])
		if lists != nil {
			e.cellLists[id] = lists
		}
		if cellBlks := e.cellBlocks(lines[offset:offset+len(trimmed)], lists); cellBlks != nil {
			e.cellBlockList[id] = cellBlks
		}
	}
	return result, order
}

func (e *rich) canonicalCellCopy(spans []*Span) []*Span {
	copies := map[string][]*Span{}
	copyOrder := []string{}
	for _, sp := range spans {
		orig := e.origin(sp)
		if !orig.HasCopy {
			missing("copy")
		}
		name := key(orig.Copy)
		if _, seen := copies[name]; !seen {
			copyOrder = append(copyOrder, name)
		}
		copies[name] = append(copies[name], sp)
	}
	canonical := copies[copyOrder[0]]
	for _, name := range copyOrder[1:] {
		if !repeatsCell(copies[name], canonical) {
			fail("Repeated table cell changed retained content")
		}
		e.repeatedMath = append(e.repeatedMath, mathOccurrences(copies[name])...)
	}
	return canonical
}

// repeatsCell: a later print of a cell reads what its first one reads. The grid of a table nested in the cell holds the rows of
// all the prints and stands in the first print alone (adoptNested); tablemodel.RowPrint gives each print its rows, or declares the
// loss.
func repeatsCell(later, first []*Span) bool {
	nested := func(sp *Span) bool { return sp.Type == "table_grid" }
	if !slices.ContainsFunc(later, nested) {
		first = slices.DeleteFunc(slices.Clone(first), nested)
	}
	return sameSpansWithoutOccurrences(later, first)
}

// spanBlocks maps each reading span to the position of the block that holds it.
func (e *rich) spanBlocks() map[*Span]int {
	result := map[*Span]int{}
	for index, block := range e.blocks {
		for _, sp := range block.Content {
			result[sp] = index
		}
	}
	return result
}

// blockBreaks puts a line break between two text spans of a cell that two blocks hold and that
// meet without a space: the rows of a nested table (an author block's "Gryz" over "York
// University") are paragraphs of their own, and the spans alone would read as one word.
func blockBreaks(content []*Span, blocks map[*Span]int) []*Span {
	result := make([]*Span, 0, len(content)+2)
	for index, sp := range content {
		if index > 0 && blocks[sp] != blocks[content[index-1]] && wordsMeet(content[index-1], sp) {
			result = append(result, &Span{Type: "text", Text: " ", HasText: true, LineBreak: true, HasLineBreak: true})
		}
		result = append(result, sp)
	}
	return result
}

// wordsMeet: the left text span ends and the right one starts with a letter or digit, or a letter stands right behind the sign that ends
// words ("One:" beside a small page).
func wordsMeet(left, right *Span) bool {
	if left.Type != "text" || right.Type != "text" || left.LineBreak {
		return false
	}
	end, _ := utf8.DecodeLastRuneInString(left.Text)
	start, _ := utf8.DecodeRuneInString(right.Text)
	return isWordRune(end) && isWordRune(start) || strings.ContainsRune(".:;,!?", end) && unicode.IsLetter(start)
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// mathOccurrences are the occurrence ids of the formulas in a cell copy.
func mathOccurrences(content []*Span) []any {
	result := []any{}
	for _, sp := range content {
		if sp.Type == "math" && truthy(sp.Occurrence) {
			result = append(result, sp.Occurrence)
		}
	}
	return result
}

func trimCellContent(content []*Span) (trimmed []*Span, offset int) {
	result := make([]*Span, len(content))
	for index, sp := range content {
		result[index] = sp.Clone()
	}
	blank := func(sp *Span) bool {
		return sp.Type == "text" && stripSpace(sp.Text) == ""
	}
	for len(result) > 0 && blank(result[0]) {
		result = result[1:]
		offset++
	}
	for len(result) > 0 && blank(result[len(result)-1]) {
		result = result[:len(result)-1]
	}
	if len(result) > 0 && result[0].Type == "text" {
		result[0].Text = lstripSpace(result[0].Text)
		result[0].HasText = true
	}
	if len(result) > 0 && result[len(result)-1].Type == "text" {
		result[len(result)-1].Text = rstripSpace(result[len(result)-1].Text)
		result[len(result)-1].HasText = true
	}
	return result, offset
}

// pageDecoration: a table set in a page header or footer (a running tabular) is kept as a
// page decoration, not read: none of its text's owners occurs in the reading. Shipped glyphs
// that are neither read nor decoration are reported unclassified, so nothing is lost here.
// replaceSpans puts the table where its first selected span was and removes the others;
// a block left empty goes, and what pointed to it points to the table's block.
func (e *rich) replaceSpans(selected []*Span, table *Span) {
	ids := spanSet(selected)
	first := e.blockHolding(ids)
	insertTable(e.blocks, ids, table)
	removed := e.dropEmptyBlocks()
	fixTargets(e.blocks, e.targets, removed, first)
}

// spanSet is the selected spans, by pointer.
func spanSet(spans []*Span) map[*Span]bool {
	ids := map[*Span]bool{}
	for _, sp := range spans {
		ids[sp] = true
	}
	return ids
}

// blockHolding is the first block holding a selected span.
func (e *rich) blockHolding(ids map[*Span]bool) *Block {
	for _, block := range e.blocks {
		if slices.ContainsFunc(block.Content, func(sp *Span) bool { return ids[sp] }) {
			return block
		}
	}
	return nil
}

// insertTable puts table where the first selected span was and removes the others.
func insertTable(blocks []*Block, ids map[*Span]bool, table *Span) {
	inserted := false
	for _, block := range blocks {
		content := []*Span{}
		for _, sp := range block.Content {
			switch {
			case !ids[sp]:
				content = append(content, sp)
			case !inserted:
				inserted = true
				content = append(content, table)
			}
		}
		block.Content = content
	}
}

// dropEmptyBlocks removes the blocks left empty and returns their ids.
func (e *rich) dropEmptyBlocks() []any {
	removed := []any{}
	kept := []*Block{}
	for _, block := range e.blocks {
		if len(block.Content) == 0 {
			removed = append(removed, block.ID)
		} else {
			kept = append(kept, block)
		}
	}
	e.blocks = kept
	return removed
}

// fixTargets points what referred to a removed block at the table's block.
func fixTargets(blocks []*Block, targets []*Target, removed []any, first *Block) {
	for _, target := range targets {
		if contains(removed, target.Block) {
			target.Block = firstID(first)
		}
	}
	for _, block := range blocks {
		for _, sp := range flat(block.Content) {
			if sp.HasTargetBlock && contains(removed, sp.TargetBlock) {
				sp.TargetBlock = firstID(first)
			}
		}
	}
}

// firstID is first.fetch('id'); Ruby fails with NoMethodError (not rescued) without one.
func firstID(block *Block) string {
	if block == nil {
		panic("tables: undefined method 'fetch' for nil")
	}
	if !block.HasID {
		missing("id")
	}
	return block.ID
}

// flat is PaperInline.flat: the spans of a reading, the content of each table's cells in
// row and column order in place of the table.
func flat(content []*Span) []*Span {
	result := []*Span{}
	for _, sp := range content {
		if sp.Type != "table_grid" || sp.Grid == nil {
			result = append(result, sp)
			continue
		}
		cells := slices.Clone(sp.Grid.Cells)
		slices.SortStableFunc(cells, func(a, b *GridCell) int {
			if a.Row != b.Row {
				return compareNumbers(a.Row, b.Row)
			}
			return compareNumbers(a.Column, b.Column)
		})
		for _, cell := range cells {
			result = append(result, flat(cell.Content)...)
		}
	}
	return result
}
