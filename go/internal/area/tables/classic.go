// Package tables is the Go port of the table evidence of the reading: TableEvidence (a
// classic tabular, with TableGrid and TableGridShape) and RichTableEvidence (array cells,
// with RichTable and the checks of RichTableLayout). Only a complete, independently
// attributed table replaces the flat rule and text slots of the reading; a table that
// fails reads as text, with a diagnostic, as in the Ruby reference.
package tables

import (
	"github.com/sarielhp/relatex/internal/tablemodel"
)

const classicSource = "native-classic-alignment"

var (
	snapshotFields = []string{"seq", "kind", "type", "source", "page", "snapshot"}
	presenceFields = []string{"seq", "kind", "type", "source", "page", "table", "glyphs", "rules"}
)

// runningSize is the size TeX gives a running rule dimension.
const runningSize = -1_073_741_824

// classic is TableEvidence.
type classic struct {
	root            string
	tables01Enabled bool
	flowOwners      []FlowOwner
	styles          ClassicStyleAdapter
	snapshots       []ClassicSnapshotEvent
	presences       []ClassicPresenceEvent
	diagnostics     []*Diagnostic
}

// plan is one snapshot bound to the reading block it replaces.
type plan struct {
	block  *Block
	record ClassicSnapshotEvent
	glyphs int64
	span   *Span
}

// ProjectTyped is the typed entry point for projecting classic tables.
func ProjectTyped(in *ClassicInput) *ClassicOutput {
	e := &classic{
		root:            in.Root,
		tables01Enabled: in.Tables01Enabled,
		flowOwners:      in.FlowOwners,
		styles:          in.Styles,
		snapshots:       in.Snapshots,
		presences:       in.Presences,
		diagnostics:     in.Diagnostics,
	}
	if message, failed := rescue(func() { e.project(in.Blocks) }); failed {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unsupported_table_layout", Reason: message})
	}
	return &ClassicOutput{Blocks: in.Blocks, Diagnostics: e.diagnostics}
}

func (e *classic) project(blocks []*Block) {
	if len(e.snapshots) == 0 && len(e.presences) == 0 {
		return
	}
	if !e.tables01Enabled {
		fail("Tables require their declared extension")
	}
	e.unbuilt()
	if len(e.snapshots) == 0 && len(e.presences) == 0 {
		return
	}
	used := []any{}
	plans := make([]plan, 0, len(e.snapshots))
	for _, record := range e.snapshots {
		plans = append(plans, e.plan(record, blocks, &used))
	}
	e.verifyPresence(plans)
	rules := e.verifyRunningRules(plans)
	horizontal := e.horizontalDiagnostics(plans)
	for _, entry := range plans {
		entry.block.Content = []*Span{entry.span}
	}
	drop := map[*Diagnostic]bool{}
	for _, row := range rules {
		drop[row] = true
	}
	for _, row := range horizontal {
		drop[row] = true
	}
	kept := make([]*Diagnostic, 0, len(e.diagnostics))
	for _, row := range e.diagnostics {
		if !drop[row] {
			kept = append(kept, row)
		}
	}
	e.diagnostics = kept
}

// unbuilt: a package that replaces \@array (arydshln, mdwtab) builds tables the hooks never
// see: no preamble is recorded. Each such table reads as text on its own.
func (e *classic) unbuilt() {
	ids := []any{}
	for _, record := range e.snapshots {
		if bad, ok := record.SnapshotID.(nonMapSentinel); ok {
			fail("%T does not have #dig method", bad.value)
		}
		if !record.SnapshotHasPre && !containsEql(ids, record.SnapshotID) {
			ids = append(ids, record.SnapshotID)
		}
	}
	for _, id := range ids {
		e.diagnostics = append(e.diagnostics, &Diagnostic{
			Code: "unsupported_table_layout", Table: id, HasTable: true,
			Reason: `a package replacing \@array (arydshln, mdwtab) built it`,
		})
	}
	snapshots := []ClassicSnapshotEvent{}
	for _, record := range e.snapshots {
		if !contains(ids, record.SnapshotID) {
			snapshots = append(snapshots, record)
		}
	}
	presences := []ClassicPresenceEvent{}
	for _, record := range e.presences {
		if !contains(ids, record.Table) {
			presences = append(presences, record)
		}
	}
	e.snapshots, e.presences = snapshots, presences
}

func classicProvenance(validKeys bool, source string, page any) {
	if validKeys && source == classicSource && isPositive(page) {
		return
	}
	fail("Invalid native table provenance")
}

func (e *classic) plan(record ClassicSnapshotEvent, blocks []*Block, used *[]any) plan {
	classicProvenance(record.ValidKeys, record.Source, record.Page)
	if record.snapshotError != nil {
		panic(record.snapshotError)
	}
	reader := newGrid(record.snapshot, e.flowOwners, e.styles)
	grid := reader.decode()
	validateClassicShape(e.root, grid)
	var owner *FlowOwner
	for i := range e.flowOwners {
		if equalValues(e.flowOwners[i].Owner, reader.owner) {
			owner = &e.flowOwners[i]
			break
		}
	}
	if owner == nil || !less(owner.Seq, record.Seq) {
		fail("Premature table snapshot")
	}
	var block *Block
	for _, candidate := range blocks {
		if equalValues(candidate.Owner, reader.owner) && equalValues(candidate.Pages, []any{record.Page}) && !contains(*used, candidate.ID) {
			block = candidate
			break
		}
	}
	if block == nil || !sameSpanContent(block.Content, reader.flatContent()) {
		fail("Missing or changed table reading body")
	}
	*used = append(*used, block.ID)
	return plan{
		block: block, record: record, glyphs: reader.slotCount,
		span: &Span{Type: "table_grid", ID: "t" + tablemodel.Inspect(int64(len(*used))), ClassicGrid: grid},
	}
}

// groups is the plans by [page, table].
func groups(plans []plan) map[string][]plan {
	result := map[string][]plan{}
	for _, entry := range plans {
		name := key(entry.record.Page, entry.record.SnapshotID)
		result[name] = append(result[name], entry)
	}
	return result
}

func (e *classic) verifyPresence(plans []plan) {
	expected := map[string]string{}
	for name, entries := range groups(plans) {
		var glyphs, rules int64
		for _, entry := range entries {
			glyphs += entry.glyphs
			grid := entry.span.ClassicGrid
			rules += int64(len(grid.HorizontalBorders))
			for _, row := range grid.Rows {
				for _, cell := range row {
					rules += int64(len(cell.Borders))
				}
			}
		}
		expected[name] = key(glyphs, rules)
	}
	observed := map[string]string{}
	for _, record := range e.presences {
		classicProvenance(record.ValidKeys, record.Source, record.Page)
		name := key(record.Page, record.Table)
		_, seen := observed[name]
		glyphs, glyphsInt := record.Glyphs.(int64)
		rules, rulesInt := record.Rules.(int64)
		if seen || !isInt(record.Table) || !isPositive(record.Table) || !glyphsInt || !rulesInt || glyphs < 0 || rules < 0 {
			fail("Ambiguous native table presence")
		}
		observed[name] = key(glyphs, rules)
	}
	if !sameStrings(observed, expected) {
		fail("Uncovered native table nodes")
	}
}

func sameStrings(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for name, value := range left {
		if other, ok := right[name]; !ok || other != value {
			return false
		}
	}
	return true
}

func (e *classic) verifyRunningRules(plans []plan) []*Diagnostic {
	selected := e.runningRuleDiagnostics()
	observed := observedRunningRules(selected)
	expected := expectedRunningRules(plans)
	if !sameGroups(observed, expected) {
		fail("Uncovered running table borders")
	}
	return selected
}

// runningRuleDiagnostics are the unclassified running-rule rows of a table.
func (e *classic) runningRuleDiagnostics() []*Diagnostic {
	selected := []*Diagnostic{}
	for _, row := range e.diagnostics {
		if row.HasTable && row.Code == "unclassified_running_rule" {
			selected = append(selected, row)
		}
	}
	return selected
}

// observedRunningRules is where each running-rule row printed, by page and table.
func observedRunningRules(selected []*Diagnostic) map[string][]any {
	observed := map[string][]any{}
	for _, row := range selected {
		if row.BoxKind != "hlist" || !equalValues(row.Height, int64(runningSize)) || !equalValues(row.Depth, int64(runningSize)) {
			fail("Unsupported running table border")
		}
		name := key(row.Page, row.Table)
		observed[name] = append(observed[name], []any{row.Width, row.BoxHeight, row.BoxDepth})
	}
	return observed
}

// expectedRunningRules is the borders each plan's cells carry, by page and table.
func expectedRunningRules(plans []plan) map[string][]any {
	expected := map[string][]any{}
	for name, entries := range groups(plans) {
		borders := []any{}
		for _, entry := range entries {
			for _, row := range entry.span.ClassicGrid.Rows {
				for _, cell := range row {
					for _, border := range cell.Borders {
						borders = append(borders, []any{border.Width, border.Height, border.Depth})
					}
				}
			}
		}
		expected[name] = borders
	}
	return expected
}

// sameGroups is Ruby's == on two hashes of sorted value lists.
func sameGroups(left, right map[string][]any) bool {
	if len(left) != len(right) {
		return false
	}
	for name, list := range left {
		other, ok := right[name]
		if !ok || !equalValues(tablemodel.SortValues(list), tablemodel.SortValues(other)) {
			return false
		}
	}
	return true
}

func (e *classic) horizontalDiagnostics(plans []plan) []*Diagnostic {
	result := []*Diagnostic{}
	for _, entry := range plans {
		id := entry.block.ID
		selected := []*Diagnostic{}
		for _, row := range e.diagnostics {
			if row.Code == "unsupported_reading_node" && equalValues(row.Block, id) {
				selected = append(selected, row)
			}
		}
		if len(selected) != len(entry.span.ClassicGrid.HorizontalBorders) {
			fail("Uncovered horizontal table borders")
		}
		result = append(result, selected...)
	}
	return result
}
