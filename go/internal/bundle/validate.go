package bundle

import (
	"encoding/base64"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/svgoutline"
)

// Layout contract constants (PDFLayout, PDFGlyphOutlines, PDFUnicodeGlyphs).
var layoutCoordinates = object{"unit": "bp", "origin": "top-left", "source": "MuPDF page coordinates"}

const (
	metricOptions = "preserve-ligatures,preserve-whitespace,accurate-bboxes=no,clip=no"
	inkOptions    = "preserve-ligatures,preserve-whitespace,accurate-bboxes=yes,accurate-side-bearings=no,clip=no"
	inkExtent     = "MuPDF outline height with advance width; horizontal outline bounds are not measured"
	outlineExtent = "Unclipped glyph fill outlines from SVG curves; excludes stroke expansion, clipping, hinting and compositing"
	maxComponents = 32
)

var layoutVersions = []any{"layout-1.0", "layout-1.1", "layout-1.2"}

// Validate is BundleValidation.validate!: the IR, its embedded assets and the cross-layer
// bindings of document, layout and source map.
func Validate(root string, payload map[string]any) map[string]any {
	record := payloadFromRecord(payload)
	document := record.document.required()
	paperdoc.Validate(document, root)
	doc := paperdoc.FromMap(document)
	images, _ := readField[object](doc.AssetsRecord(), "items").typed()
	for _, sha := range sortedKeys(images) {
		image := asMap(images[sha])
		mediamodel.NewMediaAsset(image)
		if fetch(image, "sha256") != sha {
			fail("Bundle media source identity differs")
		}
	}
	fonts := []any{}
	if value, ok := readField[object](doc.Extra, "fonts").typed(); ok {
		fonts, _ = value["items"].([]any)
	}
	layout := optionalLayout(record.layout)
	if layout.base != nil {
		validateLayout(layout)
		validateDocumentLayout(doc, layout)
	}
	if source, _ := record.sourceMap.typed(); source != nil {
		validateSourceBinding(sourceFromRecord(source), record.layout, document)
	}
	return validationReceipt{nodes: len(doc.Nodes), images: len(images), fonts: len(fonts)}.record()
}

func validateDocumentLayout(doc *paperdoc.Document, layout layoutRecord) {
	identities := []any{}
	for _, key := range []string{"text_paint", "table_paint"} {
		if paint, ok := readField[object](doc.Extra, key).typed(); ok && paint["pdf_sha256"] != nil {
			identities = append(identities, paint["pdf_sha256"])
		}
	}
	totals := []*paperdoc.Node{}
	nodeIDs := make([]string, 0, len(doc.Nodes))
	for id := range doc.Nodes {
		nodeIDs = append(nodeIDs, id)
	}
	slices.Sort(nodeIDs)
	for _, id := range nodeIDs {
		node := doc.Nodes[id]
		if node.Type == "document_page_total" {
			totals = append(totals, node)
			if node.PDFSHA256 == nil {
				lookupMissing("key not found: %q", "pdf_sha256")
			}
			identities = append(identities, *node.PDFSHA256)
		}
	}
	layoutPDF := layout.pdfSHA256.requireValue()
	valid := true
	for _, sha := range identities {
		valid = valid && equalValues(sha, layoutPDF)
	}
	pageCount := int64(layout.count())
	for _, node := range totals {
		if node.Count == nil {
			lookupMissing("key not found: %q", "count")
		}
		valid = valid && *node.Count == pageCount
	}
	if !valid {
		fail("Document and layout belong to different PDF evidence")
	}
}

// finite is Numeric#finite?, failing as Ruby does on anything else.
func finite(value any) float64 {
	number, ok := numberOf(value)
	if !ok {
		fail("undefined method 'finite?' for %T", value)
	}
	if math.IsInf(number, 0) || math.IsNaN(number) {
		return math.NaN()
	}
	return number
}

func positiveFinite(value any) bool {
	number := finite(value)
	return !math.IsNaN(number) && number > 0
}

// ValidateLayout is BundleValidation.validate_layout!.
func ValidateLayout(layout map[string]any) {
	validateLayout(layoutFromRecord(layout))
}

func validateLayout(layout layoutRecord) {
	version := layout.version.requireValue()
	if !slices.Contains(layoutVersions, version) {
		fail("Unsupported layout schema")
	}
	if !equalValues(layout.coordinates.requireValue(), layoutCoordinates) {
		fail("Unsupported layout coordinates")
	}
	checkSourceMap(sourcemap.ValidateDigest(layout.pdfSHA256.requireValue()))
	checkSourceMap(sourcemap.ValidateDigest(layout.helperSHA.requireValue()))
	if version != "layout-1.0" {
		validateMeasurement(layout)
	}
	if layout.count() == 0 {
		fail("Layout physical page inventory differs")
	}
	// A stored layout is checked part by part (decision 087), each part as a whole layout is.
	layout.eachPages(func(first int, pages []any) { validatePages(pages, first, version == "layout-1.2") })
}

// validatePages checks pages numbered from first+1: their numbers first, then each page, side by
// side; the first failing page in order is the one raised.
func validatePages(pages []any, first int, outlines bool) {
	for index, page := range pages {
		if !equalValues(pageFromRecord(asMap(page)).number.requireValue(), int64(first+index+1)) {
			fail("Layout physical page inventory differs")
		}
	}
	failures := make([]any, len(pages))
	var group sync.WaitGroup
	for index, page := range pages {
		group.Go(func() {
			defer func() { failures[index] = recover() }()
			validatePage(pageFromRecord(asMap(page)), outlines)
		})
	}
	group.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
}

func validateMeasurement(layout layoutRecord) {
	measurement := measurementFromRecord(layout.measurement.required())
	if measurement.metric.raw != metricOptions || measurement.ink.raw != inkOptions {
		fail("Unsupported glyph measurement options")
	}
	outlines := layout.version.requireValue() == "layout-1.2"
	extent := inkExtent
	if outlines {
		extent = outlineExtent
	}
	if measurement.extent.requireValue() != extent {
		fail("Unsupported ink extent")
	}
	if outlines && measurement.outline.requireValue() != "svg-glyph-outlines-1" {
		fail("Unsupported glyph outline contract")
	}
	checkSourceMap(sourcemap.ValidateDigest(measurement.paintSHA.requireValue()))
}

// decodeSVG is Base64.strict_decode64.
func decodeSVG(text string) []byte {
	svg, err := base64.StdEncoding.Strict().DecodeString(text)
	if err != nil || strings.ContainsAny(text, "\r\n") {
		fail("invalid base64")
	}
	return svg
}

// PageSVG is a layout page's SVG, checked against its hash and validated.
func PageSVG(page map[string]any) []byte {
	return pageSVG(pageFromRecord(page), "Layout SVG hash differs")
}

func pageSVG(page pageRecord, hashFailure string) []byte {
	svg := decodeSVG(page.svg.required())
	if hexSum(svg) != page.svgSHA256.requireValue() {
		fail("%s", hashFailure)
	}
	return mediamodel.ValidateSVG(svg)
}

func validatePage(page pageRecord, outlines bool) {
	if !positiveFinite(page.width.requireValue()) || !positiveFinite(page.height.requireValue()) {
		fail("Invalid layout dimensions")
	}
	svg := pageSVG(page, "Layout SVG hash differs")
	glyphs := page.glyphs.required()
	seen := map[any]bool{}
	for _, value := range glyphs {
		id := identity(glyphFromRecord(asMap(value)).id.requireValue())
		if seen[id] {
			fail("Duplicate layout glyphs")
		}
		seen[id] = true
	}
	inventory := map[any]wordGlyph{}
	for _, value := range glyphs {
		glyph := glyphFromRecord(asMap(value))
		validateGlyph(glyph)
		if glyph.unicodeBinding.present {
			validateUnicodeGlyph(glyph)
		}
		inventory[identity(glyph.id.requireValue())] = wordGlyph{text: glyph.text, inkQuad: glyph.inkQuad.required()}
	}
	if outlines {
		svgoutline.Validate(svg, glyphs)
	}
	pageWords := page.words.required()
	wordIDs := map[any]bool{}
	for _, value := range pageWords {
		id := identity(wordFromRecord(asMap(value)).id.requireValue())
		if wordIDs[id] {
			fail("Duplicate layout words")
		}
		wordIDs[id] = true
	}
	for _, value := range pageWords {
		word := wordFromRecord(asMap(value))
		if !equalValues(word.page.requireValue(), page.number.requireValue()) {
			fail("Word belongs to another page")
		}
		validateWord(word, inventory)
		if outlines {
			validateWordBounds(word, inventory)
		}
		for _, box := range word.boxes.required() {
			if !validBox(box) {
				fail("Invalid word box")
			}
		}
	}
}

func validBox(value any) bool {
	box := asList(value)
	if len(box) != 4 {
		return false
	}
	numbers := make([]float64, 4)
	for index, item := range box {
		numbers[index] = finite(item)
		if math.IsNaN(numbers[index]) {
			return false
		}
	}
	return numbers[0] <= numbers[2] && numbers[1] <= numbers[3]
}

func validateGlyph(glyph glyphRecord) {
	for _, geometry := range []struct {
		numbers field[[]any]
		count   int
	}{{glyph.metricQuad, 8}, {glyph.inkQuad, 8}, {glyph.baseline, 2}} {
		value := geometry.numbers.required()
		valid := len(value) == geometry.count
		for _, number := range value {
			parsed, ok := numberOf(number)
			valid = valid && ok && !math.IsInf(parsed, 0) && !math.IsNaN(parsed)
			if !valid {
				break
			}
		}
		if !valid {
			fail("Invalid native glyph geometry")
		}
	}
	if !positiveFinite(glyph.size.requireValue()) && !paintsNothing(glyph) {
		fail("Invalid native glyph size")
	}
}

// paintsNothing reports a glyph set at size 0 (a figure PDF's Helvetica at "0 Tf") whose ink has
// no area: it marks nothing on the page, so its size is not a claim to check.
func paintsNothing(glyph glyphRecord) bool {
	if finite(glyph.size.requireValue()) != 0 {
		return false
	}
	ink := glyph.inkQuad.required()
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for index := 0; index+1 < len(ink); index += 2 {
		x, y := finite(ink[index]), finite(ink[index+1])
		minX, maxX, minY, maxY = min(minX, x), max(maxX, x), min(minY, y), max(maxY, y)
	}
	return (maxX-minX)*(maxY-minY) == 0
}

func validateUnicodeGlyph(glyph glyphRecord) {
	binding := bindingFromRecord(glyph.unicodeBinding.required())
	parts, ok := glyph.components.requireValue().([]any)
	if !ok || len(parts) < 1 || len(parts) > maxComponents {
		fail("Invalid PDF Unicode component coverage")
	}
	var joined strings.Builder
	for _, value := range parts {
		part := glyphFromRecord(asMap(value))
		if part.unicodeBinding.present || part.components.present {
			fail("Nested PDF Unicode binding")
		}
		validateGlyph(part)
	}
	geometry.Numbers(binding.baseline.required(), 2)
	geometry.Numbers(binding.advance.required(), 2)
	derived := []string{}
	if glyph.outlineBinding.present {
		derived = []string{"outline_binding", "ink_quad"}
	}
	for _, value := range parts {
		joined.WriteString(glyphFromRecord(asMap(value)).text.required())
	}
	text := binding.text.required()
	first := asMap(parts[0])
	if text != glyph.text.requireValue() || utf8.RuneCountInString(text) <= 1 || joined.String() != glyph.text.requireValue() ||
		!equalValues(without(glyph.base, append([]string{"text", "unicode_binding", "unicode_components"}, derived...)...),
			without(first, append([]string{"text"}, derived...)...)) {
		fail("PDF Unicode binding differs from components")
	}
}

type wordGlyph struct {
	text    field[string]
	inkQuad []any
}

func validateWord(word wordRecord, inventory map[any]wordGlyph) {
	offset := int64(0)
	seen := map[any]bool{}
	var text strings.Builder
	for _, value := range word.characters.required() {
		row := relationFromRecord(value)
		id := identity(row.glyphID.requireValue())
		glyph, ok := inventory[id]
		if !ok || seen[id] {
			fail("Word glyph relationship is dangling or repeated")
		}
		seen[id] = true
		glyphText := glyph.text.required()
		length := int64(utf8.RuneCountInString(norm.NFKC.String(glyphText)))
		if !equalValues(row.characters.requireValue(), []any{offset, offset + length}) {
			fail("Word character-to-glyph offsets differ")
		}
		offset += length
		text.WriteString(glyphText)
	}
	joined := text.String()
	if joined != "" && word.text.requireValue() == joined && word.normalized.requireValue() == norm.NFKC.String(joined) {
		return
	}
	fail("Word text differs from native glyphs")
}

// extreme is Array#min or #max on JSON numbers: the element itself, as Ruby returns it.
func extreme(values []any, less bool) any {
	result := values[0]
	best, _ := numberOf(result)
	for _, value := range values[1:] {
		number, _ := numberOf(value)
		if (less && number < best) || (!less && number > best) {
			result, best = value, number
		}
	}
	return result
}

func validateWordBounds(word wordRecord, inventory map[any]wordGlyph) {
	xs, ys := []any{}, []any{}
	for _, value := range word.characters.required() {
		glyph, ok := inventory[identity(relationFromRecord(value).glyphID.requireValue())]
		if !ok {
			lookupFail("key not found")
		}
		quad := glyph.inkQuad
		xs = append(xs, quad[0], quad[2], quad[4], quad[6])
		ys = append(ys, quad[1], quad[3], quad[5], quad[7])
	}
	if len(xs) == 0 {
		fail("Word bounds differ from glyph outlines")
	}
	expected := []any{[]any{extreme(xs, true), extreme(ys, true), extreme(xs, false), extreme(ys, false)}}
	if !equalValues(word.boxes.requireValue(), expected) || word.boxKind.requireValue() != "ink" {
		fail("Word bounds differ from glyph outlines")
	}
}
