package html

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// TableGridSpanTyped is PaperTableHTML#table_grid_span on a typed span: a classic grid as positioned
// cells, a rich grid by its layout.
func (p *Paper) TableGridSpanTyped(span *paperdoc.Span) string {
	if span == nil || span.Grid == nil {
		failLookup(rubyInspect("grid"))
	}
	grid := span.Grid.Map()
	rawNodes := p.rawNodesMap()
	// A projected classic grid's horizontal borders are built in the order
	// ClassicTableProjection writes their keys; a published grid's are read sorted.
	projected := span.Grid.Rich()
	headers, _ := tableLayout(p.root, grid, rawNodes)
	classic, err := tablemodel.ReadClassicGrid(p.root, grid)
	if err != nil {
		panic(err)
	}
	if projected && classic == nil {
		return p.richTableSpan(span)
	}
	color := ""
	if paint := p.tablePaint(span); paint != nil {
		color = ";color:" + p.tablePaintColor(paint)
	}
	anchors := p.classicCellAnchors(span.Grid)
	body := p.classicTableSections(classic, headers, projected, anchors)
	table := "<table" + layoutTableRole(p.root, span.Grid, rawNodes) + " id=\"" + htmlkit.Escape(mustString(span.ID, "id")) + "\"" + p.tableName(span) + " data-kind=\"table_grid\" data-preamble=\"" + htmlkit.Escape(classic.Preamble) +
		"\" data-width-sp=\"" + toS(classic.WidthSP) + "\" style=\"border-collapse:collapse;border-spacing:0;table-layout:fixed;" +
		"width:" + tablePixels(classic.WidthSP) + "px" + color + "\">" + body + "</table>"
	return tableScrollWrap(table)
}

func tableScrollWrap(markup string) string {
	return `<div class="table-scroll">` + markup + `</div>`
}

func (p *Paper) classicTableSections(classic *tablemodel.ClassicGrid, headers *tablemodel.Layout, projected bool, anchors map[[2]int]string) string {
	var headerSet []int
	if headers != nil {
		headerSet = headers.HeaderRows()
	}
	headEnd := 0
	for headEnd < len(classic.Rows) && slices.Contains(headerSet, headEnd) {
		headEnd++
	}
	var head, body strings.Builder
	for index, row := range classic.Rows {
		markup := p.tableRow(classic, row, index, projected, anchors, classicScopes(headers, index))
		if index < headEnd {
			head.WriteString(markup)
		} else {
			body.WriteString(markup)
		}
	}
	return wrapTableSection("thead", head.String()) + wrapTableSection("tbody", body.String())
}

func wrapTableSection(tag, content string) string {
	if content == "" {
		return ""
	}
	return "<" + tag + ">" + content + "</" + tag + ">"
}

func (p *Paper) tablePaint(span *paperdoc.Span) map[string]any {
	if p.doc == nil {
		return nil
	}
	paint, ok := p.doc.Extra["table_paint"].(map[string]any)
	if !ok {
		return nil
	}
	id := mustString(span.ID, "id")
	tablesList, _ := paint["tables"].([]any)
	for _, entry := range tablesList {
		if item := asMap(entry); equalValues(fetch(item, "id"), id) {
			return item
		}
	}
	return nil
}

// tablePaintColor is a verified table paint's colour as CSS: black is the page's ink, a table ink
// (paintmodel.TableColor, "rgb(r, g, b)") the document's declared ink of that #rrggbb.
func (p *Paper) tablePaintColor(paint map[string]any) string {
	color := toS(fetch(paint, "color"))
	var red, green, blue int
	if color != textPaintColor {
		if _, err := fmt.Sscanf(color, "rgb(%d, %d, %d)", &red, &green, &blue); err == nil {
			color = fmt.Sprintf("#%02x%02x%02x", red, green, blue)
		}
	}
	return p.inkColor(color)
}

func tableLayout(root string, grid, nodes map[string]any) (*tablemodel.Layout, *tablemodel.TableRecords) {
	return htmlkit.MustTableLayout(tablemodel.ReadTable(root, grid, nodes))
}

func (p *Paper) richTableSpan(span *paperdoc.Span) string {
	rawNodes := p.rawNodesMap()
	cellsByID := map[string]*paperdoc.Cell{}
	for _, cell := range span.Grid.Cells {
		if cell != nil && cell.ID != nil {
			cellsByID[*cell.ID] = cell
		}
	}
	tableID := mustString(span.ID, "id")
	layout, records := htmlkit.MustTableLayout(tablemodel.ReadDisplayedTable(p.root, span.Grid.Map(), rawNodes))
	width := "width:" + tablePixels(rubynum.Sum(layout.ColumnWidths)) + "px;"
	headerRows := listOf(records.Grid["header_rows"])
	footerRows := listOf(records.Grid["footer_rows"])
	layoutHeaders := layout.HeaderRows()
	outer := p.repeatCopy
	defer func() { p.repeatCopy = outer }()
	display, err := layout.DisplayRows()
	if err != nil {
		panic(err)
	}
	headerMap := htmlkit.BuildTableHeaderMap(tableID, display, layout, func(cellID string) bool {
		return p.doc != nil && p.doc.Nodes[cellID] != nil && p.doc.Nodes[cellID].Type == "table_cell"
	})
	renderedRows := make([]string, len(display))
	for index, entry := range display {
		p.repeatCopy = outer || entry.Occurrence > 0
		var cells strings.Builder
		for _, cell := range entry.Cells {
			cells.WriteString(p.richTableCell(cell, cellsByID[cell.ID], records, layout, headerMap))
		}
		role := ""
		if rowListContains(headerRows, entry.Row) {
			role = ` data-header-row="true"`
		}
		renderedRows[index] = "<tr data-row=\"" + itoa(entry.Row) + "\" data-page=\"" + toS(entry.Page) + "\" data-occurrence=\"" +
			itoa(entry.Occurrence) + "\" data-role=\"" + htmlkit.Escape(toS(entry.Role)) + "\" style=\"height:" +
			tableDistance(rubynum.Sum(layout.RowHeights[:entry.Row]), layout.RowHeights[entry.Row]) + "px\"" + role + ">" + cells.String() + "</tr>"
	}
	headEnd, footStart := htmlkit.RichTableSectionBounds(display, layoutHeaders, headerRows, footerRows)
	sections := wrapTableSection("thead", strings.Join(renderedRows[:headEnd], "")) +
		wrapTableSection("tbody", strings.Join(renderedRows[headEnd:footStart], "")) +
		wrapTableSection("tfoot", strings.Join(renderedRows[footStart:], ""))
	var columns strings.Builder
	for column, value := range layout.ColumnWidths {
		columns.WriteString("<col data-width-sp=\"" + toS(value) + "\" style=\"width:" +
			tableDistance(rubynum.Sum(layout.ColumnWidths[:column]), value) + "px\"/>")
	}
	columnGroup := columns.String()
	if columnGroup != "" {
		columnGroup = "<colgroup>" + columnGroup + "</colgroup>"
	}
	metadata, err := canonjson.Marshal(records.BrowserGridRecord(layout))
	if err != nil {
		fail("%v", err)
	}
	color := "inherit"
	if paint := p.tablePaint(span); paint != nil {
		color = p.tablePaintColor(paint)
	}
	table := "<table" + layoutTableRole(p.root, span.Grid, rawNodes) + " id=\"" + htmlkit.Escape(tableID) + "\"" + p.tableName(span) + " data-kind=\"table_grid\" data-schema=\"" + tablemodel.Version + "\" " +
		"data-grid-meta=\"" + htmlkit.Escape(string(metadata)) + "\" " +
		"style=\"" + width + "border-collapse:collapse;border-spacing:0;table-layout:fixed;color:" + color + "\">" +
		columnGroup + sections + "</table>"
	return tableScrollWrap(table)
}

func rowListContains(values []any, row int) bool {
	return slices.ContainsFunc(values, func(value any) bool { return equalValues(value, int64(row)) })
}

var (
	horizontalAlignments = map[string]string{"l": "left", "c": "center", "r": "right", "d": "right"}
	verticalAlignments   = map[string]string{"middle": "middle", "top": "top", "bottom": "bottom"}
)

func (p *Paper) richTableCell(placed *tablemodel.Cell, typed *paperdoc.Cell, records *tablemodel.TableRecords, layout *tablemodel.Layout, headerMap *htmlkit.TableHeaderMap) string {
	cell := records.CellRecord(placed.ID)
	recordCell := records.RecordCell(placed.ID)
	horizontal := tablemodel.HorizontalAlignment(recordCell)
	vertical, ok := verticalAlignments[toS(fetchOr(cell, "vertical_align", "top"))]
	if !ok {
		failLookup(rubyInspect(toS(cell["vertical_align"])))
	}
	if !slices.Contains([]string{"left", "center", "right"}, horizontal) {
		fail("Unknown rich table alignment")
	}
	padding := tablePixels(fetchOr(cell, "padding_sp", int64(0)))
	wrapping := "nowrap"
	if truthy(fetchOr(cell, "wrap", true)) {
		wrapping = "normal"
	}
	if typed == nil {
		typed = paperdoc.CellFromMap(cell)
	}
	// The cell's padding is its content's margin: Chromium widens spanning columns by fractions
	// of a pixel to distribute a spanning cell's own padding.
	style := "position:relative;isolation:isolate;box-sizing:border-box;border:0;min-width:0;width:0;padding:0;" +
		"vertical-align:" + vertical + ";text-align:" + horizontal + ";white-space:" + wrapping + ";line-height:normal;"
	tag, scope, named, inlineFormulaNames := p.headerCellInfo(placed, recordCell, typed, layout)
	content, fillBox := p.richCellContent(typed, inlineFormulaNames)
	rect := layout.CellRect(placed)
	available := tableCoordinate(rect.Right) - tableCoordinate(rect.Left) - 2*parseFloat(padding)
	contentStyle := "width:" + fixed(max(available, 0)) + "px;min-width:0;margin:0 " + padding + "px" + decimalPad(layout, placed) + targetHeight(content)
	contentHidden := ""
	if named != "" {
		contentHidden = ` aria-hidden="true"`
	}
	metadata, err := canonjson.Marshal(records.BrowserCellRecord(placed))
	if err != nil {
		fail("%v", err)
	}
	var rules strings.Builder
	for _, rule := range layout.RulesFor(placed) {
		record := rule.BrowserRecord()
		rules.WriteString(richTableRule(record, p.ruleInk(record), rule.AreaFill))
	}
	anchor := p.cellAnchor(placed.ID)
	headerAttrs := headerMap.CellAttrs(anchor != "", placed.ID, p.repeatCopy)
	return "<" + tag + " " + anchor + scope + headerAttrs + fillBox + "data-rich-cell=\"" + htmlkit.Escape(fetchString(cell, "id")) + "\" rowspan=\"" + toS(fetch(cell, "rowspan")) + "\" " +
		"colspan=\"" + toS(fetch(cell, "colspan")) + "\" data-cell-meta=\"" + htmlkit.Escape(string(metadata)) + "\" " +
		"style=\"" + style + "\"><div data-cell-content" + contentHidden + " style=\"" + contentStyle + "\">" + content + "</div>" + rules.String() + named + "</" + tag + ">"
}

// headerCellInfo resolves the tag, scope, formula-only clipped name, and whether inline math spans
// inside this cell should carry clipped header names in reading order.
func (p *Paper) headerCellInfo(placed *tablemodel.Cell, recordCell *tablemodel.Cell, typed *paperdoc.Cell, layout *tablemodel.Layout) (tag, scope, named string, inlineFormulaNames bool) {
	header := layout.HTMLCellScope(placed)
	if header == "" {
		return "td", "", "", p.headerFormulaNames
	}
	if name := p.formulaCellName(recordCell, typed); name != "" {
		return "th", headerScope(header) + " ", formulaNameSpan(name), false
	}
	return "th", headerScope(header) + " ", "", true
}

func (p *Paper) richCellContent(cell *paperdoc.Cell, inlineFormulaNames bool) (string, string) {
	outer := p.headerFormulaNames
	p.headerFormulaNames = inlineFormulaNames
	defer func() { p.headerFormulaNames = outer }()
	return p.cellContent(cell)
}

// decimalPad is the right padding that sets a decimal-aligned cell's marker on its column's (siunitx S columns).
func decimalPad(layout *tablemodel.Layout, cell *tablemodel.Cell) string {
	pad := layout.DecimalPad(cell)
	if pad <= 0 {
		return ""
	}
	return ";box-sizing:border-box;padding-right:" + strconv.FormatFloat(pad, 'f', 2, 64) + "ch"
}

// formulaCellName is the name of a header cell holding formulas alone (decision 095, amendment 2): the
// formulas' alttext (the linear form of decision 088, which the tagged PDF's Formula /Alt holds too),
// else the characters they show. Not the TeX annotation: it exists only where author math ran.
// Formulas stacked in nested grids with nothing written beside them (\diagbox{$r$}{$s$}, a
// one-column tabular of formulas) are formulas alone too.
func (p *Paper) formulaCellName(modelCell *tablemodel.Cell, cell *paperdoc.Cell) string {
	var formulas []*paperdoc.Span
	if tablemodel.FormulaCell(modelCell) {
		for _, span := range cell.Content {
			if span.Type == "math" {
				formulas = append(formulas, span)
			}
		}
	} else if stacked, written := stackedFormulas(cell.Content, 0); !written {
		formulas = stacked
	}
	names := []string{}
	for _, span := range formulas {
		// A single clipped name hides the cell contents. Keep a linked
		// header exposed and name its other formulas inline, in order.
		id := mustString(span.Node, "node")
		if span.LinkTarget != nil || span.CitationLink != nil || p.externalMathLink(id) != nil ||
			(len(p.node(id).Content) != 0 && p.formulaLinks(id, p.renderMath(id)) != "") {
			return ""
		}
		if name := p.formulaSpanName(span); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, " ")
}

// formulaSpanName returns the accessible text name of a math span: its alttext, else its visible MathML text.
func (p *Paper) formulaSpanName(span *paperdoc.Span) string {
	mathID := mustString(span.Node, "node")
	node := p.node(mathID)
	name := mathexport.AltText(mathexport.ParsePaper(mustString(node.MathML, "mathml")))
	if name == "" {
		name = visibleText(p.renderMath(mathID))
	}
	return name
}

// stackedFormulas are the math spans of spans in order, descending into nested grids' cells; written
// when anything else is there (text that is not blank, an image, any other span).
func stackedFormulas(spans []*paperdoc.Span, depth int) (formulas []*paperdoc.Span, written bool) {
	if depth > maxStackDepth {
		return nil, true
	}
	for _, span := range spans {
		switch {
		case span == nil:
		case span.Type == "math":
			formulas = append(formulas, span)
		case span.Type == "text" && span.Text != nil && strings.TrimFunc(*span.Text, unicode.IsSpace) == "":
		case span.Type == "table_grid" && span.Grid != nil:
			for _, inner := range span.Grid.Cells {
				if inner == nil {
					continue
				}
				found, other := stackedFormulas(inner.Content, depth+1)
				if other {
					return nil, true
				}
				formulas = append(formulas, found...)
			}
		default:
			return nil, true
		}
	}
	return formulas, false
}

// maxStackDepth bounds the nesting stackedFormulas descends.
const maxStackDepth = 20

// formulaNameSpan is the header's name as clipped text, the visible text Ace's empty-table-header
// rule needs (it reads no text from MathML); the cell has no aria-label copy, so its name comes from this content (decision 196, item 11).
func formulaNameSpan(name string) string {
	return "<span data-header-name style=\"position:absolute;width:1px;height:1px;margin:-1px;padding:0;border:0;overflow:hidden;" +
		"clip-path:inset(50%);white-space:nowrap\">" + htmlkit.Escape(name) + "</span>"
}

// minimumTarget is WCAG 2.2's minimum target size (2.5.8) in CSS pixels.
const minimumTarget = "24px"

// targetHeight is the extra style of a rich cell's content that holds a link. A row as short as
// the TeX row (about 23 px for a 10 pt line) puts a column of links less than 24 px apart, so the
// content is made at least the minimum target tall. The cell only grows, which the rich table
// check allows (it reports only cells shorter than their native height).
func targetHeight(content string) string {
	if !strings.Contains(content, " href=\"") {
		return ""
	}
	return ";min-height:" + minimumTarget
}

// ruleInk is the CSS ink a rule paints in, "" for the table's own (a black rule is the table's colour): the
// rule's recorded fill (rule_paint, carried into the grid's rule records) as any text ink is spelled.
func (p *Paper) ruleInk(rule map[string]any) string {
	ink, _ := rule["color"].(string)
	if ink == "" {
		return ""
	}
	return p.inkColor(ink)
}

func richTableRule(rule map[string]any, ink string, areaFill bool) string {
	start := rubynum.Mul(fetch(rule, "start"), int64(100))
	length := rubynum.Mul(rubynum.Sub(fetch(rule, "end"), fetch(rule, "start")), int64(100))
	thickness := rubynum.Float(fetch(rule, "thickness_sp")) * 96.0 / (65_536 * texPoints())
	offset := rubynum.Float(fetch(rule, "offset_sp")) * 96.0 / (65_536 * texPoints())
	side := fetchString(rule, "side")
	if side == "bottom" || side == "right" {
		offset = -offset
	}
	offset -= float64(thickness / 2)
	size := "top:" + toS(start) + "%;height:" + toS(length) + "%;width:" + toS(thickness) + "px"
	if rule["axis"] == "horizontal" {
		size = "left:" + toS(start) + "%;width:" + toS(length) + "%;height:" + toS(thickness) + "px"
	}
	paint, marker := "background:currentColor", ""
	if image := ruleImage(rule, thickness); image != "" {
		paint = "--rule-image:" + image + ";background-image:var(--rule-image);background-color:transparent"
		marker = "data-rule-style=\"" + fetchString(rule, "style") + "\" "
	}
	// An area rule paints behind the text and can extend into the next cell.
	// Use the same dark palette as cell fills, even for colors absent from the
	// cell metadata. The light theme keeps the rule's original PDF paint.
	color, _ := rule["color"].(string)
	if fill, ok := contrast.Parse(color); areaFill && ok && marker == "" {
		marker = "data-area-fill=\"\" "
		paint += ";--area-light:" + fill.Hex() + ";--area-dark:" + contrast.DarkFill(fill).Hex()
	} else if ink != "" {
		paint += ";color:" + ink
	}
	zIndex := ""
	if areaFill {
		zIndex = "z-index:-1;"
	}
	style := "position:absolute;" + zIndex + "display:block;" + paint + ";pointer-events:none;" + size + ";" + side + ":" + toS(offset) + "px"
	encoded, err := canonjson.Marshal(rule)
	if err != nil {
		fail("%v", err)
	}
	return "<span data-rich-rule=\"" + htmlkit.Escape(string(encoded)) + "\" " + marker + "aria-hidden=\"true\" style=\"" + style + "\"></span>"
}

// ruleImage is the gradient that paints a dashed, dotted or double rule on its box, which keeps the
// solid rule's size and place (a CSS border would snap the rule's thickness to a whole pixel): dashes
// of the length the PDF's leader repeats, or the two lines of a double rule with the true gap
// between them. The empty string for a solid rule.
func ruleImage(rule map[string]any, thickness float64) string {
	toward := "90deg"
	if rule["axis"] != "horizontal" {
		toward = "180deg"
	}
	switch fetchOr(rule, "style", "") {
	case "double":
		line := rubynum.Float(fetch(rule, "line_sp")) * 96.0 / (65_536 * texPoints())
		return "linear-gradient(" + doubleDirection(rule) + ",currentColor 0," + "currentColor " + toS(line) + "px,transparent " + toS(line) + "px," +
			"transparent " + toS(thickness-line) + "px,currentColor " + toS(thickness-line) + "px,currentColor " + toS(thickness) + "px)"
	case "dashed", "dotted":
		dash := rubynum.Float(fetchOr(rule, "dash_sp", int64(0))) * 96.0 / (65_536 * texPoints())
		gap := rubynum.Float(fetchOr(rule, "gap_sp", int64(0))) * 96.0 / (65_536 * texPoints())
		if dash <= 0 {
			return ""
		}
		return "repeating-linear-gradient(" + toward + ",currentColor 0," + "currentColor " + toS(dash) + "px,transparent " + toS(dash) + "px,transparent " + toS(dash+gap) + "px)"
	}
	return ""
}

// doubleDirection is the direction across a double rule: from its top to its bottom, or from its left
// to its right.
func doubleDirection(rule map[string]any) string {
	if rule["axis"] == "horizontal" {
		return "180deg"
	}
	return "90deg"
}

func (p *Paper) tableRow(grid *tablemodel.ClassicGrid, row []*tablemodel.ClassicCell, index int, projected bool, anchors map[[2]int]string, scope func(column int) string) string {
	gap := tableRowGap(grid, index)
	originY := tableRowOrigin(grid, index)
	var cells strings.Builder
	widths := []any{}
	for column, cell := range row {
		originX := rubynum.Sum(widths)
		cells.WriteString(p.tableCell(grid, cell, cellPlace{index, column, gap, originX, originY, projected, scope(column), anchors[[2]int{index, column}]}))
		widths = append(widths, cell.WidthSP)
	}
	return "<tr>" + cells.String() + "</tr>"
}

func tableRowGap(grid *tablemodel.ClassicGrid, index int) any {
	heights := []any{}
	for _, border := range grid.HorizontalBorders {
		if equalValues(border.AfterRow, int64(index+1)) {
			heights = append(heights, border.Height)
		}
	}
	return rubynum.Sum(heights)
}

func tableRowOrigin(grid *tablemodel.ClassicGrid, index int) any {
	values := []any{}
	for ordinal, row := range grid.Rows[:min(index, len(grid.Rows))] {
		if len(row) == 0 {
			values = append(values, tableRowGap(grid, ordinal))
			continue
		}
		first := row[0]
		values = append(values, rubynum.Add(rubynum.Add(first.HeightSP, first.DepthSP), tableRowGap(grid, ordinal)))
	}
	return rubynum.Sum(values)
}

var letters = regexp.MustCompile(`[lcr]`)

// cellPlace is where a classic cell sits: its row and column, the row's border gap and the
// cell's origin.
type cellPlace struct {
	row, column           int
	gap, originX, originY any
	projected             bool
	scope, anchor         string
}

// headerScope is a header cell's scope attribute: col for a column header (decision 088), row for
// a row header (decision 131).
func headerScope(scope string) string { return `scope="` + scope + `"` }

// classicScopes is the header scope of each column of a classic row: col throughout a header row,
// row in a header column below them (tablemodel.CellScope, which the projection's one-column text
// cells meet when they hold text).
func classicScopes(layout *tablemodel.Layout, row int) func(column int) string {
	if slices.Contains(layout.HeaderRows(), row) {
		return func(int) string { return tablemodel.ScopeColumn }
	}
	columns := layout.HeaderColumns()
	return func(column int) string {
		if slices.Contains(columns, column) {
			return tablemodel.ScopeRow
		}
		return ""
	}
}

func (p *Paper) tableCell(grid *tablemodel.ClassicGrid, cell *tablemodel.ClassicCell, place cellPlace) string {
	row, column, gap, originX, originY := place.row, place.column, place.gap, place.originX, place.originY
	height := rubynum.Add(cell.HeightSP, cell.DepthSP)
	alignments := letters.FindAllString(grid.Preamble, -1)
	if column >= len(alignments) {
		failIndex()
	}
	style := "position:relative;box-sizing:border-box;padding:0;border:0;vertical-align:top;white-space:nowrap;" +
		"width:" + tableDistance(originX, cell.WidthSP) + "px;height:" + tableDistance(originY, rubynum.Add(height, gap)) +
		"px;text-align:" + horizontalAlignments[alignments[column]]
	textStyle := "display:block;height:" + tableDistance(originY, height) + "px;line-height:" + tableDistance(originY, height) + "px;" +
		"font-size:" + tablePixels(cell.FontSizeSP) + "px"
	attributes := []string{
		"data-width-sp=\"" + toS(cell.WidthSP) + "\"",
		"data-height-sp=\"" + toS(cell.HeightSP) + "\"",
		"data-depth-sp=\"" + toS(cell.DepthSP) + "\"",
		"data-font-size-sp=\"" + toS(cell.FontSizeSP) + "\"",
	}
	var borders strings.Builder
	for _, border := range cell.Borders {
		fields := ojson.Object{{"depth", border.Depth}, {"height", border.Height}, {"width", border.Width}, {"x", border.X}}
		borders.WriteString(tableRule("vertical", fields, border.Width, ruleBox{border.X, int64(0), height, originX, originY}))
	}
	if column == 0 {
		borders.WriteString(horizontalTableRules(grid, row, height, originY, place.projected))
	}
	text := ""
	if cell.HasRuns {
		// The projection is TeX pixels throughout: its runs keep their TeX size.
		p.absolute = true
		var textSb457 strings.Builder
		for _, run := range cell.Runs {
			span := &paperdoc.Span{Type: "text", Text: &run.Text}
			if fields, ok := run.Style.(map[string]any); ok {
				span.Style = paperdoc.StyleFromMap(fields)
			}
			textSb457.WriteString(p.renderSpan(span))
		}
		text += textSb457.String()
		p.absolute = false
	} else {
		text = htmlkit.Escape(cell.Text)
	}
	tag := "td"
	if place.scope != "" && strings.TrimFunc(cell.Text, unicode.IsSpace) != "" {
		tag, attributes = "th", append(attributes, headerScope(place.scope))
	}
	return "<" + tag + " " + place.anchor + strings.Join(attributes, " ") + " style=\"" + style + "\"><span data-cell-text style=\"" + textStyle + "\">" +
		text + "</span>" + borders.String() + "</" + tag + ">"
}

func horizontalTableRules(grid *tablemodel.ClassicGrid, row int, height, originY any, projected bool) string {
	var builder strings.Builder
	for _, border := range grid.HorizontalBorders {
		after, ok := border.AfterRow.(int64)
		if !ok {
			fail("expected an integer, got %T", border.AfterRow)
		}
		if !(after == 0 && row == 0) && after != int64(row+1) {
			continue
		}
		top := height
		if after == 0 {
			top = rubynum.Mul(border.Height, int64(-1))
		}
		fields := ojson.Object{{"after_row", border.AfterRow}, {"depth", border.Depth}, {"height", border.Height}, {"width", border.Width}}
		if projected {
			fields = ojson.Object{{"after_row", border.AfterRow}, {"width", border.Width}, {"height", border.Height}, {"depth", border.Depth}}
		}
		builder.WriteString(tableRule("horizontal", fields, border.Width, ruleBox{int64(0), top, border.Height, int64(0), originY}))
	}
	return builder.String()
}

// ruleBox is a rule's position and height, and the origin it is measured from.
type ruleBox struct{ left, top, height, originX, originY any }

func tableRule(kind string, fields ojson.Object, width any, box ruleBox) string {
	left, top, height, originX, originY := box.left, box.top, box.height, box.originX, box.originY
	attributes := []string{}
	for _, field := range fields {
		attributes = append(attributes, "data-"+strings.ReplaceAll(field.Key(), "_", "-")+"=\""+toS(field.Value())+"\"")
	}
	style := "position:absolute;display:block;background:currentColor;pointer-events:none;" +
		"left:" + tableDistance(originX, left) + "px;top:" + tableDistance(originY, top) + "px;" +
		"width:" + tableDistance(rubynum.Add(originX, left), width) + "px;height:" + tableDistance(rubynum.Add(originY, top), height) + "px"
	return "<span data-rule=\"" + kind + "\" " + strings.Join(attributes, " ") + " aria-hidden=\"true\" style=\"" + style + "\"></span>"
}

func tablePixels(value any) string { return fixed(tableCoordinate(value)) }

func tableDistance(start, length any) string {
	return fixed(tableCoordinate(rubynum.Add(start, length)) - tableCoordinate(start))
}

// tableCoordinate is (value * 96.0 * 64 / (65_536 * 72.27)).round / 64.0.
func tableCoordinate(value any) float64 {
	scaled := rubynum.Float(value) * 96.0 * 64 / (65_536 * texPoints())
	return float64(roundInteger(scaled)) / 64.0
}

func parseFloat(text string) float64 {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		fail("%v", err)
	}
	return value
}

func itoa(value int) string { return toS(int64(value)) }
