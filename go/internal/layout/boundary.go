package layout

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/svgoutline"
)

// Stage failure propagation, svgoutline.Bind bridging, and map adapters for callers not yet on typed structs.

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func lookupFail(message string) { panic(stagefail.Failure{Message: message, Lookup: true}) }

func stageExitedOK(stage map[string]any) bool {
	return canonjson.Equal(stage["exit"], int64(0)) && stage["timeout"] != true
}

func stageExitedOne(stage map[string]any) bool {
	return canonjson.Equal(stage["exit"], int64(1)) && stage["timeout"] != true
}

func runCommandStage(arguments []string, dir, logPath string, receiptPath string) map[string]any {
	stage := command.Run(arguments, dir, logPath, extractionTimeout, nil)
	command.WriteReceipt(receiptPath, stage)
	return stage
}

// CaptureTo is Capture without holding the document's pages: the pages are bound in order, a few at a
// time. begin is called with the page count first and returns two functions: prepare, called for pages
// concurrently, and deliver, called in page order with what prepare returned. The returned data is layout.json's without its pages, and nothing is
// written as layout.json (a book's layout is gigabytes).
func CaptureTo(pdf, output string, begin func(count int) (func(map[string]any) any, func(any))) map[string]any {
	meta := CaptureToTyped(pdf, output, func(count int) (func(*Page) any, func(any)) {
		prepare, deliver := begin(count)
		return func(page *Page) any { return prepare(pageToMap(page)) }, deliver
	})
	return metaToMap(meta)
}

func metaToMap(meta CaptureMeta) map[string]any {
	measurement := map[string]any{
		"metric_options":   meta.MetricOptions,
		"ink_options":      meta.InkOptions,
		"ink_extent":       meta.InkExtent,
		"outline_contract": meta.OutlineContract,
		"paint_sha256":     meta.PaintSHA256,
	}
	if len(meta.RecoveredErrors) > 0 {
		errors := make([]any, len(meta.RecoveredErrors))
		for index, message := range meta.RecoveredErrors {
			errors[index] = message
		}
		measurement["recovered_errors"] = errors
	}
	return map[string]any{
		"schema_version": meta.SchemaVersion,
		"pdf_sha256":     meta.PDFSHA256,
		"helper_sha256":  meta.HelperSHA256,
		"measurement":    measurement,
		"coordinates":    map[string]any{"unit": meta.CoordUnit, "origin": meta.CoordOrigin, "source": meta.CoordSource},
		"reconstruction": meta.Reconstruction,
	}
}

func pageToMap(page *Page) map[string]any {
	glyphList := make([]any, len(page.Glyphs))
	for index, g := range page.Glyphs {
		if g.boundMap != nil {
			glyphList[index] = g.boundMap
		} else {
			glyphList[index] = glyphToMap(g)
		}
	}
	return map[string]any{
		"number":     page.Number,
		"width":      page.Width,
		"height":     page.Height,
		"glyphs":     glyphList,
		"words":      wordsToAny(page.Words),
		"svg":        page.SVG,
		"svg_sha256": page.SVGSHA256,
	}
}

func wordsToAny(words []Word) []any {
	out := make([]any, len(words))
	for i, w := range words {
		out[i] = wordToMap(w)
	}
	return out
}

func wordToMap(w Word) map[string]any {
	boxes := make([]any, len(w.Boxes))
	for i, b := range w.Boxes {
		boxes[i] = []any{b[0], b[1], b[2], b[3]}
	}
	mapping := make([]any, len(w.CharactersToGlyphs))
	for i, m := range w.CharactersToGlyphs {
		mapping[i] = map[string]any{"glyph": m.Glyph, "characters": []any{m.Characters[0], m.Characters[1]}}
	}
	return map[string]any{
		"id":                   w.ID,
		"page":                 w.Page,
		"line":                 w.Line,
		"text":                 w.Text,
		"normalized_text":      w.NormalizedText,
		"boxes":                boxes,
		"box_kind":             w.BoxKind,
		"baseline":             []any{w.Baseline[0], w.Baseline[1]},
		"characters_to_glyphs": mapping,
	}
}

func bindOutlines(svg []byte, painted []*PaintGlyph, glyphs []*Glyph) []*Glyph {
	paintMaps := make([]map[string]any, len(painted))
	for i, p := range painted {
		paintMaps[i] = paintGlyphToMap(p)
	}
	glyphMaps := make([]map[string]any, len(glyphs))
	for i, g := range glyphs {
		glyphMaps[i] = glyphToMap(g)
	}
	bound := svgoutline.Bind(svg, paintMaps, glyphMaps)
	result := make([]*Glyph, len(bound))
	for i, m := range bound {
		result[i] = boundGlyphFromMap(m)
	}
	return result
}

func boundGlyphFromMap(m map[string]any) *Glyph {
	id, hasID := m["id"]
	if !hasID {
		stagefail.LookupFail("id")
	}
	idStr, ok := id.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", id)
	}
	line, hasLine := m["line"]
	if !hasLine {
		stagefail.LookupFail("line")
	}
	lineNum, ok := line.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", line)
	}
	text, hasText := m["text"]
	if !hasText {
		stagefail.LookupFail("text")
	}
	textStr, ok := text.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", text)
	}
	g := &Glyph{
		ID:       idStr,
		Line:     lineNum,
		Text:     textStr,
		boundMap: m,
	}
	if quad, ok := m["ink_quad"].([]any); ok && len(quad) == 8 {
		g.HasInkQuad = true
		for i := range 8 {
			g.InkQuad[i], _ = canonjson.AsNumber(quad[i])
		}
	}
	if base, ok := m["baseline"].([]any); ok && len(base) == 2 {
		g.Baseline[0], _ = canonjson.AsNumber(base[0])
		g.Baseline[1], _ = canonjson.AsNumber(base[1])
	}
	return g
}

func glyphToMap(g *Glyph) map[string]any {
	m := map[string]any{
		"id":          g.ID,
		"line":        g.Line,
		"text":        g.Text,
		"metric_quad": quadToAny(g.MetricQuad),
		"baseline":    []any{g.Baseline[0], g.Baseline[1]},
		"font":        optionalString(g.Font, g.HasFont),
		"size":        g.Size,
		"color":       optionalString(g.Color, g.HasColor),
	}
	if g.HasInkQuad {
		m["ink_quad"] = quadToAny(g.InkQuad)
	}
	if g.HasActualText {
		m["actual_text"] = g.ActualText
	}
	if g.UnicodeBinding != nil {
		m["unicode_binding"] = paintGlyphToMap(g.UnicodeBinding)
	}
	if len(g.UnicodeComponents) > 0 {
		list := make([]any, len(g.UnicodeComponents))
		for i, c := range g.UnicodeComponents {
			list[i] = glyphToMap(c)
		}
		m["unicode_components"] = list
	}
	return m
}

func floatsAsAny(values []float64) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func paintGlyphToMap(p *PaintGlyph) map[string]any {
	m := map[string]any{
		"index":     p.Index,
		"glyph":     p.Glyph,
		"text":      p.Text,
		"font":      p.Font,
		"operation": p.Operation,
		"matrix":    floatsAsAny(p.Matrix[:]),
		"baseline":  floatsAsAny(p.Baseline[:]),
		"advance":   floatsAsAny(p.Advance[:]),
	}
	if p.HasDrawnText {
		m["drawn_text"] = p.DrawnText
	}
	if p.Fill != "" {
		m["fill"] = p.Fill
	}
	if p.HasLineWidth {
		m["line_width"] = p.LineWidth
		m["device_line_width"] = p.DeviceLineWidth
	}
	return m
}

func quadToAny(q [8]float64) []any {
	return []any{q[0], q[1], q[2], q[3], q[4], q[5], q[6], q[7]}
}

func optionalString(value string, present bool) any {
	if !present {
		return nil
	}
	return value
}

func indexBoundsFail(index, length int) {
	lookupFail(fmt.Sprintf("index %d outside of array bounds: %d...%d", index, -length, length))
}
