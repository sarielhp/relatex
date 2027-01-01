package browser

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

type shrunkCell struct {
	table           string
	native, browser float64
}

type richCheck struct {
	scale     tableScale
	root      string
	nodes     map[string]any
	anchors   map[[2]int]string
	shrunk    *[]shrunkCell
	headerIDs *[]string
	table     string
	records   *tablemodel.TableRecords
	layout    *tablemodel.Layout
	headerMap *htmlkit.TableHeaderMap
	color     string
	gaps      []float64           // the space below each shown row for its rules (htmlkit.RowGaps)
	print     tablemodel.RowPrint // the print of an enclosing repeated row that shows the table
	widths    []float64           // the widths of the columns on the page, once checked (cellroom.go)
	listWidth float64             // the width of a list of text that takes the page's (flowtable.go), 0 for any other table
}

func (r *richCheck) validate(table tableObservation, span tableSpan, name string, explicitNamed bool) {
	r.table = toS(span.id)
	r.layout, r.records = readDisplayedLayout(r.root, span.grid.object())
	expected := []string{"data-grid-meta", "data-kind", "data-schema", "id", "style"}
	presentational := tablemodel.PresentationalRecord(r.root, span.grid.object(), nil)
	if presentational {
		expected = append(expected, "role")
	}
	if name != "" {
		expected = append(expected, "aria-labelledby")
	} else if explicitNamed {
		expected = append(expected, "aria-label")
	}
	slices.Sort(expected)
	if !equalValues([]any{table.id.raw, table.kind.raw, table.schema.raw, table.attributes.raw, table.name.raw, table.visible.raw},
		[]any{span.id, "table_grid", tablemodel.Version, canonjson.Strings(expected), nameValue(name), true}) {
		fail("Browser changed rich table markup")
	}
	display := must(r.layout.DisplayRows())
	r.headerMap = htmlkit.BuildTableHeaderMap(r.table, tablemodel.WithoutPagination(display), r.layout, func(cellID string) bool {
		node, ok := r.nodes[cellID].(map[string]any)
		return ok && node["type"] == "table_cell"
	})
	layoutHeaders := r.layout.HeaderRows()
	headerRows, _ := r.records.Grid["header_rows"].([]any)
	footerRows, _ := r.records.Grid["footer_rows"].([]any)
	shown := r.print.Of(display).Rows(display)
	r.gaps = htmlkit.RowGaps(r.layout, shown)
	headEnd, footStart := htmlkit.RichTableSectionBounds(shown, layoutHeaders, headerRows, footerRows)
	shapeEntries := []tableShapeEntry{{Tag: "COLGROUP", Attributes: []any{}}}
	if headEnd > 0 {
		shapeEntries = append(shapeEntries, tableShapeEntry{Tag: "THEAD", Attributes: []any{}})
	}
	if headEnd < footStart {
		shapeEntries = append(shapeEntries, tableShapeEntry{Tag: "TBODY", Attributes: []any{}})
	}
	if footStart < len(shown) {
		shapeEntries = append(shapeEntries, tableShapeEntry{Tag: "TFOOT", Attributes: []any{}})
	}
	shape := toCanon(shapeEntries)
	expectEqual(table.shape.required(), shape, "Browser changed rich table structure")
	r.verifyWidth(table, r.flowingList(shown, presentational))
	rows := table.rows.list()
	rejectIf(len(rows) != len(shown), "Browser changed rich table row count")
	r.verifyColumns(table.columns.list(), r.roomNeeds(rows, shown))
	richMeasure(table.width, r.across(0, len(r.widths)), tolerance)
	for index, value := range rows {
		r.verifyRow(readRow(value), shown[index], index)
	}
}

func (r *richCheck) verifyRow(row rowObservation, entry tablemodel.DisplayRow, place int) {
	rich := toCanon(richRowExpect{Row: int64(entry.Row), Page: entry.Page, Occurrence: int64(entry.Occurrence), Role: entry.Role})
	expectEqual(row.richRow.raw, rich, "Browser changed logical/physical table row ownership")
	expected := []string{"data-occurrence", "data-page", "data-role", "data-row", "style"}
	headers, _ := r.records.Grid["header_rows"].([]any)
	for _, header := range headers {
		if equalValues(header, int64(entry.Row)) {
			expected = append(expected, "data-header-row")
			break
		}
	}
	slices.Sort(expected)
	shape := make([]any, len(entry.Cells))
	for index, cell := range entry.Cells {
		shape[index], _ = cellMarkup(r.layout.HeaderCell(cell), richCellMarkup(r.records.CellRecord(cell.ID)))
	}
	rejectIf(!equalValues(row.attributes.required(), canonjson.Strings(expected)) || !equalValues(row.shape.required(), shape), "Browser changed rich table row markup")
	cells := row.cells.list()
	rejectIf(len(cells) != len(entry.Cells), "Browser changed rich table cell count")
	for index, cell := range cells {
		r.verifyCell(readCell(cell), entry.Cells[index], entry.Occurrence, htmlkit.GapBelow(r.gaps, place, entry.Cells[index]))
	}
}

func richMeasure(size field, expected, allowed float64) {
	observed := number(size.required())
	if math.Abs(observed-expected) <= allowed {
		return
	}
	fail("Browser changed rich table %s (%s px for %s)", size.name, rounded(size.required()), toS(roundFloat(expected, 4)))
}

// rounded is value.round(4).to_s: an Integer stays itself.
func rounded(value any) string {
	if number, ok := value.(int64); ok {
		return toS(number)
	}
	return toS(roundFloat(number(value), 4))
}

func (r *richCheck) expectedCellAnchor(placed *tablemodel.Cell, occurrence int) string {
	if occurrence != 0 || r.print.Index > 0 {
		return ""
	}
	if anchor := r.anchors[[2]int{int(placed.Row), int(placed.Column)}]; anchor != "" {
		return anchor
	}
	if r.headerMap == nil {
		return ""
	}
	headerID := r.headerMap.IDs[placed.ID]
	if headerID != "" && r.headerIDs != nil && headerID != placed.ID {
		*r.headerIDs = append(*r.headerIDs, headerID)
	}
	return headerID
}

func (r *richCheck) expectedCellAttrs(placed *tablemodel.Cell, cell map[string]any) []string {
	attrs := richCellMarkup(cell)
	if r.headerMap != nil && r.headerMap.Headers[placed.ID] != "" {
		attrs = append(slices.Clone(attrs), "headers")
		slices.Sort(attrs)
	}
	return attrs
}

func (r *richCheck) verifyHeaders(observed cellObservation, id string) {
	expected := ""
	if r.headerMap != nil {
		expected = r.headerMap.Headers[id]
	}
	if observed.headers.present != (expected != "") || observed.headers.present && observed.headers.raw != expected {
		fail("Browser changed header associations for cell %s (expected %q, saw %v)", id, expected, observed.headers.raw)
	}
}

func (r *richCheck) verifyCell(observed cellObservation, placed *tablemodel.Cell, occurrence int, gap float64) {
	r.verifyHeaders(observed, placed.ID)
	cell := r.records.CellRecord(placed.ID)
	scope := r.layout.HTMLCellScope(placed)
	anchor := r.expectedCellAnchor(placed, occurrence)
	tag, attributes := cellMarkup(scope != "", checkCellAnchor(observed, anchor, anchor != "" && anchor == placed.ID, r.expectedCellAttrs(placed, cell)))
	native := r.scale.pixels(r.printedHeight(placed) + gap)
	if !equalValues([]any{observed.tag.raw, observed.attributes.raw, observed.visible.raw}, []any{tag, attributes, !flatCell(native, cell)}) ||
		scope != "" && observed.scope.raw != scope {
		fail("Browser changed rich table cell markup: %v %v visible=%v, expected %s %v scope %q (%v)", observed.tag.raw, observed.attributes.raw, observed.visible.raw, tag, attributes, scope, observed.scope.raw)
	}
	rich := readCellStyle(observed.rich.required())
	if !equalValues(rich.metadata.required(), r.records.BrowserCellRecord(placed)) ||
		!equalValues([]any{rich.rowspan.raw, rich.colspan.raw}, []any{cell["rowspan"], cell["colspan"]}) {
		fail("Browser changed rich cell span/identity")
	}
	horizontal, ok := alignments[toS(fetchOr(cell, "alignment", "l"))]
	if !ok {
		lookupFail("key not found: " + inspectValue(fetchOr(cell, "alignment", "l")))
	}
	wrapping := "nowrap"
	if r.listWidth > 0 || truthy(fetchOr(cell, "wrap", true)) {
		wrapping = "normal"
	}
	if !equalValues([]any{rich.alignment.raw, rich.wrapping.raw}, []any{horizontal, wrapping}) {
		fail("Browser changed rich cell alignment/wrapping")
	}
	r.verifyPlace(rich, cell)
	if background := cellBackground(cell); !equalValues(rich.background.raw, background) {
		fail("Browser changed rich cell fill: %v, expected %v", rich.background.raw, background)
	}
	left, right := r.records.SideSpace(cell)
	if r.listWidth > 0 {
		left, right = r.records.RecordedSpace(cell)
	}
	richMeasure(rich.paddingLeft, r.scale.pixels(left), tolerance)
	richMeasure(rich.paddingRight, r.scale.pixels(right), tolerance)
	richMeasure(observed.width, r.across(int(placed.Column), int(placed.Colspan)), tolerance)
	// A browser that sets a row shorter than the native one (its own font metrics) does not
	// stop the export: the loss is reported in the verification instead.
	if number(observed.height.required())+tolerance < native {
		*r.shrunk = append(*r.shrunk, shrunkCell{r.table, roundFloat(native, 4), roundFloat(number(observed.height.required()), 4)})
	}
	rules := r.layout.RulesFor(placed)
	observedRules := rich.rules.list()
	rejectIf(len(observedRules) != len(rules), "Browser changed rich cell border count")
	for index, rule := range observedRules {
		r.verifyRule(readRule(rule), rules[index], observed, gap)
	}
}

func (r *richCheck) printedHeight(placed *tablemodel.Cell) float64 {
	rect := r.layout.CellRect(placed)
	return number(rect.Bottom) - number(rect.Top)
}

// layoutUnit is the least length a browser gives a box, in px.
const layoutUnit = 1.0 / 64

// flatCell is whether a cell has no height on the page: an empty one of a row that TeX set without any, as an author block that begins with
// \\[-20pt] does (papers6/0038).
func flatCell(height float64, cell map[string]any) bool {
	content, _ := cell["content"].([]any)
	return height < layoutUnit && len(content) == 0
}

// cellMarkup is a table cell's element and attributes: a header cell (decisions 088, 131) is a
// TH with scope, any other a TD.
func cellMarkup(header bool, attributes []string) (string, []any) {
	if !header {
		return "TD", canonjson.Strings(attributes)
	}
	names := append(slices.Clone(attributes), "scope")
	slices.Sort(names)
	return "TH", canonjson.Strings(names)
}

// ruleImages are the background images a styled rule paints with (html.ruleImage): a solid rule has
// none and paints its colour.
var ruleImages = map[string]string{"dashed": "repeating-linear-gradient(", "dotted": "repeating-linear-gradient(", "double": "linear-gradient("}

// ruleFill is the background colour a rule paints with: its own recorded ink for a solid rule that has one (rule_paint,
// carried into the grid), else the table's text colour; none for a styled one (its gradient paints).
func (r *richCheck) ruleFill(look tablemodel.RuleLook) string {
	if look.Style != "" {
		return "rgba(0, 0, 0, 0)"
	}
	if ink := look.Color; ink != "" {
		return must(paintmodel.CSSRGB(ink))
	}
	return r.color
}

// verifyRuleImage: the rule paints in its style, the gradient of its dashes or of the two lines of a
// double rule, and a solid rule paints no image.
func verifyRuleImage(image, style string) {
	prefix, styled := ruleImages[style]
	switch {
	case style != "" && !styled:
		fail("Rich table rule has the unknown style %s", style)
	case styled && !strings.HasPrefix(image, prefix):
		fail("Browser changed rich table rule style (%s paints %s)", style, image)
	case !styled && image != "none":
		fail("Browser painted a solid rich table rule with an image (%s)", image)
	}
}

// verifyRule checks a rule's paint and place. A rule at the bottom of a cell is placed from the bottom
// of the row above the gap, so it stays between the two rows however tall the browser sets them.
func (r *richCheck) verifyRule(observed ruleObservation, native tablemodel.RuleSegment, cell cellObservation, gap float64) {
	image := "none"
	if observed.image.present {
		image = toS(observed.image.raw)
	}
	verifyRuleImage(image, native.Look.Style)
	expected := []any{native.BrowserRecord(), "true", true, "absolute", r.ruleFill(native.Look), "", int64(0)}
	differing := []string{}
	for index, field := range []field{observed.metadata, observed.hidden, observed.visible, observed.position, observed.background, observed.text, observed.children} {
		if !equalValues(field.raw, expected[index]) {
			differing = append(differing, fmt.Sprintf("%s %v, expected %v", field.name, field.raw, expected[index]))
		}
	}
	if len(differing) > 0 {
		fail("Browser changed rich table rule paint/identity (%s)", strings.Join(differing, ", "))
	}
	width, height := number(cell.width.required()), number(cell.height.required())
	center := number(native.OffsetSP)
	if native.Side == "bottom" {
		center -= gap
	}
	band, thickness := r.scale.richRuleBand(center, native.ThicknessSP, native.Look.Style)
	start, end := number(native.Start), number(native.End)
	var box [4]float64
	if native.Axis == "horizontal" {
		edge := height
		if native.Side == "top" {
			edge = 0
		}
		box = [4]float64{width * start, edge + band, width * (end - start), thickness}
	} else {
		edge := width
		if native.Side == "left" {
			edge = 0
		}
		box = [4]float64{edge + band, height * start, thickness, height * (end - start)}
	}
	// A rule is placed from its cell's edge: two boxes, each snapped to a layout unit.
	for index, key := range []field{observed.left, observed.top, observed.width, observed.height} {
		richMeasure(key, box[index], 2*tolerance)
	}
}

// richCellMarkup are a rich cell's attributes: a cell with a colortbl fill of its own is marked
// as a fill box (data-fill-box), which each theme paints.
func richCellMarkup(cell map[string]any) []string {
	if contrast.CellFill(cell) == "" {
		return slices.Clone(richCellAttributes)
	}
	names := append(slices.Clone(richCellAttributes), "data-fill-box")
	slices.Sort(names)
	return names
}

// cellBackground is the background the light theme paints a rich cell with: its colortbl fill,
// the PDF's paint, or none.
func cellBackground(cell map[string]any) string {
	if fill := contrast.CellFill(cell); fill != "" {
		return cssRGB(fill)
	}
	return "rgba(0, 0, 0, 0)"
}

// The cell destination must be on the canonical occurrence of the cell whose
// logical ID it names. Merely finding the ID somewhere on the page is insufficient.
func tableCellAnchors(grid, nodes map[string]any) map[[2]int]string {
	anchors := map[[2]int]string{}
	for _, value := range asList(grid["cells"]) {
		cell := asMap(value)
		id, _ := cell["id"].(string)
		node, _ := nodes[id].(map[string]any)
		if node["type"] == "table_cell" {
			anchors[[2]int{int(number(cell["row"])), int(number(cell["column"]))}] = id
		}
	}
	return anchors
}

func checkCellAnchor(cell cellObservation, expected string, focus bool, attributes []string) []string {
	// Generated header IDs describe associations. Only a cell that is a
	// reference destination takes focus, and only by fragment navigation.
	rejectIf(cell.tabIndex.present != focus || focus && cell.tabIndex.raw != "-1", "Browser changed table cell focus")
	if expected == "" {
		rejectIf(cell.id.present, "Unexpected table cell destination")
		return attributes
	}
	expectEqual(cell.id.raw, expected, "Browser changed table cell destination")
	names := append(slices.Clone(attributes), "id")
	if focus {
		names = append(names, "tabindex")
	}
	slices.Sort(names)
	return names
}
