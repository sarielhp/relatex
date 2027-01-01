package browser

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

var (
	cellAttributes     = []string{"data-depth-sp", "data-font-size-sp", "data-height-sp", "data-width-sp", "style"}
	textAttributes     = canonjson.Strings([]string{"data-cell-text", "style"})
	leadAttributes     = canonjson.Strings([]string{"data-cell-text", "data-lead", "style"})
	ruleAttributes     = []string{"aria-hidden", "data-depth", "data-height", "data-rule", "data-width", "style"}
	richCellAttributes = []string{"colspan", "data-cell-meta", "data-rich-cell", "rowspan", "style"}
	columnLetter       = regexp.MustCompile(`[lcr]`)
	alignments         = map[string]string{"l": "left", "c": "center", "r": "right", "d": "right", "left": "left", "center": "center", "right": "right"}
)

// defaultTextColor is the light theme's ink (the checks force the light theme), which every page uses.
const defaultTextColor = "rgb(0, 0, 0)"

const tolerance = 1.0 / 64

// browserSpan projects a table grid into its displayed layout.
func browserSpan(root string, span map[string]any) map[string]any {
	grid, _ := span["grid"].(map[string]any)
	if span["type"] != "table_grid" || grid["schema_version"] != tablemodel.Version {
		return span
	}
	if classic := readClassicGrid(root, grid); classic != nil {
		return mergeMaps(span, map[string]any{"grid": classic.Record()})
	}
	layout, records := readDisplayedLayout(root, grid)
	cells, shown := []any{}, shownRows(layout)
	for index, row := range layout.Model.Rows {
		if !shown[index] {
			continue
		}
		for _, cell := range row {
			content := []any{}
			for _, inner := range fetchList(records.CellRecord(cell.ID), "content") {
				content = append(content, browserSpan(root, asMap(inner)))
			}
			rules := layout.RulesFor(cell)
			ruleRecords := make([]any, len(rules))
			for index, rule := range rules {
				ruleRecords[index] = rule.BrowserRecord()
			}
			cells = append(cells, mergeMaps(records.BrowserCellRecord(cell), map[string]any{"content": content, "rules": ruleRecords}))
		}
	}
	return mergeMaps(span, map[string]any{"grid": mergeMaps(records.BrowserGridRecord(layout), map[string]any{"cells": cells})})
}

// shownRows are the grid rows a flowing page shows.
func shownRows(layout *tablemodel.Layout) map[int]bool {
	shown := map[int]bool{}
	for _, entry := range tablemodel.WithoutPagination(must(layout.DisplayRows())) {
		shown[entry.Row] = true
	}
	return shown
}

func readDisplayedLayout(root string, grid map[string]any) (*tablemodel.Layout, *tablemodel.TableRecords) {
	return htmlkit.MustTableLayout(tablemodel.ReadDisplayedTable(root, grid, nil))
}

// validateTables matches tables by id because node-key order differs from page order.
func validateTables(inventory *domSnapshot, document paperView) ([]string, []shrunkCell) {
	cells := []shrunkCell{}
	count, byID := tableSpans(document)
	names := htmlkit.TableNames(document.resourceRoot, document.nodes())
	explicitNamed := htmlkit.ExplicitTableCaptions(document.resourceRoot, document.nodes())
	observed := inventory.tables.list()
	prints, copies := tablePrints(document)
	for id, span := range byID {
		// A table in a row the page leaves out (tablemodel.WithoutPagination).
		if _, shown := prints[id]; !shown && truthy(span.grid.raw) {
			delete(byID, id)
			count--
		}
	}
	rejectIf(len(observed) != count+copies || len(byID) != count, "Browser changed table count")
	seen := map[string]bool{}
	color := defaultTextColor
	if truthy(document.textPaint.raw) {
		color = textPaintColor
	}
	paint, _ := document.tablePaint.raw.(map[string]any)
	base := stylemodel.BaseSize(document.record)
	ids := []string{}
	for _, value := range observed {
		table, shown := printOfTable(readTable(value), prints, seen)
		span, found := byID[toS(table.id.raw)]
		rejectIf(!found, "Browser changed native grid markup")
		check := &classicCheck{scale: readTableScale(base, table.rem), root: document.resourceRoot, nodes: document.nodes(), anchors: tableCellAnchors(span.grid.object(), document.nodes()), shrunk: &cells, headerIDs: &ids, color: paintColor(paint, span.id, color), name: names[toS(span.id)], explicitNamed: explicitNamed[toS(span.id)]}
		check.print = shown
		if shown.Index > 0 {
			// A copy holds no ids: no cell anchors, no header ids.
			check.anchors, check.headerIDs = nil, &[]string{}
		}
		check.validate(table, span)
		if shown.Index == 0 {
			ids = append(ids, toS(span.id))
		}
	}
	return ids, cells
}

// tablePrints are the prints of repeated rows that hold the document's tables, by table id.
func tablePrints(document paperView) (prints map[string]tablemodel.RowPrint, copies int) {
	prints = map[string]tablemodel.RowPrint{}
	visit := func(span map[string]any, _ bool, at tablemodel.RowPrint) {
		if id, ok := span["id"].(string); ok && span["type"] == "table_grid" {
			if _, again := prints[id]; again && at.Written() {
				copies++
			}
			at.Index = 0
			prints[id] = at
		}
	}
	for _, node := range document.nodeValues() {
		for _, value := range asList(node.content.raw) {
			// Only a table with a grid can hold another.
			if _, ok := asMap(value)["grid"].(map[string]any); ok {
				inline.WalkShown(document.resourceRoot, []any{value}, visit)
			}
		}
	}
	return prints, copies
}

// printOfTable reads an observed table and the print of its enclosing row that shows it. A copy
// (data-repeat-of, no id) is read as the table it copies; it must sit in a later print of that
// row, and each print shows the table once.
func printOfTable(table tableObservation, prints map[string]tablemodel.RowPrint, seen map[string]bool) (tableObservation, tablemodel.RowPrint) {
	if !table.repeatOf.present {
		return table, prints[toS(table.id.raw)]
	}
	id := toS(table.repeatOf.raw)
	row := prints[id]
	row.Index = int(number(table.repeatRow.required()))
	key := id + "\x00" + strconv.Itoa(row.Index)
	rejectIf(toS(table.id.raw) != "" || row.Index < 1 || row.Index > row.Copies() || seen[key], "Browser changed table copy")
	seen[key] = true
	attributes := []string{}
	for _, name := range asList(table.attributes.raw) {
		if name == "data-repeat-of" {
			name = "id"
		}
		attributes = append(attributes, toS(name))
	}
	slices.Sort(attributes)
	table.id.raw, table.attributes.raw = id, canonjson.Strings(attributes)
	return table, row
}

type tableSpan struct {
	id   any
	grid field
}

// tableSpans counts every occurrence, including duplicate ids.
func tableSpans(document paperView) (int, map[string]tableSpan) {
	count := 0
	byID := map[string]tableSpan{}
	for _, node := range document.nodeValues() {
		content := asList(node.content.raw)
		for _, span := range inline.Deep(content) {
			if span["type"] == "table_grid" {
				count++
				id := fetch(span, "id")
				byID[toS(id)] = tableSpan{id, readField(span, "grid")}
			}
		}
	}
	return count, byID
}

func paintColor(paint map[string]any, id any, fallback string) string {
	if paint == nil {
		return fallback
	}
	for _, value := range fetchList(paint, "tables") {
		if row := asMap(value); equalValues(fetch(row, "id"), id) {
			return fetchString(row, "color")
		}
	}
	return fallback
}

type classicCheck struct {
	scale         tableScale
	root          string
	nodes         map[string]any
	anchors       map[[2]int]string
	shrunk        *[]shrunkCell
	headerIDs     *[]string
	color         string
	name          string // the caption id the float names the table by, "" when unnamed
	explicitNamed bool   // true when a caption names the table via aria-label
	headers       []int  // the column header rows
	columns       []int  // the row header columns (decision 131)
	print         tablemodel.RowPrint
}

func (c *classicCheck) validate(table tableObservation, span tableSpan) {
	grid := span.grid.object()
	layout, _ := htmlkit.MustTableLayout(tablemodel.ReadTable(c.root, grid, nil))
	c.headers, c.columns = layout.HeaderRows(), layout.HeaderColumns()
	expected := []string{"data-kind", "data-preamble", "data-width-sp", "id", "style"}
	if tablemodel.PresentationalRecord(c.root, grid, nil) {
		expected = append(expected, "role")
	}
	if c.name != "" {
		expected = append(expected, "aria-labelledby")
	} else if c.explicitNamed {
		expected = append(expected, "aria-label")
	}
	slices.Sort(expected)
	attributes := canonjson.Strings(expected)
	classic := readClassicGrid(c.root, grid)
	if classic == nil {
		(&richCheck{scale: c.scale, root: c.root, nodes: c.nodes, anchors: c.anchors, color: c.color, shrunk: c.shrunk, headerIDs: c.headerIDs, print: c.print}).validate(table, span, c.name, c.explicitNamed)
		return
	}
	headEnd := 0
	for headEnd < len(classic.Rows) && slices.Contains(c.headers, headEnd) {
		headEnd++
	}
	shape := []tableShapeEntry{}
	if headEnd > 0 {
		shape = append(shape, tableShapeEntry{Tag: "THEAD", Attributes: []any{}})
	}
	if headEnd < len(classic.Rows) {
		shape = append(shape, tableShapeEntry{Tag: "TBODY", Attributes: []any{}})
	}
	if !equalValues([]any{table.id.raw, table.kind.raw, table.attributes.raw, table.name.raw, table.visible.raw},
		[]any{span.id, "table_grid", attributes, nameValue(c.name), true}) ||
		!equalValues(table.shape.required(), toCanon(shape)) {
		fail("Browser changed native grid markup")
	}
	var text strings.Builder
	for _, row := range classic.Rows {
		for _, cell := range row {
			text.WriteString(cell.Text)
		}
	}
	expectEqual([]any{table.text.raw, table.parentText.raw}, []any{text.String(), text.String()}, "Browser introduced unmodeled table text")
	c.scale.measure(table.width, classic.WidthSP)
	height := 0.0
	for index, row := range classic.Rows {
		height += rowHeight(row) + rowGap(classic, index)
	}
	c.scale.measure(table.height, height)
	c.verifyRows(table.rows.list(), classic)
}

// readClassicGrid is a grid published in the older form, nil for one of cells of their own, which the page shows as such.
func readClassicGrid(root string, grid map[string]any) *tablemodel.ClassicGrid {
	if grid["schema_version"] == tablemodel.Version {
		return nil
	}
	return must(tablemodel.ReadClassicGrid(root, grid))
}

// nameValue is the page's aria-labelledby value: the caption id, or nil when the table is unnamed.
func nameValue(name string) any {
	if name == "" {
		return nil
	}
	return name
}

func number(value any) float64 {
	result, ok := numberOf(value)
	if !ok {
		fail("undefined method for %T", value)
	}
	return result
}

func rowHeight(row []*tablemodel.ClassicCell) float64 {
	return number(row[0].HeightSP) + number(row[0].DepthSP)
}

func rowGap(grid *tablemodel.ClassicGrid, index int) float64 {
	gap := 0.0
	for _, border := range grid.HorizontalBorders {
		if equalValues(border.AfterRow, int64(index+1)) {
			gap += number(border.Height)
		}
	}
	return gap
}

func (c *classicCheck) verifyRows(observed []any, grid *tablemodel.ClassicGrid) {
	rows := grid.Rows
	rejectIf(len(observed) != len(rows), "Browser changed table rows")
	for index, value := range observed {
		row, cells := readRow(value), rows[index]
		shape := make([]any, len(cells))
		for column, cell := range cells {
			shape[column], _ = cellMarkup(c.headerScope(cell, index, column) != "", cellAttributes)
		}
		if len(row.attributes.list()) > 0 || !equalValues(row.shape.required(), shape) ||
			len(row.cells.list()) != len(cells) {
			fail("Browser changed table cells")
		}
		for column, cell := range row.cells.list() {
			c.verifyCell(readCell(cell), cells[column], grid, index, column)
		}
	}
}

func (c *classicCheck) verifyCell(cell cellObservation, source *tablemodel.ClassicCell, grid *tablemodel.ClassicGrid, row, column int) {
	height := number(source.HeightSP) + number(source.DepthSP)
	scope := c.headerScope(source, row, column)
	anchor := c.anchors[[2]int{row, column}]
	tag, attributes := cellMarkup(scope != "", checkCellAnchor(cell, anchor, anchor != "", cellAttributes))
	if !equalValues([]any{cell.tag.raw, cell.attributes.raw, cell.visible.raw}, []any{tag, attributes, true}) || scope != "" && cell.scope.raw != scope {
		fail("Browser changed table cell markup")
	}
	rows := grid.Rows
	left := 0.0
	for _, entry := range rows[row][:column] {
		left += number(entry.WidthSP)
	}
	top := 0.0
	for index, entries := range rows[:row] {
		top += rowHeight(entries) + rowGap(grid, index)
	}
	expectEqual(cell.textContent.required(), source.Text, "Browser introduced unmodeled cell text")
	c.scale.measure(cell.left, left)
	c.scale.measure(cell.top, top)
	c.scale.measure(cell.width, source.WidthSP)
	c.scale.measure(cell.height, height+rowGap(grid, row))
	c.verifyText(cell, source, grid, column, height)
	c.verifyRules(cell, source, grid, row, column)
}

// headerScope: a classic cell holding text is a column header in a header row (decision 088), else
// a row header in a header column (decision 131); "" for a data cell.
func (c *classicCheck) headerScope(cell *tablemodel.ClassicCell, row, column int) string {
	switch {
	case strings.TrimFunc(cell.Text, unicode.IsSpace) == "":
		return ""
	case slices.Contains(c.headers, row):
		return tablemodel.ScopeColumn
	case slices.Contains(c.columns, column):
		return tablemodel.ScopeRow
	}
	return ""
}

func (c *classicCheck) verifyText(cell cellObservation, source *tablemodel.ClassicCell, grid *tablemodel.ClassicGrid, column int, height float64) {
	raw, _ := cell.text.raw.(map[string]any)
	text := readCellText(raw)
	runs := source.Runs
	lead, attributes := tablemodel.ClassicLead(source), textAttributes
	if lead > 0 {
		attributes = leadAttributes
	}
	rejectIf(raw == nil || !equalValues([]any{text.attributes.raw, text.children.raw, text.visible.raw}, []any{attributes, int64(len(runs)), true}), "Browser changed table text markup")
	letters := columnLetter.FindAllString(grid.Preamble, -1)
	if column >= len(letters) {
		lookupFail(fmt.Sprintf("index %d outside of array bounds: %d...%d", column, -len(letters), len(letters)))
	}
	colors := make([]any, len(runs))
	for index := range colors {
		colors[index] = c.color
	}
	expectEqual([]any{text.alignment.raw, text.color.raw, text.runColors.raw}, []any{alignments[letters[column]], c.color, colors}, "Browser changed table text presentation")
	c.scale.measure(text.height, height)
	if c.scale.measure(text.lead, lead); lead == 0 {
		c.scale.measure(text.lineHeight, height)
	}
	c.scale.measure(text.fontSize, source.FontSizeSP)
}

type border struct {
	kind                       string
	afterRow, x, width, height any
}

func (c *classicCheck) verifyRules(cell cellObservation, source *tablemodel.ClassicCell, grid *tablemodel.ClassicGrid, row, column int) {
	rules := []border{}
	for _, b := range source.Borders {
		rules = append(rules, border{kind: "vertical", x: b.X, width: b.Width, height: b.Height})
	}
	if column == 0 {
		for _, b := range grid.HorizontalBorders {
			if (equalValues(b.AfterRow, int64(0)) && row == 0) || equalValues(b.AfterRow, int64(row+1)) {
				rules = append(rules, border{kind: "horizontal", afterRow: b.AfterRow, width: b.Width, height: b.Height})
			}
		}
	}
	shape := []any{"text"}
	for _, rule := range rules {
		shape = append(shape, rule.kind)
	}
	observed := cell.rules.list()
	rejectIf(!equalValues(cell.shape.required(), shape) || len(observed) != len(rules), "Browser changed table border placement")
	for index, rule := range rules {
		c.verifyRule(readRule(observed[index]), rule, source, c.verticalReach(source, grid, row))
	}
}

// reach is the place in px of the top and bottom ends of a row's vertical rules in its cells.
type reach struct{ top, bottom float64 }

// verticalReach is where a row's vertical rules must run: over the whole row with the gap of the
// rule below it, and at the table's top and bottom to the outer edge of the rule there.
func (c *classicCheck) verticalReach(cell *tablemodel.ClassicCell, grid *tablemodel.ClassicGrid, row int) reach {
	height := number(cell.HeightSP) + number(cell.DepthSP)
	result := reach{0, c.scale.pixels(height + rowGap(grid, row))}
	for _, rule := range grid.HorizontalBorders {
		half := float64(number(rule.Height) / 2)
		if row == 0 && equalValues(rule.AfterRow, int64(0)) {
			result.top, _ = c.scale.ruleBand(-half, rule.Height, "")
		}
		if row == len(grid.Rows)-1 && equalValues(rule.AfterRow, int64(len(grid.Rows))) {
			edge, thickness := c.scale.ruleBand(height+half, rule.Height, "")
			result.bottom = edge + thickness
		}
	}
	return result
}

func (c *classicCheck) verifyRule(observed ruleObservation, rule border, cell *tablemodel.ClassicCell, vertical reach) {
	attributes := append([]string{}, ruleAttributes...)
	if rule.kind == "vertical" {
		attributes = append(attributes, "data-x")
	} else {
		attributes = append(attributes, "data-after-row")
	}
	slices.Sort(attributes)
	wanted := []any{rule.kind, canonjson.Strings(attributes), int64(0), "", "true", true, "absolute"}
	seen := []any{observed.kind.raw, observed.attributes.raw, observed.children.raw, observed.text.raw, observed.hidden.raw,
		observed.visible.raw, observed.position.raw}
	rejectIf(!equalValues(seen, wanted) || !equalValues([]any{observed.background.raw, observed.color.raw}, []any{c.color, c.color}), "Browser changed visible table border")
	height := number(cell.HeightSP) + number(cell.DepthSP)
	if rule.kind == "vertical" {
		left, width := c.scale.ruleBand(number(rule.x)+float64(number(rule.width)/2), rule.width, "")
		measurePixels(observed.left, left)
		measurePixels(observed.top, vertical.top)
		measurePixels(observed.width, width)
		measurePixels(observed.height, vertical.bottom-vertical.top)
		return
	}
	center := height + float64(number(rule.height)/2)
	if equalValues(rule.afterRow, int64(0)) {
		center = -number(rule.height) / 2
	}
	top, thickness := c.scale.ruleBand(center, rule.height, "")
	measurePixels(observed.left, 0)
	measurePixels(observed.top, top)
	c.scale.measure(observed.width, rule.width)
	measurePixels(observed.height, thickness)
}
