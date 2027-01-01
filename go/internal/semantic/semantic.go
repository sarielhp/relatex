// Package semantic is the Go port of SemanticExport with its two writers, MarkdownExport
// (with MarkdownAuthorMath) and TypstExport: the paper document as Markdown or Typst, each
// formula as the writer's math (or native MathML in Markdown), images materialized beside
// the text.
package semantic

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// writer is what a format writes its own way.
type writer interface {
	header() string
	renderGroup(node *paperdoc.Node, children []string) string
	code(node *paperdoc.Node, text string) string
	codeLines(lines []string) []string
	block(node *paperdoc.Node, body string) string
	styledText(span *paperdoc.Span) string
	reference(span *paperdoc.Span) string
	internalLink(content string, id string) string
	externalLink(content string, href string) string
	noteReference(span *paperdoc.Span) string
	convert(xml string) string
	mathFormat() string
	nativeMath(node *paperdoc.Node, id string, failure string) (string, bool)
	math(value string, display bool, id string) string
	image(span *paperdoc.Span) string
	longDescription(text string) string
	fallbackImage(path, id string) string
	table(grid *paperdoc.Grid, span *paperdoc.Span) string
	symbol(span *paperdoc.Span) string
	rule(span *paperdoc.Span) string
	pageTotal(node *paperdoc.Node) string
	rowAnchor(node *paperdoc.Node) string
	mathSpan(span *paperdoc.Span, owner *paperdoc.Node) string
}

// export is SemanticExport.
type export struct {
	doc           *paperdoc.Document
	raw           map[string]any
	directory     string
	root          string
	allowFallback string
	borrowed      Borrowed
	frontLinks    []any
	// imageFallback renders formulas as images (allow_fallback image), created on first use.
	imageFallback func(id string) (map[string]any, error)
	losses        []any
	// representations are Ruby's hash in its insertion order, each entry in Ruby's key order.
	representations ojson.Object
	format          string
	w               writer
	// tableHTML renders a table grid span as the page does, created on first use.
	tableHTML func(span *paperdoc.Span) string
	// names is the figures of this output, in reading order (decision 068).
	names *figures.Names
	// targets are the node ids references name, collected once per export.
	targets map[string]bool
	// sections are how many sections hold what is rendered now: the level of a heading.
	sections int
}

// headingLevel is the level of a heading: 2 for the highest, as on the web page, where the paper's title has the first.
func (e *export) headingLevel() int {
	return min(max(e.sections, 1)+1, 6)
}

// Borrowed are the renderings a semantic export takes from other outputs; the orchestration
// supplies them, since an output imports no other output (decision 102). Each is created on
// first use.
type Borrowed struct {
	// MathImages renders formulas as image files in the directory, for allow_fallback image:
	// the browser's fallback capture, one record per formula.
	MathImages func(document map[string]any, directory string) func(id string) (map[string]any, error)
	// TableHTML renders a table grid span as the page's HTML table, which the Markdown carries
	// as raw HTML. file writes an image's file into the export's folder and returns its name there.
	TableHTML func(document map[string]any, file func(span *paperdoc.Span) string) func(span map[string]any) string
	// TableHTMLSpan is TableHTML for typed paperdoc callers.
	TableHTMLSpan func(doc *paperdoc.Document, file func(span *paperdoc.Span) string) func(span *paperdoc.Span) string
}

// Render is MarkdownExport/TypstExport.new(document, directory:, allow_fallback:).render with
// the writer's losses and math representations (in Ruby's order).
func Render(format string, document map[string]any, directory, root, allowFallback string, borrowed Borrowed) (string, []any, ojson.Object) {
	return renderDocument(format, paperdoc.FromMap(document), document, directory, root, allowFallback, borrowed)
}

// RenderDocument is Render on a typed paper document.
func RenderDocument(format string, doc *paperdoc.Document, directory, root, allowFallback string, borrowed Borrowed) (string, []any, ojson.Object) {
	return renderDocument(format, doc, doc.Map(), directory, root, allowFallback, borrowed)
}

func renderDocument(format string, doc *paperdoc.Document, raw map[string]any, directory, root, allowFallback string, borrowed Borrowed) (string, []any, ojson.Object) {
	paperdoc.Validate(raw, root)
	if allowFallback != "" && allowFallback != "image" {
		stagefail.Fail("Unknown fallback mode")
	}
	front, _ := doc.FrontmatterRecord()
	frontLinks, _ := front["links"].([]any)
	e := &export{doc: doc, raw: raw, directory: directory, root: root, allowFallback: allowFallback, frontLinks: frontLinks,
		losses: []any{}, representations: ojson.Object{}, format: format, borrowed: borrowed}
	switch format {
	case "markdown":
		e.w = &markdown{export: e}
	case "typst":
		e.w = &typst{export: e}
	default:
		stagefail.Fail("Unknown export format")
	}
	text := e.render()
	if format == "markdown" {
		text = closeInlineMath(text)
	}
	return text, e.losses, e.representations
}

func (e *export) rawDoc() map[string]any {
	if e.raw == nil && e.doc != nil {
		e.raw = e.doc.Map()
	}
	return e.raw
}

func (e *export) node(id string) *paperdoc.Node {
	if e.doc != nil {
		if node := e.doc.Nodes[id]; node != nil {
			return node
		}
	}
	failLookup(quote(id))
	return nil
}

func (e *export) render() string {
	main := e.renderNode(e.doc.Root, 0)
	notes := []string{}
	for _, id := range e.doc.NoteOrder {
		notes = append(notes, e.renderNode(id, 0))
	}
	return e.w.header() + main + "\n\n" + strings.Join(notes, "\n\n") + "\n"
}

func (e *export) renderNode(id string, depth int) string {
	if depth > 64 {
		stagefail.Fail("Export structure depth limit exceeded")
	}
	node := e.node(id)
	if node.Type == "document_page_total" {
		return e.w.pageTotal(node)
	}
	if node.Content != nil {
		return e.renderBlock(node)
	}
	switch node.Type {
	case "math":
		return ""
	case "math_row":
		return e.w.rowAnchor(node)
	}
	if node.Type == "code" {
		if text, ok := e.codeText(node); ok {
			return e.lineAnchors(node) + e.w.code(node, text)
		}
	}
	if node.Type == "section" {
		e.sections++
		defer func() { e.sections-- }()
	}
	children := []string{}
	for _, child := range node.Children {
		children = append(children, e.renderNode(child, depth+1))
	}
	if node.Type == "code" {
		children = e.w.codeLines(children)
	}
	if node.Type == "note" {
		labels := ""
		var labelsSb175 strings.Builder
		for _, row := range node.Labels {
			text := row.Text
			labelsSb175.WriteString(e.w.styledText(&paperdoc.Span{Type: "text", Text: &text, Style: row.Style}))
		}
		labels += labelsSb175.String()
		backlinks := []string{}
		for _, row := range node.Callsites {
			backlinks = append(backlinks, e.w.internalLink("↩", row.ID))
		}
		children = append(append([]string{labels}, children...), strings.Join(backlinks, " "))
	}
	return e.w.renderGroup(node, children)
}

func (e *export) renderBlock(node *paperdoc.Node) string {
	body := e.renderContent(node.Content, node)
	var rows strings.Builder
	for _, id := range node.Children {
		if child := e.node(id); child.Type == "math_row" {
			rows.WriteString(e.w.rowAnchor(child))
		}
	}
	return e.w.block(node, body) + rows.String() + e.longDescriptions(node)
}

// renderContent renders a block's or table cell's spans in order; Markdown considers the
// spans beside a styled run when it decides how to write it.
func (e *export) renderContent(spans []*paperdoc.Span, owner *paperdoc.Node) string {
	if m, markdown := e.w.(*markdown); markdown {
		return m.blockContent(spans, owner)
	}
	var body strings.Builder
	for _, span := range spans {
		body.WriteString(e.renderSpan(span, owner))
	}
	return body.String()
}

// longDescriptions are the long descriptions of the images node holds (decision 110), each as
// text of its own after the block.
func (e *export) longDescriptions(node *paperdoc.Node) string {
	var out strings.Builder
	for _, span := range node.Content {
		if span.Type == "image" && span.LongDescription != nil && strings.TrimSpace(*span.LongDescription) != "" {
			out.WriteString("\n\n" + e.w.longDescription(*span.LongDescription))
		}
	}
	return out.String()
}

func (e *export) renderSpan(span *paperdoc.Span, owner *paperdoc.Node) string {
	value := e.renderInline(span, owner)
	if span.ExternalLink != nil && (span.Type == "math" || span.Type == "image") {
		value = e.w.externalLink(value, e.externalHref(span))
	}
	// A formula set wholly inside a \hyperref text is part of that link.
	if span.LinkTarget != nil && span.Type == "math" {
		value = e.w.internalLink(value, *span.LinkTarget)
	}
	if span.CitationLink == nil {
		return value
	}
	graph := e.doc.Citations
	if graph == nil {
		failLookup("citations")
	}
	row := findID(fetchList(graph, "links"), *span.CitationLink)
	entry := findID(fetchList(graph, "entries"), fetch(row, "entry"))
	return e.w.internalLink(value, toS(fetchList(entry, "blocks")[0]))
}

func (e *export) externalHref(span *paperdoc.Span) string {
	return asString(paperdoc.ExternalHrefDoc(e.doc, span))
}

func findID(rows []any, id any) map[string]any {
	for _, row := range rows {
		item, ok := row.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", row)
		}
		if canonjson.Equal(fetch(item, "id"), id) {
			return item
		}
	}
	panic(errors.New("undefined method 'fetch' for nil"))
}

func (e *export) renderInline(span *paperdoc.Span, owner *paperdoc.Node) string {
	switch span.Type {
	case "reference":
		return e.w.reference(span)
	case "note_reference":
		return e.w.noteReference(span)
	case "math":
		return e.w.mathSpan(span, owner)
	case "image":
		return e.w.image(span)
	case "table_grid":
		return e.w.table(span.Grid, span)
	case "symbol":
		return e.w.symbol(span)
	case "rule":
		if isBibDashRule(span, owner) {
			return "———"
		}
		return e.w.rule(span)
	case "text":
		return e.linkedText(span, owner)
	default:
		stagefail.Fail("Unsupported export inline node: %s", span.Type)
	}
	return ""
}

func (e *export) linkedText(span *paperdoc.Span, owner *paperdoc.Node) string {
	if _, markdown := e.w.(*markdown); markdown && span.LineBreak {
		if hard := hardBreak(span, owner); hard != "" {
			return hard
		}
	}
	if span.ExternalLink != nil {
		return e.w.externalLink(e.w.styledText(span), e.externalHref(span))
	}
	position := slices.Index(owner.Content, span)
	links := []map[string]any{}
	for _, value := range e.frontLinks {
		row, isMap := value.(map[string]any)
		if !isMap {
			stagefail.Fail("expected an object, got %T", value)
		}
		if canonjson.Equal(row["block"], owner.ID) && position >= 0 && canonjson.Equal(row["span"], int64(position)) {
			links = append(links, row)
		}
	}
	if len(links) == 0 {
		return e.w.styledText(span)
	}
	sort.SliceStable(links, func(a, b int) bool { return fetchInt(links[a], "start") < fetchInt(links[b], "start") })
	text := []rune(mustString(span.Text, "text"))
	cursor := 0
	var content strings.Builder
	for _, link := range links {
		start := int(fetchInt(link, "start"))
		if start < cursor {
			stagefail.Fail("Overlapping external links")
		}
		before := runeSlice(text, cursor, start)
		content.WriteString(e.w.styledText(spanWithText(span, before)))
		linkText := fetchString(link, "text")
		cursor = start + len([]rune(linkText))
		content.WriteString(e.w.externalLink(e.w.styledText(spanWithText(span, linkText)), fetchString(link, "href")))
	}
	rest := runeSlice(text, cursor, len(text))
	return content.String() + e.w.styledText(spanWithText(span, rest))
}

// blockMarker opens a Markdown block where it starts a source line (a list, a heading, a setext
// underline, a fence, a table pipe). Its first capture group spans the character a backslash protects.
var blockMarker = regexp.MustCompile(`\A(?:(#{1,6})(?:[ \t\n\v\f\r]|$)|(-{3,})(?:[ \t\n\v\f\r]|$)|\d{1,9}([.)])(?:[ \t\n\v\f\r]|$)|([-+])(?:[ \t\n\v\f\r]|$)|(=+)(?:[ \t\n\v\f\r]|$)|(\|)|(~{3,}))`)

func blockMarkerOffset(line string) int {
	match := blockMarker.FindStringSubmatchIndex(line)
	if match == nil {
		return -1
	}
	for group := 1; group <= 7; group++ {
		if match[2*group] >= 0 {
			return match[2*group]
		}
	}
	return -1
}

// escapeBlockStart protects a paragraph's opening marker from opening a block of its own.
func escapeBlockStart(text string) string {
	trimmed := strings.TrimLeft(text, " \t\n")
	at := blockMarkerOffset(trimmed)
	if at < 0 {
		return text
	}
	at += len(text) - len(trimmed)
	return text[:at] + `\` + text[at:]
}

// hardBreak ends a line of a paragraph where TeX ended it (a tabbing's rows), "" where no break is written: nothing
// visible follows (a last backslash would print), or the span is not among its owner's own (a table cell's, which
// stays on its line). A next line that would open a block is broken on the same source line.
func hardBreak(span *paperdoc.Span, owner *paperdoc.Node) string {
	at := slices.Index(owner.Content, span)
	if owner.Type != "paragraph" || at < 0 {
		return ""
	}
	for _, next := range owner.Content[at+1:] {
		if next.Type != "text" {
			return "\\\n"
		}
		if next.LineBreak || next.Text == nil || strings.TrimSpace(*next.Text) == "" {
			continue
		}
		if blockMarker.MatchString(strings.TrimLeft(*next.Text, " \t\n")) {
			return "<br> "
		}
		return "\\\n"
	}
	return ""
}

func spanWithText(span *paperdoc.Span, text string) *paperdoc.Span {
	clone := *span
	clone.Text = &text
	return &clone
}

func runeSlice(text []rune, from, to int) string {
	from, to = min(from, len(text)), min(to, len(text))
	if to < from {
		return ""
	}
	return string(text[from:to])
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// semanticMath is SemanticExport#math_span: the formula in the writer's math, else its
// native projection, else (with allow_fallback image) a browser rendering, else a Failure.
func (e *export) semanticMath(span *paperdoc.Span, owner *paperdoc.Node) (result string) {
	id := mustString(span.Node, "node")
	node := e.node(id)
	mathml := mustString(node.MathML, "mathml")
	value, failure := convertMath(e.w, mathml)
	if failure == "" {
		e.representations = e.representations.Set(id, ojson.Object{{"kind", "normalized_export_math"}, {"format", e.w.mathFormat()},
			{"source_mathml_sha256", digest(mathml)}})
		return e.w.math(value, owner.Type == "display_math", id)
	}
	if native, ok := e.w.nativeMath(node, id, failure); ok {
		return native
	}
	if e.allowFallback != "image" {
		stagefail.Fail("%s: %s", id, failure)
	}
	if e.imageFallback == nil {
		e.imageFallback = e.borrowed.MathImages(e.rawDoc(), e.directory)
	}
	fallback, err := e.imageFallback(id)
	if argument, ok := errors.AsType[stagefail.ReturnedArgumentError](err); ok {
		panic(argument.ArgumentError)
	}
	if err != nil {
		panic(err)
	}
	e.losses = append(e.losses, map[string]any{"node": id, "original": "structured MathML", "replacement": fallback["path"],
		"reason": failure, "properties": []any{"editability", "structured_math"}, "evidence_asset": fallback})
	return e.w.fallbackImage(fetchString(fallback, "path"), id)
}

// convertMath is the writer's conversion, or the message of the Failure it raises.
func convertMath(w writer, mathml string) (value, failure string) {
	defer rescueFailure(&failure)
	return w.convert(mathml), ""
}

func rescueFailure(failure *string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	caught, ok := recovered.(stagefail.Failure)
	if !ok || caught.Lookup {
		panic(recovered)
	}
	*failure = caught.Message
}

// withoutProjection is native_math_projection's rescue: a Failure means no native MathML.
func withoutProjection(result *string, ok *bool) {
	recovered := recover()
	if recovered == nil {
		return
	}
	if caught, isFailure := recovered.(stagefail.Failure); isFailure && !caught.Lookup {
		*result, *ok = "", false
		return
	}
	panic(recovered)
}

func (e *export) assetFile(span *paperdoc.Span) string {
	assetName := mustString(span.Asset, "asset")
	figure, ok := e.doc.LookupAsset(assetName)
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + quote(assetName), Lookup: true})
	}
	item := figure.RepresentationFor(e.format, span.Placement)
	extension, known := mediamodel.Extensions[item.MIMEType]
	if !known {
		stagefail.Fail("key not found: %s", quote(item.MIMEType))
	}
	names := e.figureNames()
	name := names.Claim(item.SHA256, names.StemOf(assetName, mustOptionalString(span.Source))+"."+extension)
	return figure.Materialize(e.directory, e.format, span.Placement, name)
}

func mustOptionalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// figureNames is the figures of this output, in the document's reading order (decision 068).
func (e *export) figureNames() *figures.Names {
	if e.names == nil {
		e.names = figures.Stems(e.root, e.rawDoc())
	}
	return e.names
}

func (e *export) tableCellContent(cell map[string]any) string {
	typed := paperdoc.CellFromMap(cell)
	owner := &paperdoc.Node{Type: "table_cell", Content: typed.Content}
	return e.renderContent(typed.Content, owner)
}

// tableGridHTML is the page's HTML table of a table grid span.
func (e *export) tableGridHTML(span *paperdoc.Span) string {
	if e.tableHTML == nil {
		if e.borrowed.TableHTMLSpan != nil {
			e.tableHTML = e.borrowed.TableHTMLSpan(e.doc, e.assetFile)
		} else {
			fn := e.borrowed.TableHTML(e.rawDoc(), e.assetFile)
			e.tableHTML = func(s *paperdoc.Span) string { return fn(s.Map()) }
		}
	}
	return e.tableHTML(span)
}

func fail(format string, args ...any) { stagefail.Fail(format, args...) }
func failLookup(key string)           { panic(stagefail.Failure{Message: "key not found: " + key, Lookup: true}) }
func strip(text string) string        { return strings.Trim(text, " \t\n\v\f\r\x00") }

// withoutBlankLines removes whitespace-only lines while preserving surrounding newlines.
func withoutBlankLines(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= 2 {
		return text
	}
	kept := make([]string, 0, len(lines))
	kept = append(kept, lines[0])
	for _, line := range lines[1 : len(lines)-1] {
		if strings.Trim(line, " \t") != "" {
			kept = append(kept, line)
		}
	}
	kept = append(kept, lines[len(lines)-1])
	return strings.Join(kept, "\n")
}

func equalValues(left, right any) bool   { return canonjson.Equal(left, right) }
func numberOf(value any) (float64, bool) { return canonjson.AsNumber(value) }
func fetch(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return value
}
func fetchString(m map[string]any, key string) string { return asString(fetch(m, key)) }
func fetchInt(m map[string]any, key string) int64 {
	number, ok := fetch(m, key).(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", m[key])
	}
	return number
}
func fetchList(m map[string]any, key string) []any {
	list, ok := fetch(m, key).([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", m[key])
	}
	return list
}
func fetchMap(m map[string]any, key string) map[string]any {
	obj, ok := fetch(m, key).(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", m[key])
	}
	return obj
}
func asString(value any) string {
	text, ok := value.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", value)
	}
	return text
}

func mustString(value *string, key string) string {
	if value == nil {
		stagefail.LookupFail(key)
	}
	return *value
}

func mustInt(value *int64, key string) int64 {
	if value == nil {
		stagefail.LookupFail(key)
	}
	return *value
}

func dimValue(value *int64, extra map[string]any, key string) any {
	if value != nil {
		return *value
	}
	return fetch(extra, key)
}

func optionalDim(value *int64, extra map[string]any, key string) (any, bool) {
	if value != nil {
		return *value, true
	}
	v, ok := extra[key]
	return v, ok
}

func toS(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	}
	return mathexport.RubyValue(value)
}

func quote(value string) string { return mathexport.Quote(value) }

var spaceCharacters = " \t\n\v\f\r\u2009"

var bibDashLabel = regexp.MustCompile(`\A\s*(?:\[[^\]\s]{1,16}\]|\([^)\s]{1,16}\)|[0-9]{1,4}\.)\s*\z`)

// isBibDashRule reports whether span is a bibliography entry's leading horizontal same-author rule.
func isBibDashRule(span *paperdoc.Span, owner *paperdoc.Node) bool {
	if owner == nil || owner.Type != "paragraph" || span == nil || span.Type != "rule" {
		return false
	}
	if span.MarginLeftSP != nil || span.MarginRightSP != nil || span.Extra["margin_left_sp"] != nil {
		return false
	}
	w, h, d := ruleInt(span.WidthSP, span.Extra, "width_sp"), ruleInt(span.HeightSP, span.Extra, "height_sp"), ruleInt(span.DepthSP, span.Extra, "depth_sp")
	if w <= 0 || h+d <= 0 || w <= h+d {
		return false
	}
	if !slices.ContainsFunc(owner.Content, func(s *paperdoc.Span) bool { return s != nil && s.BibliographyEntry != nil && *s.BibliographyEntry > 0 }) {
		return false
	}
	i := 0
	if len(owner.Content) > 0 && owner.Content[0] != nil && owner.Content[0].Type == "text" && owner.Content[0].Text != nil &&
		bibDashLabel.MatchString(*owner.Content[0].Text) {
		i = 1
	}
	for i < len(owner.Content) && owner.Content[i] != nil && owner.Content[i].Type == "text" && owner.Content[i].Text != nil &&
		strings.TrimSpace(*owner.Content[i].Text) == "" {
		i++
	}
	return i < len(owner.Content) && owner.Content[i] == span
}

func ruleInt(val *int64, extra map[string]any, key string) int64 {
	if val != nil {
		return *val
	}
	if v, ok := extra[key].(int64); ok {
		return v
	}
	return 0
}

func truthy(value any) bool { return value != nil && value != false }

func contains(list []string, value string) bool { return slices.Contains(list, value) }
