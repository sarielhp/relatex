package semantic

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/roles"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// layouts are the Typst layouts one root's lib/relatex holds.
type layouts struct {
	math, table string
}

var (
	layoutsMu     sync.Mutex
	layoutsByRoot = map[string]layouts{}
)

func readLayouts(root string) layouts {
	layoutsMu.Lock()
	defer layoutsMu.Unlock()
	if found, ok := layoutsByRoot[root]; ok {
		return found
	}
	directory := filepath.Join(root, "lib", "relatex")
	mathBytes, err := os.ReadFile(filepath.Join(directory, "math_layout.typ"))
	if err != nil {
		fail("%v", err)
	}
	tableBytes, err := os.ReadFile(filepath.Join(directory, "table_layout.typ"))
	if err != nil {
		fail("%v", err)
	}
	found := layouts{math: string(mathBytes), table: string(tableBytes)}
	layoutsByRoot[root] = found
	return found
}

// typst is TypstExport.
type typst struct {
	*export
	translator *mathexport.Typst
}

func (t *typst) header() string {
	layouts := readLayouts(t.root)
	return "// Generated from structured IR; printed source numbers are retained.\n" +
		"#set heading(numbering: none)\n#set math.equation(numbering: none)\n\n" + layouts.math + "\n" + layouts.table + "\n"
}

func label(id string) string { return "<" + id + ">" }

// points is Geometry.sp_to_bp(value).to_s + "pt".
func points(value any) string {
	number, ok := numberOf(value)
	if !ok {
		fail("expected a number, got %T", value)
	}
	return mathexport.RubyFloat(geometry.SPToBP(number)) + "pt"
}

func (t *typst) renderGroup(node *paperdoc.Node, children []string) string {
	kind := node.Type
	id := node.ID
	if kind == "ordered_list" || kind == "unordered_list" || kind == "description_list" {
		items := []string{}
		for _, child := range children {
			items = append(items, "["+child+"]")
		}
		function := "list(marker: []"
		if t.drawnMarkers(node) {
			function = "list(tight: true"
		}
		if kind == "ordered_list" {
			function = "enum(numbering: n => []"
		}
		return "#" + function + ", " + strings.Join(items, ", ") + ") " + label(id)
	}
	body := strings.Join(children, "\n\n")
	if kind == "framed" && strings.HasSuffix(node.Provenance.InspectionKey, "/frame") {
		// A \framebox around code (papersource/frames.go): the frame the PDF draws.
		return "#block(stroke: 0.5pt, inset: 6pt)[#set align(left);" + body + "] " + label(id)
	}
	if role, _ := roles.Lookup(kind); role.Typst == "" {
		fail("Unsupported Typst structure: %s", kind)
	}
	return "#block[\n" + body + "] " + label(id)
}

func (t *typst) block(node *paperdoc.Node, body string) string {
	kind := node.Type
	if kind == "heading" {
		return "#heading(level: " + strconv.Itoa(t.headingLevel()) + ")[" + body + "] " + label(node.ID)
	}
	if kind != "paragraph" && kind != "display_math" {
		fail("Unsupported Typst block: %s", kind)
	}
	return "#block[" + body + "] " + label(node.ID)
}

func (t *typst) styledText(span *paperdoc.Span) string {
	size := ""
	if span.Style != nil {
		size = "size: " + points(dimValue(span.Style.SizeSP, span.Style.Extra, "size_sp")) + ", "
	}
	content := "#text(" + size + quote(spokenText(span)) + ")"
	if span.LineBreak {
		// A heading set in several lines (decision 126): its space, then a visible break.
		content += "#linebreak()"
	}
	// Text-mode \underline and soul's \ul: underlined text; soul's \st: struck-out text.
	if span.Decoration != nil {
		switch *span.Decoration {
		case "underline":
			content = "#underline[" + content + "]"
		case "strike":
			content = "#strike[" + content + "]"
		}
	}
	// Text TeX set raised or lowered (script "super" or "sub").
	if span.Script != nil && (*span.Script == "super" || *span.Script == "sub") {
		content = "#" + *span.Script + "[" + content + "]"
	}
	if span.Style == nil {
		return content
	}
	if strings.HasPrefix(mustString(span.Style.Series, "series"), "b") {
		content = "#strong[" + content + "]"
	}
	shape := mustString(span.Style.Shape, "shape")
	if shape == "it" || shape == "sl" {
		content = "#emph[" + content + "]"
	}
	if shape == "sc" {
		content = "#smallcaps[" + content + "]"
	}
	return content
}

func (t *typst) reference(span *paperdoc.Span) string {
	return t.internalLink("#text("+quote(mustString(span.Text, "text"))+")", mustString(span.Target, "target"))
}

func (t *typst) internalLink(content string, id string) string {
	return "#link(" + label(id) + ")[" + content + "]"
}

func (t *typst) externalLink(content string, href string) string {
	return "#link(" + quote(href) + ")[" + content + "]"
}

func (t *typst) noteReference(span *paperdoc.Span) string {
	return "#link(" + label(mustString(span.Target, "target")) + ")[#super[#text(" + quote(mustString(span.Text, "text")) + ")]] " +
		label(mustString(span.Callsite, "callsite"))
}

func (t *typst) convert(xml string) string {
	if t.translator == nil {
		t.translator = mathexport.NewTypst()
	}
	return t.translator.Convert(xml)
}

func (t *typst) mathFormat() string                                       { return "typst" }
func (t *typst) nativeMath(*paperdoc.Node, string, string) (string, bool) { return "", false }
func (t *typst) mathSpan(span *paperdoc.Span, owner *paperdoc.Node) string {
	return t.semanticMath(span, owner)
}

func (t *typst) math(value string, display bool, id string) string {
	var rows strings.Builder
	for _, child := range t.node(id).Children {
		rows.WriteString(t.rowAnchor(t.node(child)))
	}
	if display {
		return rows.String() + "$ " + value + " $"
	}
	return rows.String() + "$" + value + "$"
}

func (t *typst) image(span *paperdoc.Span) string {
	image := "#image(" + quote(t.assetFile(span)) + ", width: " + points(dimValue(span.WidthSP, span.Extra, "width_sp")) + ", " +
		"height: " + points(dimValue(span.HeightSP, span.Extra, "height_sp")) + typstAlt(span) + ")"
	depth, has := optionalDim(span.DepthSP, span.Extra, "depth_sp")
	if number, _ := numberOf(depth); !has || number == 0 {
		return image
	}
	return "#box(baseline: " + points(depth) + ")[" + image + "]"
}

// typstAlt is an image's text alternative as Typst's alt argument, "" without one.
func typstAlt(span *paperdoc.Span) string {
	if span != nil && span.Alt != nil && strings.TrimSpace(*span.Alt) != "" {
		return ", alt: " + quote(*span.Alt)
	}
	return ""
}

// longDescription is a figure's long description (decision 110): a block after the figure's.
func (t *typst) longDescription(text string) string {
	return "#block[#emph[Description of the figure:] #text(" + quote(text) + ")]"
}

func (t *typst) fallbackImage(path, _ string) string { return "#image(" + quote(path) + ")" }

type typstTable struct {
	writer  *typst
	records *tablemodel.TableRecords
	layout  *tablemodel.Layout
}

func (t *typst) table(grid *paperdoc.Grid, span *paperdoc.Span) string {
	model, records, err := tablemodel.ReadTable(t.root, grid.Map(), fetchMap(t.rawDoc(), "nodes"))
	if err != nil {
		panic(err)
	}
	layout, err := tablemodel.NewLayout(model)
	if err != nil {
		panic(err)
	}
	sections, err := tablemodel.NewSections(layout)
	if err != nil {
		panic(err)
	}
	table := &typstTable{writer: t, records: records, layout: layout}
	id := mustString(span.ID, "id")
	first, last := "table-first-"+id, "table-last-"+id
	cells := []string{}
	for _, entry := range sections.Cells {
		cells = append(cells, table.cell(entry, first, last))
	}
	widths := []string{}
	for _, value := range layout.ColumnWidths {
		widths = append(widths, points(value))
	}
	heights := []string{}
	for _, value := range sections.Heights {
		heights = append(heights, points(value))
	}
	captions := []string{}
	for _, cell := range sections.Captions {
		captions = append(captions, "#block(width: "+points(rubynum.Sum(layout.ColumnWidths))+")[#align(center)["+t.cellAnchor(cell.ID)+t.tableCellContent(records.CellRecord(cell.ID))+"]]")
	}
	return strings.Join(captions, "\n") + "\n#l2d-table((" + strings.Join(widths, ", ") + ",), (" + strings.Join(heights, ", ") + ",), (" +
		strings.Join(cells, ", ") + ",), " + quote(first) + ", " + quote(last) + ", repeat-head: " + boolText(sections.RepeatHead) +
		", repeat-foot: " + boolText(sections.RepeatFoot) + ") " + label(id)
}

func (t *typst) cellAnchor(id string) string {
	if node := t.doc.Nodes[id]; node != nil && node.Type == "table_cell" {
		return "#metadata(none) " + label(id) + " "
	}
	return ""
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func (t *typstTable) cell(entry tablemodel.SectionCell, first, last string) string {
	before, after := "", ""
	if entry.First {
		before = "#metadata(none) " + label(first)
	}
	if entry.Last {
		after = "#metadata(none) " + label(last)
	}
	before += t.writer.cellAnchor(entry.Cell.ID)
	main := t.variant(entry.Cell, before, after)
	alternate := "none"
	if entry.Alternate != nil {
		alternate = "(" + t.variant(entry.Alternate, "", "") + ")"
	}
	cell := t.records.RecordCell(entry.Cell.ID)
	return "(x: " + toS(cell.Column) + ", y: " + toS(int64(entry.Row)) + ", colspan: " + toS(cell.Colspan) +
		", rowspan: " + toS(cell.Rowspan) + ", section: " + quote(entry.Section) + ", alternate: " + alternate + ", " + main + ")"
}

// ruleStyleFields are the extra fields of a dashed, dotted or double rule's tuple (table_layout.typ
// draws them): its style, the dash and gap of dashes, the line and gap of a double rule.
func ruleStyleFields(look tablemodel.RuleLook) string {
	if look.Style == "" {
		return ""
	}
	fields := ", style: " + quote(look.Style)
	var fieldsSb284 strings.Builder
	for _, field := range []struct {
		name    string
		value   any
		present bool
	}{{"dash", look.DashSP, look.HasDashSP}, {"gap", look.GapSP, look.HasGapSP}, {"line", look.LineSP, look.HasLineSP}} {
		if field.present {
			fieldsSb284.WriteString(", " + field.name + ": " + points(field.value))
		}
	}
	fields += fieldsSb284.String()
	return fields
}

var typstVertical = map[string]string{"top": "top", "middle": "horizon", "bottom": "bottom"}

func (t *typstTable) variant(placed *tablemodel.Cell, before, after string) string {
	cell := t.records.CellRecord(placed.ID)
	horizontal := tablemodel.HorizontalAlignment(t.records.RecordCell(placed.ID))
	verticalName := "top"
	if value, ok := cell["vertical_align"]; ok {
		verticalName = toS(value)
	}
	vertical, ok := typstVertical[verticalName]
	if !ok {
		failLookup(quote(verticalName))
	}
	rules := []string{}
	for _, rule := range t.layout.RulesFor(placed) {
		rules = append(rules, "(axis: "+quote(rule.Axis)+", side: "+quote(rule.Side)+
			", start: "+toS(rule.Start)+", end: "+toS(rule.End)+
			", thickness: "+points(rule.ThicknessSP)+", offset: "+points(rule.OffsetSP)+ruleStyleFields(rule.Look)+")")
	}
	tuple := "()"
	if len(rules) > 0 {
		tuple = "(" + strings.Join(rules, ", ") + ",)"
	}
	body := t.writer.tableCellContent(cell)
	if wrap, ok := cell["wrap"]; ok && !truthy(wrap) {
		body = "#box[" + body + "]"
	}
	padding := any(int64(0))
	if value, ok := cell["padding_sp"]; ok {
		padding = value
	}
	return "align: " + horizontal + " + " + vertical + ", padding: " + points(padding) + ", " +
		"body: [" + before + body + after + "], rules: " + tuple
}

// symbol: the open square, or an author's QED mark as drawn (decision 176): its glyphs or its image.
func (t *typst) symbol(span *paperdoc.Span) string {
	name := ""
	if span.Name != nil {
		name = *span.Name
	}
	switch {
	case name == "qed_open_square":
		return `#text("□")`
	case name != "qed":
		fail("Unsupported Typst symbol")
	}
	if span.Image != nil {
		return t.image(span.Image)
	}
	if span.Text != nil {
		return "#text(" + quote(*span.Text) + ")"
	}
	return `#text("□")`
}

func (t *typst) rule(span *paperdoc.Span) string {
	fill := "black"
	if span.Color != nil {
		fill = "rgb(" + quote(*span.Color) + ")"
	}
	heightVal := dimValue(span.HeightSP, span.Extra, "height_sp")
	depthVal := dimValue(span.DepthSP, span.Extra, "depth_sp")
	widthVal := dimValue(span.WidthSP, span.Extra, "width_sp")
	height := points(rubynum.Add(heightVal, depthVal))
	box := "#box(width: " + points(widthVal) + ", height: " + height + ", baseline: " + points(depthVal) +
		", fill: " + fill + ")"
	if span.MarginLeftSP == nil && span.Extra["margin_left_sp"] == nil {
		return box
	}
	return "#h(" + points(dimValue(span.MarginLeftSP, span.Extra, "margin_left_sp")) + ")" + box +
		"#h(" + points(dimValue(span.MarginRightSP, span.Extra, "margin_right_sp")) + ")"
}

func (t *typst) pageTotal(node *paperdoc.Node) string {
	value := "#text(" + quote(toS(mustInt(node.Count, "count"))) + ")"
	if rendered, ok := renderedContent(node, t.renderSpan); ok {
		value = rendered
	}
	return "#text(" + quote("Source PDF: ") + ") " + value + " #text(" + quote(" pages.") + ") " + label(node.ID)
}

func (t *typst) rowAnchor(node *paperdoc.Node) string { return "#box[] " + label(node.ID) }

// drawnMarkers: every item of the list has a marker a beamer theme draws (decision 127), which its
// text does not print: Typst's own list marker shows it.
func (t *typst) drawnMarkers(node *paperdoc.Node) bool {
	for _, child := range node.Children {
		item := t.doc.Nodes[child]
		if item == nil || item.Marker == nil {
			return false
		}
	}
	return len(node.Children) > 0
}
