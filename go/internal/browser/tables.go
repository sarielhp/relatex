package browser

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

var (
	cellAttributes     = []string{"data-depth-sp", "data-font-size-sp", "data-height-sp", "data-width-sp", "style"}
	textAttributes     = canonjson.Strings([]string{"data-cell-text", "style"})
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
	cells := []any{}
	for _, row := range layout.Model.Rows {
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
	rejectIf(len(observed) != count || len(byID) != count, "Browser changed table count")
	color := defaultTextColor
	if truthy(document.textPaint.raw) {
		color = textPaintColor
	}
	paint, _ := document.tablePaint.raw.(map[string]any)
	ids := []string{}
	for _, value := range observed {
		table := readTable(value)
		span, found := byID[toS(table.id.raw)]
		rejectIf(!found, "Browser changed native grid markup")
		check := &classicCheck{root: document.resourceRoot, nodes: document.nodes(), anchors: tableCellAnchors(span.grid.object(), document.nodes()), shrunk: &cells, headerIDs: &ids, color: paintColor(paint, span.id, color), name: names[toS(span.id)], explicitNamed: explicitNamed[toS(span.id)]}
		check.validate(table, span)
		ids = append(ids, toS(span.id))
	}
	return ids, cells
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
		(&richCheck{root: c.root, nodes: c.nodes, anchors: c.anchors, color: c.color, shrunk: c.shrunk, headerIDs: c.headerIDs}).validate(table, span, c.name, c.explicitNamed)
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
	measure(table.width, classic.WidthSP)
	height := 0.0
	for index, row := range classic.Rows {
		height += rowHeight(row) + rowGap(classic, index)
	}
	measure(table.height, height)
	c.verifyRows(table.rows.list(), classic)
}

func readClassicGrid(root string, grid map[string]any) *tablemodel.ClassicGrid {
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

// measure is PaperTableBrowser#measure!: the element's size in px, the grid's in sp.
func measure(observed field, expected any) {
	target := roundFloat(pixels(expected), 6)
	if math.Abs(number(observed.required())-target) >= tolerance {
		fail("Browser changed table %s", observed.name)
	}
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
	measure(cell.left, left)
	measure(cell.top, top)
	measure(cell.width, source.WidthSP)
	measure(cell.height, height+rowGap(grid, row))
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
	rejectIf(raw == nil || !equalValues([]any{text.attributes.raw, text.children.raw, text.visible.raw}, []any{textAttributes, int64(len(runs)), true}), "Browser changed table text markup")
	letters := columnLetter.FindAllString(grid.Preamble, -1)
	if column >= len(letters) {
		lookupFail(fmt.Sprintf("index %d outside of array bounds: %d...%d", column, -len(letters), len(letters)))
	}
	colors := make([]any, len(runs))
	for index := range colors {
		colors[index] = c.color
	}
	expectEqual([]any{text.alignment.raw, text.color.raw, text.runColors.raw}, []any{alignments[letters[column]], c.color, colors}, "Browser changed table text presentation")
	measure(text.height, height)
	measure(text.lineHeight, height)
	measure(text.fontSize, source.FontSizeSP)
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
		c.verifyRule(readRule(observed[index]), rule, source)
	}
}

func (c *classicCheck) verifyRule(observed ruleObservation, rule border, cell *tablemodel.ClassicCell) {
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
	left, top, size := 0.0, 0.0, number(rule.height)
	switch {
	case rule.kind == "vertical":
		left, size = number(rule.x), height
	case equalValues(rule.afterRow, int64(0)):
		top = -number(rule.height)
	default:
		top = height
	}
	measure(observed.left, left)
	measure(observed.top, top)
	measure(observed.width, rule.width)
	measure(observed.height, size)
}
