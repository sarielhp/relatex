// Package htmlkit is the HTML the text outputs share (an output library, decision 102): the
// escaping, the stylesheet pieces and the painted-rule box that both the page (html) and the
// Markdown (raw HTML inside it) write. It reads the document model only.
package htmlkit

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// LinkCSS is PaperTableHTML::LINK_CSS.
const LinkCSS = `table[data-schema="table-2"] a{color:inherit}`

var escaper = strings.NewReplacer("'", "&#39;", "&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;")

var cssStringEscaper = strings.NewReplacer("\\", "\\\\", `"`, `\"`, "\n", " ", "\r", " ", "<", `\3c `, ">", `\3e `)

// EscapeCSSString escapes a value placed inside a double-quoted CSS string within a <style> element.
func EscapeCSSString(text string) string { return cssStringEscaper.Replace(text) }

func escapeFontURLPath(name string) string {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return cssStringEscaper.Replace(strings.Join(parts, "/"))
}

// fontFormats is SourceFonts::FORMATS.
var fontFormats = map[string]string{"truetype": "truetype", "opentype": "opentype"}

// Escape is CGI.escapeHTML.
func Escape(text string) string { return escaper.Replace(text) }

// FontItemsOf are the document's font records (fonts.items), none when it has no fonts.
func FontItemsOf(doc *paperdoc.Document) []map[string]any {
	if doc == nil {
		return nil
	}
	fonts, ok := doc.Extra["fonts"].(map[string]any)
	if !ok {
		return nil
	}
	items, _ := fonts["items"].([]any)
	result := []map[string]any{}
	for _, item := range items {
		m, isMap := item.(map[string]any)
		if !isMap {
			stagefail.Fail("expected an object, got %T", item)
		}
		result = append(result, m)
	}
	return result
}

func docFonts(document map[string]any) *paperdoc.Document {
	if document == nil {
		return nil
	}
	return &paperdoc.Document{Extra: map[string]any{"fonts": document["fonts"]}}
}

func docLanguage(document map[string]any) *paperdoc.Document {
	if document == nil {
		return nil
	}
	lang, _ := document["language"].(map[string]any)
	return &paperdoc.Document{Language: lang}
}

func docAssets(document map[string]any) *paperdoc.Document {
	if document == nil {
		return nil
	}
	assets, _ := document["assets"].(map[string]any)
	if assets == nil {
		return &paperdoc.Document{}
	}
	return &paperdoc.Document{Assets: &mediamodel.Inventory{Raw: assets}}
}

// FontItems are the document's font records (fonts.items), none when it has no fonts.
func FontItems(document map[string]any) []map[string]any {
	return FontItemsOf(docFonts(document))
}

// SourceFontsCSSOf is SourceFonts.css: a @font-face per linked font family, its file in fonts/.
func SourceFontsCSSOf(doc *paperdoc.Document) string {
	var builder strings.Builder
	seen := map[any]bool{}
	for _, font := range FontItemsOf(doc) {
		rawFile, linked := font["file"]
		if !linked || rawFile == nil || rawFile == false {
			continue
		}
		family, hasFamily := font["css_family"]
		if !hasFamily {
			stagefail.LookupFail("css_family")
		}
		if seen[family] {
			continue
		}
		seen[family] = true
		file, isMap := rawFile.(map[string]any)
		if !isMap {
			stagefail.Fail("expected an object, got %T", rawFile)
		}
		rawFormat, hasFormat := file["format"]
		if !hasFormat {
			stagefail.LookupFail("format")
		}
		formatStr, isStr := rawFormat.(string)
		if !isStr {
			stagefail.Fail("expected a string, got %T", rawFormat)
		}
		format, ok := fontFormats[formatStr]
		if !ok {
			panic(stagefail.Failure{Message: "key not found: " + inspect(formatStr), Lookup: true})
		}
		fileName, hasName := file["name"]
		if !hasName {
			stagefail.LookupFail("name")
		}
		builder.WriteString("@font-face{font-family:\"" + EscapeCSSString(ojson.ToS(family)) + "\";src:url(\"fonts/" + escapeFontURLPath(ojson.ToS(fileName)) +
			"\") format(\"" + format + "\");font-display:swap;}")
	}
	return builder.String()
}

// SourceFontsCSS is SourceFontsCSSOf on a raw document map.
func SourceFontsCSS(document map[string]any) string {
	return SourceFontsCSSOf(docFonts(document))
}

// RuleCSSSpan is PaperHTML.rule_css: a painted rule is a filled box of its TeX size standing on
// the baseline at its depth.
func RuleCSSSpan(span *paperdoc.Span) string {
	color := "currentColor"
	if span.Color != nil {
		color = *span.Color
	}
	width := dimOrExtra(span.WidthSP, span.Extra, "width_sp")
	height := dimOrExtra(span.HeightSP, span.Extra, "height_sp")
	depth := dimOrExtra(span.DepthSP, span.Extra, "depth_sp")
	css := "display:inline-block;width:" + Pixels(width) + "px;" +
		"height:" + Pixels(add(height, depth)) + "px;" +
		"vertical-align:" + Pixels(mul(depth, int64(-1))) + "px;background:" + color
	if span.MarginLeftSP == nil && span.Extra["margin_left_sp"] == nil {
		return css
	}
	left := dimOrExtra(span.MarginLeftSP, span.Extra, "margin_left_sp")
	right := dimOrExtra(span.MarginRightSP, span.Extra, "margin_right_sp")
	return css + ";margin:0 " + Pixels(right) + "px 0 " + Pixels(left) + "px"
}

func dimOrExtra(value *int64, extra map[string]any, key string) any {
	if value != nil {
		return *value
	}
	field, ok := extra[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return field
}

// RuleCSS is RuleCSSSpan on a raw span map.
func RuleCSS(span map[string]any) string { return RuleCSSSpan(paperdoc.SpanFromMap(span)) }

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func failLookup(key string) {
	stagefail.LookupFail(key)
}

func subtreeNodes(root *paperdoc.Node, raw map[string]any) map[string]*paperdoc.Node {
	result := map[string]*paperdoc.Node{}
	if root == nil || len(raw) == 0 {
		return result
	}
	if root.ID != "" {
		result[root.ID] = root
	}
	visitSubtreeNode(root, raw, result)
	return result
}

func visitSubtreeNode(node *paperdoc.Node, raw map[string]any, result map[string]*paperdoc.Node) {
	for _, childID := range node.Children {
		addSubtreeID(childID, raw, result)
	}
	visitSubtreeSpans(node.Content, raw, result)
}

func addSubtreeID(id string, raw map[string]any, result map[string]*paperdoc.Node) {
	if id == "" || result[id] != nil {
		return
	}
	m, ok := raw[id].(map[string]any)
	if !ok {
		return
	}
	child := paperdoc.NodeFromMap(m)
	result[id] = child
	visitSubtreeNode(child, raw, result)
}

func visitSubtreeSpans(spans []*paperdoc.Span, raw map[string]any, result map[string]*paperdoc.Node) {
	for _, span := range spans {
		if span == nil {
			continue
		}
		if span.Node != nil {
			addSubtreeID(*span.Node, raw, result)
		}
		if span.Grid == nil {
			continue
		}
		for _, cell := range span.Grid.Cells {
			for _, id := range cellNodeIDs(cell) {
				addSubtreeID(id, raw, result)
			}
		}
	}
}

func cellNodeIDs(cell *paperdoc.Cell) []string {
	if cell == nil {
		return nil
	}
	ids := append([]string{}, cell.Children...)
	blocks, _ := cell.Extra["blocks"].([]any)
	for _, raw := range blocks {
		if id, ok := raw.(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// BibliographyRun is BibliographyRunOf on a raw document map.
func BibliographyRun(document map[string]any) (parent string, first, last int, ok bool) {
	return BibliographyRunOf(paperdoc.FromMap(document))
}

// BibliographyID is BibliographyIDOf on a raw document map.
func BibliographyID(document map[string]any) string {
	return BibliographyIDOf(paperdoc.FromMap(document))
}

// BibliographySection is BibliographySectionOf on a raw document map.
func BibliographySection(document map[string]any) string {
	return BibliographySectionOf(paperdoc.FromMap(document))
}

// Undescribed is UndescribedSpan on a raw span map.
func Undescribed(span map[string]any) bool { return UndescribedSpan(paperdoc.SpanFromMap(span)) }

// ImageAlt is ImageAltSpan on a raw span map.
func ImageAlt(span map[string]any, captionLabel string) string {
	return ImageAltSpan(paperdoc.SpanFromMap(span), captionLabel)
}

// CaptionLabel is CaptionLabelNode on raw caption and nodes maps.
func CaptionLabel(caption map[string]any, nodes map[string]any) string {
	if caption == nil {
		return ""
	}
	typed := paperdoc.NodeFromMap(caption)
	return CaptionLabelNode(typed, subtreeNodes(typed, nodes))
}

// CaptionTags is CaptionTagsNode on raw float and nodes maps.
func CaptionTags(float map[string]any, nodes map[string]any) map[string]string {
	typed := paperdoc.NodeFromMap(float)
	return CaptionTagsNode(typed, subtreeNodes(typed, nodes))
}

// LongDescription is LongDescriptionSpan on a raw span map.
func LongDescription(span map[string]any) (string, bool) {
	return LongDescriptionSpan(paperdoc.SpanFromMap(span))
}

// DescriptionID is DescriptionIDSpan on a raw span map.
func DescriptionID(span map[string]any) string { return DescriptionIDSpan(paperdoc.SpanFromMap(span)) }

// DetailsID is DetailsIDSpan on a raw span map.
func DetailsID(span map[string]any) string { return DetailsIDSpan(paperdoc.SpanFromMap(span)) }

// LongDescriptionHTML is LongDescriptionHTMLSpan on raw document and span maps.
func LongDescriptionHTML(document, span map[string]any, long string) string {
	return LongDescriptionHTMLSpan(docLanguage(document), paperdoc.SpanFromMap(span), long, 1, 1)
}

// ImageSource is ImageSourceSpan on raw document and span maps.
func ImageSource(root string, document, span map[string]any) string {
	displayed, _ := figures.Plan(root, document)
	return FigurePath(displayed, document, span)
}

// FigurePath is FigurePathSpan on raw document and span maps.
func FigurePath(displayed map[string]string, document, span map[string]any) string {
	return FigurePathSpan(displayed, docAssets(document), paperdoc.SpanFromMap(span))
}

// FontFamily is FontFamilyStyle on raw document and style maps.
func FontFamily(document, style map[string]any) string {
	return FontFamilyStyle(docFonts(document), paperdoc.StyleFromMap(style))
}

// DocumentLanguage is DocumentLanguageOf on a raw document map.
func DocumentLanguage(document map[string]any) string {
	return DocumentLanguageOf(docLanguage(document))
}

// English is EnglishOf on a raw document map.
func English(document map[string]any) bool { return EnglishOf(docLanguage(document)) }

// InlinePicture is InlinePictureSpan on raw document and span maps.
func InlinePicture(document, span map[string]any) (Picture, bool) {
	return InlinePictureSpan(docAssets(document), paperdoc.SpanFromMap(span))
}

// TableName is TableNameNode on raw float and nodes maps.
func TableName(root string, float, nodes map[string]any) (table, caption string, named bool) {
	typed := paperdoc.NodeFromMap(float)
	return TableNameNode(root, typed, subtreeNodes(typed, nodes))
}

// TableNames is TableNamesOf on a raw nodes map.
func TableNames(root string, nodes map[string]any) map[string]string {
	names := map[string]string{}
	for _, value := range nodes {
		m, ok := value.(map[string]any)
		if !ok || m["type"] != "table_float" {
			continue
		}
		if table, caption, named := TableName(root, m, nodes); named {
			names[table] = caption
		}
	}
	return names
}

// ExplicitTableCaptions marks tables named by a caption with formula or picture alternatives.
func ExplicitTableCaptions(root string, nodes map[string]any) map[string]bool {
	named := map[string]bool{}
	for _, value := range nodes {
		m, ok := value.(map[string]any)
		if !ok || m["type"] != "table_float" {
			continue
		}
		typed := paperdoc.NodeFromMap(m)
		if table, _, ok := ExplicitTableCaptionNode(root, typed, subtreeNodes(typed, nodes)); ok {
			named[table] = true
		}
	}
	return named
}

// FigureGrouped is FigureGroupedNode on raw float and nodes maps.
func FigureGrouped(root string, float, nodes map[string]any) bool {
	typed := paperdoc.NodeFromMap(float)
	return FigureGroupedNode(root, typed, subtreeNodes(typed, nodes))
}

// CaptionHasMath is CaptionHasMathNode on raw float and nodes maps.
func CaptionHasMath(float, nodes map[string]any) bool {
	typed := paperdoc.NodeFromMap(float)
	return CaptionHasMathNode(typed, subtreeNodes(typed, nodes))
}

// Pixels is sp * 96.0 / (65_536 * 72.27) as format('%.6f'): TeX scaled points as CSS pixels.
func Pixels(sp any) string {
	value, _ := mul(sp, 96.0).(float64)
	return strconv.FormatFloat(value/(65_536*texPoints()), 'f', 6, 64)
}

func texPoints() float64 { return 72.27 }

// inspect is String#inspect for the identifiers in lookup messages.
func inspect(text string) string {
	encoded, err := canonjson.Marshal(text)
	if err != nil {
		return text
	}
	return string(encoded)
}

// num normalizes a JSON number to Ruby's Integer (int64) or Float (float64).
func num(value any) any {
	switch typed := value.(type) {
	case int64:
		return typed
	case float64:
		return typed
	case canonjson.Float:
		return float64(typed)
	case int:
		return int64(typed)
	}
	panic(fmt.Errorf("expected a number, got %T", value))
}

func float(value any) float64 {
	number, ok := canonjson.AsNumber(num(value))
	if !ok {
		panic(fmt.Errorf("expected a number, got %T", value))
	}
	return number
}

// add and mul are Ruby's + and *: Integer stays Integer, anything with a Float is a Float.
func add(a, b any) any {
	x, okX := num(a).(int64)
	y, okY := num(b).(int64)
	if okX && okY {
		return x + y
	}
	return float(a) + float(b)
}

func mul(a, b any) any {
	x, okX := num(a).(int64)
	y, okY := num(b).(int64)
	if okX && okY {
		return x * y
	}
	return float(a) * float(b)
}
