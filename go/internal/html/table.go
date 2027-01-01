package html

import (
	"cmp"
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
	if projected {
		return p.richTableSpan(span)
	}
	headers, _ := tableLayout(p.root, grid, rawNodes)
	classic, err := tablemodel.ReadClassicGrid(p.root, grid)
	if err != nil {
		panic(err)
	}
	color := ""
	if paint := p.tablePaint(span); paint != nil {
		color = ";color:" + p.tablePaintColor(paint)
	}
	anchors := p.classicCellAnchors(span.Grid)
	body := p.classicTableSections(classic, headers, projected, anchors)
	table := "<table" + layoutTableRole(p.root, span.Grid, rawNodes) + " " + printIdentity(mustString(span.ID, "id"), p.repeatCopy) + p.tableName(span) + " data-kind=\"table_grid\" data-preamble=\"" + htmlkit.Escape(classic.Preamble) +
		"\" data-width-sp=\"" + toS(classic.WidthSP) + "\" style=\"border-collapse:collapse;border-spacing:0;table-layout:fixed;" +
		"width:" + p.tableScale().Length(classic.WidthSP) + color + "\">" + body + "</table>"
	outer := p.classicOuterRules(classic)
	p.nestedRules.hold(outer)
	return outer.scrollWrap(table)
}

// omittedTable marks, in a repeated row's copy, a nested table the copy leaves out: its records
// do not give each print its rows, so only the first print writes it (declared by the export).
func omittedTable(id string) string {
	return `<span data-omitted-table="` + htmlkit.Escape(id) + `" data-kind="table_grid" hidden></span>`
}

// printIdentity is the id attribute of a table or a cell block, or, in a repeated row's copy, the name of the one it
// copies (data-repeat-of), so the page holds each id once, at the row's first print.
func printIdentity(id string, repeatCopy bool) string {
	if repeatCopy {
		return `data-repeat-of="` + htmlkit.Escape(id) + `"`
	}
	return `id="` + htmlkit.Escape(id) + `"`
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
	scale := p.tableScale()
	headerRows := listOf(records.Grid["header_rows"])
	footerRows := listOf(records.Grid["footer_rows"])
	layoutHeaders := layout.HeaderRows()
	outer, around, nested := p.repeatCopy, p.nestedRules, outerRules{}
	p.nestedRules = nested
	enclosing, boxes, textAround := p.rowPrint, p.tableBoxes, p.gridSize
	p.tableBoxes, p.gridSize = contrast.CellBoxesOf(span.Grid), cmp.Or(gridTextSize(span.Grid), textAround)
	defer func() {
		p.repeatCopy, p.nestedRules, p.rowPrint, p.tableBoxes, p.gridSize = outer, around, enclosing, boxes, textAround
	}()
	display, err := layout.DisplayRows()
	if err != nil {
		panic(err)
	}
	headerMap := htmlkit.BuildTableHeaderMap(tableID, tablemodel.WithoutPagination(display), layout, func(cellID string) bool {
		return p.doc != nil && p.doc.Nodes[cellID] != nil && p.doc.Nodes[cellID].Type == "table_cell"
	})
	// The header map covers every print of an enclosing row; the page shows the rows of this one.
	own := enclosing.Of(display)
	if !own.Written() {
		return omittedTable(tableID)
	}
	shown := own.Rows(display)
	flowed := p.flowing
	defer func() { p.flowing = flowed }()
	p.flowing = p.flowingTable(span.Grid, layout, shown, rawNodes)
	gaps := make([]float64, len(shown))
	if !p.pixelTables {
		gaps = htmlkit.RowGaps(layout, shown)
	}
	renderedRows, order := make([]string, len(shown)), paintOrderOf(layout, shown)
	for index, entry := range shown {
		p.repeatCopy, p.rowPrint = outer || entry.Occurrence > 0, own.Within(display, entry)
		var cells strings.Builder
		for _, cell := range entry.Cells {
			cells.WriteString(p.richTableCell(cell, cellsByID[cell.ID], records, layout, headerMap, cellSetting{htmlkit.GapBelow(gaps, index, cell), order.cells[cell.ID]}))
		}
		role := ""
		if rowListContains(headerRows, entry.Row) {
			role = ` data-header-row="true"`
		}
		renderedRows[index] = "<tr data-row=\"" + itoa(entry.Row) + "\" data-page=\"" + toS(entry.Page) + "\" data-occurrence=\"" +
			itoa(entry.Occurrence) + "\" data-role=\"" + htmlkit.Escape(toS(entry.Role)) + "\" style=\"height:" +
			scale.Distance(rubynum.Sum(layout.RowHeights[:entry.Row]), rubynum.Add(layout.RowHeights[entry.Row], gaps[index])) + p.rowLine(entry.Cells, cellsByID) + order.rows[index] + "\"" + role + ">" + cells.String() + "</tr>"
	}
	headEnd, footStart := htmlkit.RichTableSectionBounds(shown, layoutHeaders, headerRows, footerRows)
	sections := wrapTableSection("thead", strings.Join(renderedRows[:headEnd], "")) +
		wrapTableSection("tbody", strings.Join(renderedRows[headEnd:footStart], "")) +
		wrapTableSection("tfoot", strings.Join(renderedRows[footStart:], ""))
	var columns strings.Builder
	for column, value := range layout.ColumnWidths {
		size := scale.Distance(rubynum.Sum(layout.ColumnWidths[:column]), value)
		if p.flowing {
			size = "100%"
		}
		columns.WriteString("<col data-width-sp=\"" + toS(value) + "\" style=\"width:" + size + "\"/>")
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
	table := "<table" + layoutTableRole(p.root, span.Grid, rawNodes) + " " + printIdentity(tableID, outer) + p.tableName(span) + " data-kind=\"table_grid\" data-schema=\"" + tablemodel.Version + "\" " +
		"data-grid-meta=\"" + htmlkit.Escape(string(metadata)) + "\" " +
		"style=\"" + p.tableWidth(scale.Length(rubynum.Sum(layout.ColumnWidths))) + p.standingOut(records, layout, shown) + order.table + "color:" + color + "\">" +
		columnGroup + sections + "</table>"
	rules := p.richOuterRules(layout, shown)
	rules.hold(nested)
	around.hold(rules)
	return rules.scrollWrap(table)
}

func rowListContains(values []any, row int) bool {
	return slices.ContainsFunc(values, func(value any) bool { return equalValues(value, int64(row)) })
}

var (
	horizontalAlignments = map[string]string{"l": "left", "c": "center", "r": "right", "d": "right"}
	verticalAlignments   = map[string]string{"middle": "middle", "top": "top", "bottom": "bottom"}
)

// cellSetting is how a cell stands among the others. gap is the space below it in which rules stand clear of the rows
// (htmlkit.RowGaps): the cell's bottom padding. order is its style in the painting order.
type cellSetting struct {
	gap   float64
	order string
}

// richTableCell writes a cell.
func (p *Paper) richTableCell(placed *tablemodel.Cell, typed *paperdoc.Cell, records *tablemodel.TableRecords, layout *tablemodel.Layout, headerMap *htmlkit.TableHeaderMap, setting cellSetting) string {
	gap := setting.gap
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
	scale := p.tableScale()
	leftSP, rightSP := p.sideSpace(records, cell)
	left, right := scale.Coordinate(leftSP), scale.Coordinate(rightSP)
	wrapping := "nowrap"
	if p.flowing || truthy(fetchOr(cell, "wrap", true)) {
		wrapping = "normal"
	}
	if typed == nil {
		typed = paperdoc.CellFromMap(cell)
	}
	// The cell's padding is its content's margin: Chromium widens spanning columns by fractions
	// of a pixel to distribute a spanning cell's own padding.
	room := "0"
	if gap > 0 {
		room = "0 0 " + scale.Length(gap)
	}
	rect := layout.CellRect(placed)
	space := cellSpace{scale.Coordinate(rect.Right) - scale.Coordinate(rect.Left), left, right}
	vertical, leadPart, lead := p.verticalPlace(records, cell, vertical)
	style := "position:relative;isolation:isolate;box-sizing:border-box;border:0;" + p.cellWidth(placed.Colspan) + "padding:" + room + ";" +
		"vertical-align:" + vertical + ";text-align:" + horizontal + ";white-space:" + wrapping + ";line-height:normal;" + setting.order
	tag, scope, named, inlineFormulaNames := p.headerCellInfo(placed, recordCell, typed, layout)
	around := p.inHead
	p.inHead = around || tag == "th" // a table inside a head belongs to it
	content, fillBox := p.richCellContent(typed, inlineFormulaNames)
	p.inHead = around
	if wrapping == "normal" && !p.flowing && !p.pixelTables {
		content = brokenAddresses(content, typed, (space.width-left-right)*float64(p.base))
	}
	contentStyle := p.contentWidth(scale, space, records.StandsOut(cell)) + "margin:" + sideMargins(scale, left, right) + lead + p.cellIndent(records, cell, typed) + decimalPad(layout, placed) + targetHeight(content)
	content, contentStyle = p.turnedCell(records, cell, content, contentStyle)
	contentHidden := ""
	if named != "" || content == "" {
		contentHidden = ` aria-hidden="true"`
	}
	metadata, err := canonjson.Marshal(records.BrowserCellRecord(placed))
	if err != nil {
		fail("%v", err)
	}
	var rules strings.Builder
	for _, rule := range layout.RulesFor(placed) {
		record := rule.BrowserRecord()
		rules.WriteString(richTableRule(scale, record, p.ruleInk(record), ruleSetting{rule.AreaFill, gap}))
	}
	anchor := p.cellAnchor(placed.ID)
	headerAttrs := headerMap.CellAttrs(anchor != "", placed.ID, p.repeatCopy)
	return "<" + tag + " " + anchor + scope + headerAttrs + fillBox + "data-rich-cell=\"" + htmlkit.Escape(fetchString(cell, "id")) + "\" rowspan=\"" + toS(fetch(cell, "rowspan")) + "\" " +
		"colspan=\"" + toS(fetch(cell, "colspan")) + "\" data-cell-meta=\"" + htmlkit.Escape(string(metadata)) + "\" " +
		"style=\"" + style + "\"><div data-cell-content" + leadPart + cornersAttr(typed) + p.numberedAttr(typed) + contentHidden + " style=\"" + contentStyle + "\">" + content + "</div>" + rules.String() + named + "</" + tag + ">"
}

// sideMargins is the margin of a cell's content.
func sideMargins(scale htmlkit.TableScale, left, right float64) string {
	if left == right {
		return "0 " + scale.CSS(left)
	}
	return "0 " + scale.CSS(right) + " 0 " + scale.CSS(left)
}

// headerCellInfo resolves the tag, scope, formula-only clipped name, and whether inline math spans
// inside this cell should carry clipped header names in reading order.
func (p *Paper) headerCellInfo(placed *tablemodel.Cell, recordCell *tablemodel.Cell, typed *paperdoc.Cell, layout *tablemodel.Layout) (tag, scope, named string, inlineFormulaNames bool) {
	header := layout.HTMLCellScope(placed)
	if header == "" {
		return "td", "", "", p.headerFormulaNames
	}
	if name := p.formulaCellName(recordCell, typed); name != "" {
		return "th", headerScope(header) + " ", p.formulaNameSpan(name, p.headerEnglish(typed.Content)), false
	}
	return "th", headerScope(header) + " ", "", true
}

func (p *Paper) richCellContent(cell *paperdoc.Cell, inlineFormulaNames bool) (string, string) {
	outer, words, spaces, inCell := p.headerFormulaNames, p.headerFormulaWords, p.headerFormulaSpaces, p.inCell
	p.headerFormulaNames, p.inCell = inlineFormulaNames, true
	if inlineFormulaNames {
		p.headerFormulaSpaces = formulaSpaces(cell.Content)
	}
	if inlineFormulaNames && !outer {
		p.headerFormulaWords = p.headerEnglish(cell.Content)
	}
	defer func() {
		p.headerFormulaNames, p.headerFormulaWords, p.headerFormulaSpaces, p.inCell = outer, words, spaces, inCell
	}()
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
	names, words := []string{}, []string{}
	english := p.headerEnglish(cell.Content)
	for _, span := range formulas {
		// A single clipped name hides the cell contents. Keep a linked
		// header exposed and name its other formulas inline, in order.
		id := mustString(span.Node, "node")
		if span.LinkTarget != nil || span.CitationLink != nil || p.externalMathLink(id) != nil ||
			(len(p.node(id).Content) != 0 && p.formulaLinks(id, p.renderMath(id)) != "") {
			return ""
		}
		if name := p.formulaSpanName(span, english); name != "" {
			names = append(names, name)
			if english {
				words = append(words, p.formulaSpanWords(span))
			}
		}
	}
	return mathexport.HeaderName(names, words)
}

// headerEnglish reports whether the formulas of a header cell with this content are named in words.
func (p *Paper) headerEnglish(content []*paperdoc.Span) bool {
	if p.doc == nil {
		return false
	}
	tag, _ := p.doc.Language["tag"].(string)
	source, _ := p.doc.Language["source"].(string)
	return mathexport.HeaderEnglish(tag, source, recordedLanguages(content, 0))
}

// recordedLanguages are the languages the spans record, nested grids' cells included: "" for text
// without one. A formula or an image counts only when it records one.
func recordedLanguages(spans []*paperdoc.Span, depth int) []string {
	var result []string
	if depth > maxStackDepth {
		return result
	}
	for _, span := range spans {
		switch {
		case span == nil:
		case span.Lang != nil:
			result = append(result, *span.Lang)
		case span.Type == "text" && span.Text != nil && strings.TrimFunc(*span.Text, unicode.IsSpace) != "":
			result = append(result, "")
		case span.Type == "table_grid" && span.Grid != nil:
			for _, inner := range span.Grid.Cells {
				if inner != nil {
					result = append(result, recordedLanguages(inner.Content, depth+1)...)
				}
			}
		}
	}
	return result
}

// formulaSpanWords is a math span's name in English words, "" when it has none (mathexport.SpokenName).
func (p *Paper) formulaSpanWords(span *paperdoc.Span) string {
	node := p.node(mustString(span.Node, "node"))
	words, _ := mathexport.SpokenName(mathexport.ParsePaper(mustString(node.MathML, "mathml")), mathexport.AuthorTeX(node.Map()), p.macros, p.meanings, p.sets)
	return words
}

// formulaSpanName returns the accessible text name of a math span: its linear form, for English ears or for any,
// else its visible MathML text.
func (p *Paper) formulaSpanName(span *paperdoc.Span, english bool) string {
	mathID := mustString(span.Node, "node")
	node := p.node(mathID)
	math := mathexport.ParsePaper(mustString(node.MathML, "mathml"))
	name := mathexport.AltText(math)
	if english {
		name = mathexport.EnglishAltText(math)
	}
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
// An English name in a document not known to be English says its language. The spaces at its ends are kept (pre).
func (p *Paper) formulaNameSpan(name string, english bool) string {
	language := ""
	if english && !p.headerEnglish(nil) {
		language = ` lang="en"`
	}
	return "<span data-header-name" + language + " style=\"" + clippedStyle + "\">" + htmlkit.Escape(name) + "</span>"
}

// clippedStyle keeps text for assistive technology out of sight, its end spaces kept (pre).
const clippedStyle = "position:absolute;width:1px;height:1px;margin:-1px;padding:0;border:0;overflow:hidden;clip-path:inset(50%);white-space:pre"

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

// ruleSetting is how a rule stands in its cell: whether it paints an area behind the text, and the
// gap below the cell's row, which a rule at the bottom is placed from the top of.
type ruleSetting struct {
	areaFill bool
	gap      float64
}

func richTableRule(scale htmlkit.TableScale, rule map[string]any, ink string, setting ruleSetting) string {
	start := rubynum.Mul(fetch(rule, "start"), int64(100))
	length := rubynum.Mul(rubynum.Sub(fetch(rule, "end"), fetch(rule, "start")), int64(100))
	side := fetchString(rule, "side")
	styleName, _ := rule["style"].(string)
	center := inwardOffset(rule)
	if side == "bottom" {
		center += setting.gap
	}
	edge, thickness := scale.RuleBand(center, fetch(rule, "thickness_sp"), styleName)
	size := "top:" + toS(start) + "%;height:" + toS(length) + "%;width:" + thickness
	if rule["axis"] == "horizontal" {
		size = "left:" + toS(start) + "%;width:" + toS(length) + "%;height:" + thickness
	}
	paint, marker := "background:currentColor", ""
	if image := ruleImage(rule, scale.InPixels()); image != "" {
		paint = "--rule-image:" + image + ";background-image:var(--rule-image);background-color:transparent"
		marker = "data-rule-style=\"" + fetchString(rule, "style") + "\" "
	}
	// An area rule paints behind the text and can extend into the next cell.
	// Use the same dark palette as cell fills, even for colors absent from the
	// cell metadata. The light theme keeps the rule's original PDF paint.
	color, _ := rule["color"].(string)
	if fill, ok := contrast.Parse(color); setting.areaFill && ok && marker == "" {
		marker = "data-area-fill=\"\" "
		paint += ";--area-light:" + fill.Hex() + ";--area-dark:" + contrast.DarkFill(fill).Hex()
	} else if ink != "" {
		paint += ";color:" + ink
	}
	zIndex := ""
	if setting.areaFill {
		zIndex = "z-index:-1;"
	}
	style := "position:absolute;" + zIndex + "display:block;" + paint + ";pointer-events:none;" + size + ";" + side + ":" + edge
	encoded, err := canonjson.Marshal(rule)
	if err != nil {
		fail("%v", err)
	}
	return "<span data-rich-rule=\"" + htmlkit.Escape(string(encoded)) + "\" " + marker + "aria-hidden=\"true\" style=\"" + style + "\"></span>"
}

// ruleImage is the gradient that paints a dashed, dotted or double rule on its box, which keeps the
// solid rule's size and place (a CSS border would snap the rule's thickness to a whole pixel): dashes
// of the length the PDF's leader repeats, or the two lines of a double rule with the true gap
// between them. The empty string for a solid rule. A browser rounds the box to whole device pixels,
// so a double rule's second line is placed from the box's far end, where the last pixel always is;
// only a pixel table keeps it at its distance from the first.
func ruleImage(rule map[string]any, pixelTable bool) string {
	toward := "90deg"
	if rule["axis"] != "horizontal" {
		toward = "180deg"
	}
	switch fetchOr(rule, "style", "") {
	case "double":
		line, thickness := htmlkit.LinePixels(fetch(rule, "line_sp")), htmlkit.LinePixels(fetch(rule, "thickness_sp"))
		if !pixelTable {
			line := toS(max(line, visibleLine)) + "px"
			return "linear-gradient(" + doubleDirection(rule) + ",currentColor " + line + ",transparent " + line +
				",transparent calc(100% - " + line + "),currentColor calc(100% - " + line + "))"
		}
		return "linear-gradient(" + doubleDirection(rule) + ",currentColor 0," + "currentColor " + toS(line) + "px,transparent " + toS(line) + "px," +
			"transparent " + toS(thickness-line) + "px,currentColor " + toS(thickness-line) + "px,currentColor " + toS(thickness) + "px)"
	case "dashed", "dotted":
		dash := htmlkit.LinePixels(fetchOr(rule, "dash_sp", int64(0)))
		gap := htmlkit.LinePixels(fetchOr(rule, "gap_sp", int64(0)))
		if dash <= 0 {
			return ""
		}
		return "repeating-linear-gradient(" + toward + ",currentColor 0," + "currentColor " + toS(dash) + "px,transparent " + toS(dash) + "px,transparent " + toS(dash+gap) + "px)"
	}
	return ""
}

// visibleLine is the least thickness in CSS pixels at which a gradient's line colors the pixel at
// its edge: a gradient is sampled at the centers of pixels.
const visibleLine = 0.51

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
	scale := p.tableScale()
	height := rubynum.Add(cell.HeightSP, cell.DepthSP)
	alignments := letters.FindAllString(grid.Preamble, -1)
	if column >= len(alignments) {
		failIndex()
	}
	style := "position:relative;box-sizing:border-box;padding:0;border:0;vertical-align:top;white-space:nowrap;" +
		"width:" + scale.Distance(originX, cell.WidthSP) + ";height:" + scale.Distance(originY, rubynum.Add(height, gap)) +
		";text-align:" + horizontalAlignments[alignments[column]]
	lineHeight, leadPart := scale.Distance(originY, height), ""
	if lead := tablemodel.ClassicLead(cell); lead > 0 && !p.pixelTables {
		lineHeight, leadPart = "normal;--lead:"+scale.Length(lead), ` data-lead="`+tablemodel.LeadLine+`"`
	}
	textStyle := "display:block;height:" + scale.Distance(originY, height) + ";line-height:" + lineHeight + ";" +
		"font-size:" + scale.Length(cell.FontSizeSP)
	attributes := []string{
		"data-width-sp=\"" + toS(cell.WidthSP) + "\"",
		"data-height-sp=\"" + toS(cell.HeightSP) + "\"",
		"data-depth-sp=\"" + toS(cell.DepthSP) + "\"",
		"data-font-size-sp=\"" + toS(cell.FontSizeSP) + "\"",
	}
	var borders strings.Builder
	for _, border := range cell.Borders {
		fields := ojson.Object{{"depth", border.Depth}, {"height", border.Height}, {"width", border.Width}, {"x", border.X}}
		borders.WriteString(verticalRule(scale, fields, border, originX, verticalReach(scale, grid, row, height, originY)))
	}
	if column == 0 {
		borders.WriteString(horizontalTableRules(scale, grid, row, height, originY, place.projected))
	}
	text := ""
	if cell.HasRuns {
		p.classicCell = true
		var textSb457 strings.Builder
		for _, run := range cell.Runs {
			span := &paperdoc.Span{Type: "text", Text: &run.Text}
			if fields, ok := run.Style.(map[string]any); ok {
				span.Style = paperdoc.StyleFromMap(fields)
			}
			textSb457.WriteString(p.renderSpan(span))
		}
		text += textSb457.String()
		p.classicCell = false
	} else {
		text = htmlkit.Escape(cell.Text)
	}
	tag := "td"
	if place.scope != "" && strings.TrimFunc(cell.Text, unicode.IsSpace) != "" {
		tag, attributes = "th", append(attributes, headerScope(place.scope))
	}
	return "<" + tag + " " + place.anchor + strings.Join(attributes, " ") + " style=\"" + style + "\"><span data-cell-text" + leadPart + " style=\"" + textStyle + "\">" +
		text + "</span>" + borders.String() + "</" + tag + ">"
}

func horizontalTableRules(scale htmlkit.TableScale, grid *tablemodel.ClassicGrid, row int, height, originY any, projected bool) string {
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
		builder.WriteString(horizontalRule(scale, fields, border, top, originY))
	}
	return builder.String()
}

// reach is where a row's vertical rules start and how far down they go, as CSS lengths in its cells.
type reach struct{ top, height string }

// verticalReach is the reach of a classic row's vertical rules: the whole row with the gap of the
// rule below it, so they meet the next row's. The gap scales and the rule in it keeps its
// thickness, so at the table's top and bottom they end at the outer edge of the rule there. In a
// pixel table they are as tall as the row's text box, which the rules touch.
func verticalReach(scale htmlkit.TableScale, grid *tablemodel.ClassicGrid, row int, height, originY any) reach {
	origin := scale.Edge(originY)
	if scale.InPixels() {
		return reach{scale.Between(origin, origin), scale.Distance(originY, height)}
	}
	bottom := rubynum.Add(originY, height)
	start, end := origin, scale.Edge(rubynum.Add(bottom, tableRowGap(grid, row)))
	for _, border := range grid.HorizontalBorders {
		half := rubynum.Fdiv(border.Height, 2.0)
		if row == 0 && equalValues(border.AfterRow, int64(0)) {
			start = scale.RuleEdge(rubynum.Sub(originY, half), border.Height, -1)
		}
		if row == len(grid.Rows)-1 && equalValues(border.AfterRow, int64(len(grid.Rows))) {
			end = scale.RuleEdge(rubynum.Add(bottom, half), border.Height, 1)
		}
	}
	return reach{scale.Between(origin, start), scale.Between(start, end)}
}

// verticalRule is a classic cell's vertical rule in the cell's column, which starts at originX.
func verticalRule(scale htmlkit.TableScale, fields ojson.Object, border tablemodel.VerticalBorder, originX any, rows reach) string {
	center := rubynum.Add(border.X, rubynum.Fdiv(border.Width, 2.0))
	left, width := scale.SnappedRuleBand(originX, center, border.Width)
	return tableRule("vertical", fields, ruleBox{left, rows.top, width, rows.height})
}

// horizontalRule is a classic table's horizontal rule, its top edge at top in the row that starts at originY.
func horizontalRule(scale htmlkit.TableScale, fields ojson.Object, border tablemodel.HorizontalBorder, top, originY any) string {
	center := rubynum.Add(top, rubynum.Fdiv(border.Height, 2.0))
	edge, height := scale.SnappedRuleBand(originY, center, border.Height)
	return tableRule("horizontal", fields, ruleBox{scale.Length(int64(0)), edge, scale.Length(border.Width), height})
}

// ruleBox is a rule's place in its cell and its size, as CSS lengths.
type ruleBox struct{ left, top, width, height string }

func tableRule(kind string, fields ojson.Object, box ruleBox) string {
	attributes := []string{}
	for _, field := range fields {
		attributes = append(attributes, "data-"+strings.ReplaceAll(field.Key(), "_", "-")+"=\""+toS(field.Value())+"\"")
	}
	style := "position:absolute;display:block;background:currentColor;pointer-events:none;" +
		"left:" + box.left + ";top:" + box.top + ";width:" + box.width + ";height:" + box.height
	return "<span data-rule=\"" + kind + "\" " + strings.Join(attributes, " ") + " aria-hidden=\"true\" style=\"" + style + "\"></span>"
}

// tableScale is the document's one conversion of table lengths to CSS.
func (p *Paper) tableScale() htmlkit.TableScale {
	if p.pixelTables {
		return htmlkit.PixelTableScale()
	}
	return htmlkit.NewTableScale(p.base)
}

// runStyle is what a text run's size and defaults are written against: the document's body size,
// and whether body defaults may be left out. A classic cell sets its own font size, so its runs
// spell their defaults; in a pixel table they keep their TeX size (base 0).
func (p *Paper) runStyle() (base int64, compact bool) {
	if p.classicCell && p.pixelTables {
		return 0, !p.inHeading
	}
	return p.base, !p.inHeading && !p.classicCell
}

// boxLength converts a picture's TeX length to CSS: in a table cell it scales with the table,
// elsewhere it keeps its size in CSS pixels.
func (p *Paper) boxLength(sp any) string {
	if p.inCell && !p.pixelTables {
		return p.tableScale().Length(sp)
	}
	return htmlkit.Pixels(sp) + "px"
}

func itoa(value int) string { return toS(int64(value)) }
