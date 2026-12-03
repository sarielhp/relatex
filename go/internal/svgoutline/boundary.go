package svgoutline

import (
	"maps"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// The boundary for package svgoutline: stagefail.Failure propagation and
// map[string]any adapters for callers not yet on typed structs.

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func getField(m map[string]any, key string) any {
	val, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return val
}

func toMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		fail("expected an object, got %T", v)
	}
	return m
}

func toList(v any) []any {
	list, ok := v.([]any)
	if !ok {
		fail("expected an array, got %T", v)
	}
	return list
}

// Quad is SVGGlyphOutlines.quad: a box as a quad, or the baseline point twice without one.
func Quad(box, baseline any) []any {
	var values []any
	if list, ok := box.([]any); ok {
		values = list
	} else if box == nil || box == false {
		point := toList(baseline)
		values = append(append([]any{}, point...), point...)
	} else {
		values = toList(box)
	}
	at := func(index int) any {
		if index < len(values) {
			return values[index]
		}
		return nil
	}
	x0, y0, x1, y1 := at(0), at(1), at(2), at(3)
	return []any{x0, y0, x1, y0, x0, y1, x1, y1}
}

func useToMap(u Use) map[string]any {
	var boundsValue any
	if u.HasBounds {
		boundsValue = []any{u.Bounds[0], u.Bounds[1], u.Bounds[2], u.Bounds[3]}
	}
	return map[string]any{
		"use":    u.Use,
		"path":   u.Path,
		"text":   u.Text,
		"matrix": []any{u.Matrix[0], u.Matrix[1], u.Matrix[2], u.Matrix[3], u.Matrix[4], u.Matrix[5]},
		"bounds": boundsValue,
		"status": u.Status,
	}
}

// Bind is PDFGlyphOutlines.new(svg, paint: painted).bind(glyphs): each glyph bound to the
// paint that drew it and to its SVG outline use, or kept as a synthetic space.
func Bind(svg []byte, painted, glyphs []map[string]any) []map[string]any {
	typedPaints := make([]*Paint, len(painted))
	for i, p := range painted {
		typedPaints[i] = decodePaint(p)
	}
	typedGlyphs := make([]*Glyph, len(glyphs))
	for i, g := range glyphs {
		typedGlyphs[i] = decodeGlyph(g, false)
	}
	bound := BindTyped(svg, typedPaints, typedGlyphs)
	result := make([]map[string]any, len(bound))
	for i, g := range bound {
		result[i] = boundGlyphToMap(g)
	}
	return result
}

// Validate is PDFGlyphOutlines.new(svg).validate!(glyphs).
func Validate(svg []byte, glyphs []any) {
	v := newValidator(svg)
	for _, value := range glyphs {
		raw := toMap(value)
		v.validateBinding(decodeGlyph(raw, true))
	}
	v.verifyCoverage()
}

func decodePaint(m map[string]any) *Paint {
	p := &Paint{raw: m}
	if idx, ok := m["index"].(int64); ok {
		p.Index = idx
		p.HasIndex = true
	}
	if name, ok := m["glyph"].(string); ok {
		p.Glyph = name
		p.HasGlyph = true
	}
	if txt, ok := m["text"]; ok {
		if s, isStr := txt.(string); isStr {
			p.Text = s
			p.HasText = true
		} else {
			p.InvalidText = txt
		}
	}
	if drawn, ok := m["drawn_text"]; ok {
		p.HasDrawnText = true
		if s, isStr := drawn.(string); isStr {
			p.DrawnText = s
		} else {
			p.InvalidDrawn = drawn
		}
	}
	if font, ok := m["font"].(string); ok {
		p.Font = font
		p.HasFont = true
	}
	if op, ok := m["operation"].(string); ok {
		p.Operation = op
		p.HasOperation = true
	}
	decodePaintGeometry(m, p)
	decodePaintStroke(m, p)
	return p
}

func decodePaintGeometry(m map[string]any, p *Paint) {
	if rawMat, ok := m["matrix"].([]any); ok {
		p.HasMatrix = len(rawMat) == 6
		if len(rawMat) == 6 {
			p.MatrixValid = decodeFixed6(rawMat, &p.Matrix)
		}
	}
	if rawBase, ok := m["baseline"].([]any); ok {
		p.HasBaseline = len(rawBase) == 2
		if len(rawBase) == 2 {
			p.BaselineValid = decodeFixed2(rawBase, &p.Baseline)
		}
	}
	if rawAdv, ok := m["advance"].([]any); ok {
		p.HasAdvance = len(rawAdv) == 2
		if len(rawAdv) == 2 {
			p.AdvanceValid = decodeFixed2(rawAdv, &p.Advance)
		}
	}
}

func decodePaintStroke(m map[string]any, p *Paint) {
	if fill, ok := m["fill"].(string); ok {
		p.Fill = fill
		p.HasFill = true
	}
	if lw, hasL := m["line_width"]; hasL {
		if dw, hasD := m["device_line_width"]; hasD {
			p.LineWidth, _ = canonjson.AsNumber(lw)
			p.DeviceLineWidth, _ = canonjson.AsNumber(dw)
			p.HasLineWidth = true
		}
	}
	if slw, okL := canonjson.AsNumber(m["stroke_line_width"]); okL {
		if sdw, okD := canonjson.AsNumber(m["stroke_device_width"]); okD {
			p.StrokeLineWidth = slw
			p.StrokeDeviceWidth = sdw
			p.HasStrokeWidths = true
		}
	}
}

func decodeGlyph(m map[string]any, withBinding bool) *Glyph {
	g := &Glyph{raw: m}
	if id, ok := m["id"]; ok {
		g.ID = ojson.ToS(id)
		g.HasID = true
	}
	if line, ok := m["line"]; ok {
		if n, isInt := line.(int64); isInt {
			g.Line = n
		}
		g.rawLine = line
		g.HasLine = true
	}
	if txt, ok := m["text"]; ok {
		if s, isStr := txt.(string); isStr {
			g.Text = s
			g.HasText = true
		} else {
			g.InvalidText = txt
		}
	}
	if font, ok := m["font"].(string); ok {
		g.Font = font
		g.HasFont = true
	}
	decodeGlyphGeometry(m, g)
	decodeGlyphUnicode(m, g)
	if withBinding {
		rawBinding := toMap(getField(m, "outline_binding"))
		g.OutlineBinding = decodeBinding(rawBinding)
	}
	return g
}

func decodeGlyphGeometry(m map[string]any, g *Glyph) {
	if rawBase, ok := m["baseline"].([]any); ok && len(rawBase) == 2 {
		g.HasBaseline = decodeFixed2(rawBase, &g.Baseline)
	}
	if rawMQ, ok := m["metric_quad"].([]any); ok && len(rawMQ) == 8 {
		g.HasMetricQuad = decodeFixed8(rawMQ, &g.MetricQuad)
	}
	if rawIQ, ok := m["ink_quad"].([]any); ok && len(rawIQ) == 8 {
		g.HasInkQuad = decodeFixed8(rawIQ, &g.InkQuad)
	}
}

func decodeGlyphUnicode(m map[string]any, g *Glyph) {
	if ub, ok := m["unicode_binding"].(map[string]any); ok {
		g.UnicodeBinding = decodePaint(ub)
	} else if ubVal, present := m["unicode_binding"]; present {
		g.HasRawUnicodeBinding = true
		g.rawUnicodeBinding = ubVal
	}
	if parts, ok := m["unicode_components"].([]any); ok {
		g.UnicodeComponents = make([]GlyphComponent, 0, len(parts))
		for _, value := range parts {
			part := toMap(value)
			var base [2]float64
			hasBase := false
			if rawB, okB := part["baseline"].([]any); okB && len(rawB) == 2 {
				hasBase = decodeFixed2(rawB, &base)
			}
			txt, isStr := getField(part, "text").(string)
			if !isStr {
				fail("undefined method 'match?' for %T", part["text"])
			}
			g.UnicodeComponents = append(g.UnicodeComponents, GlyphComponent{
				Text:        txt,
				Baseline:    base,
				HasBaseline: hasBase,
			})
		}
	}
}

func decodeBinding(m map[string]any) *OutlineBinding {
	b := &OutlineBinding{raw: m}
	if status, ok := m["status"].(string); ok {
		b.Status = status
	}
	if useVal, ok := m["use"]; ok {
		if idx, isInt := useVal.(int64); isInt {
			b.Use = idx
			b.HasUse = true
		} else {
			b.InvalidUse = true
		}
	}
	if path, ok := m["path"].(string); ok {
		b.Path = path
	}
	if txt, ok := m["text"].(string); ok {
		b.Text = txt
	}
	if rawMat, ok := m["matrix"].([]any); ok && len(rawMat) == 6 {
		b.HasMatrix = decodeFixed6(rawMat, &b.Matrix)
	}
	if boundsVal, ok := m["bounds"]; ok {
		b.BoundsPresent = true
		if list, isList := boundsVal.([]any); isList && len(list) == 4 {
			b.HasBounds = decodeFixed4(list, &b.Bounds)
		} else if boundsVal != nil {
			b.InvalidBounds = true
		}
	}
	if originVal, ok := m["origin_binding"]; ok {
		b.HasOriginBinding = true
		b.OriginBinding, _ = originVal.(string)
	}
	if paintVal, ok := m["paint"]; ok {
		b.HasPaintKey = true
		if pm, isMap := paintVal.(map[string]any); isMap {
			b.Paint = decodePaint(pm)
		}
	}
	return b
}

func boundGlyphToMap(g *Glyph) map[string]any {
	measured := map[string]any{}
	maps.Copy(measured, g.raw)
	measured["outline_binding"] = bindingToMap(g.OutlineBinding)
	var boundsVal any
	if g.OutlineBinding != nil && g.OutlineBinding.HasBounds {
		b := g.OutlineBinding.Bounds
		boundsVal = []any{b[0], b[1], b[2], b[3]}
	}
	measured["ink_quad"] = Quad(boundsVal, getField(g.raw, "baseline"))
	return measured
}

func bindingToMap(b *OutlineBinding) map[string]any {
	var boundsVal any
	if b.HasBounds {
		boundsVal = []any{b.Bounds[0], b.Bounds[1], b.Bounds[2], b.Bounds[3]}
	}
	if b.Status == "synthetic_space" {
		return map[string]any{"status": "synthetic_space", "bounds": nil}
	}
	paintMap := paintToMap(b.Paint)
	if b.Status == invisibleText || b.Status == outsidePage {
		return map[string]any{"status": b.Status, "paint": paintMap, "bounds": nil, "origin_binding": b.OriginBinding}
	}
	return map[string]any{
		"use":            b.Use,
		"path":           b.Path,
		"text":           b.Text,
		"matrix":         []any{b.Matrix[0], b.Matrix[1], b.Matrix[2], b.Matrix[3], b.Matrix[4], b.Matrix[5]},
		"bounds":         boundsVal,
		"status":         b.Status,
		"paint":          paintMap,
		"origin_binding": b.OriginBinding,
	}
}

func paintToMap(p *Paint) map[string]any {
	if p == nil {
		return nil
	}
	if p.raw != nil {
		if p.HasStrokeWidths {
			p.raw["stroke_line_width"] = p.StrokeLineWidth
			p.raw["stroke_device_width"] = p.StrokeDeviceWidth
		}
		return p.raw
	}
	m := map[string]any{
		"index":     p.Index,
		"glyph":     p.Glyph,
		"text":      p.Text,
		"font":      p.Font,
		"operation": p.Operation,
		"matrix":    []any{p.Matrix[0], p.Matrix[1], p.Matrix[2], p.Matrix[3], p.Matrix[4], p.Matrix[5]},
		"baseline":  []any{p.Baseline[0], p.Baseline[1]},
		"advance":   []any{p.Advance[0], p.Advance[1]},
	}
	if p.HasDrawnText {
		m["drawn_text"] = p.DrawnText
	}
	if p.HasFill {
		m["fill"] = p.Fill
	}
	if p.HasLineWidth {
		m["line_width"] = p.LineWidth
		m["device_line_width"] = p.DeviceLineWidth
	}
	if p.HasStrokeWidths {
		m["stroke_line_width"] = p.StrokeLineWidth
		m["stroke_device_width"] = p.StrokeDeviceWidth
	}
	return m
}

func rawBindingMatchesUse(b *OutlineBinding, native Use) bool {
	if b.raw == nil {
		return b.Use == native.Use && b.Path == native.Path && b.Text == native.Text &&
			b.Matrix == native.Matrix && b.HasBounds == native.HasBounds &&
			(!b.HasBounds || b.Bounds == native.Bounds) && b.Status == native.Status
	}
	stripped := map[string]any{}
	for key, value := range b.raw {
		if key != "paint" && key != "origin_binding" {
			stripped[key] = value
		}
	}
	return canonjson.Equal(stripped, useToMap(native))
}

func rawBindingMatchesExact(b *OutlineBinding, expected map[string]any) bool {
	if b.raw == nil {
		return true
	}
	return canonjson.Equal(b.raw, expected)
}

func rawBindingMatchesSynthetic(b *OutlineBinding) bool {
	return rawBindingMatchesExact(b, map[string]any{"status": "synthetic_space", "bounds": nil})
}

func rawBindingMatchesUnplaced(b *OutlineBinding, status string) bool {
	if b.raw == nil {
		return b.Status == status && !b.HasBounds && b.Paint != nil
	}
	paint := toMap(getField(b.raw, "paint"))
	want := map[string]any{"status": status, "paint": paint, "bounds": nil, "origin_binding": b.raw["origin_binding"]}
	return canonjson.Equal(b.raw, want)
}

func validateRawPaintNumbers(p *Paint) {
	if p == nil {
		fail("expected an object, got <nil>")
	}
	if p.raw != nil {
		for _, field := range []struct {
			key   string
			count int
		}{{"baseline", 2}, {"advance", 2}, {"matrix", 6}} {
			geometry.Numbers(toList(getField(p.raw, field.key)), field.count)
		}
		return
	}
	if !p.BaselineValid || !p.AdvanceValid || !p.MatrixValid {
		fail("Invalid geometry vector")
	}
}

func rawUnicodeMatchesPaint(g *Glyph, p *Paint) bool {
	if g.HasRawUnicodeBinding {
		return canonjson.Equal(g.rawUnicodeBinding, paintToMap(p))
	}
	if g.UnicodeBinding == nil {
		return true
	}
	if g.UnicodeBinding.raw != nil && p.raw != nil {
		return canonjson.Equal(g.UnicodeBinding.raw, p.raw)
	}
	return g.UnicodeBinding.Index == p.Index && g.UnicodeBinding.Glyph == p.Glyph &&
		g.UnicodeBinding.Text == p.Text && g.UnicodeBinding.Font == p.Font &&
		g.UnicodeBinding.Operation == p.Operation && g.UnicodeBinding.Matrix == p.Matrix &&
		g.UnicodeBinding.Baseline == p.Baseline && g.UnicodeBinding.Advance == p.Advance
}

func rawInkQuadMatches(g *Glyph, b *OutlineBinding) bool {
	if g.raw == nil || b.raw == nil {
		want := QuadTyped(b.Bounds, b.HasBounds, g.Baseline)
		return g.HasInkQuad && g.InkQuad == want
	}
	expected := Quad(getField(b.raw, "bounds"), getField(g.raw, "baseline"))
	return canonjson.Equal(getField(g.raw, "ink_quad"), expected)
}

func rawLinesEqual(a, b *Glyph) bool {
	if a.rawLine != nil && b.rawLine != nil {
		return canonjson.Equal(a.rawLine, b.rawLine)
	}
	return a.Line == b.Line
}

func decodeFixed2(list []any, dst *[2]float64) bool {
	return decodeFixedSlice(list, dst[:])
}

func decodeFixed4(list []any, dst *[4]float64) bool {
	return decodeFixedSlice(list, dst[:])
}

func decodeFixed6(list []any, dst *[6]float64) bool {
	return decodeFixedSlice(list, dst[:])
}

func decodeFixed8(list []any, dst *[8]float64) bool {
	return decodeFixedSlice(list, dst[:])
}

func decodeFixedSlice(list []any, dst []float64) bool {
	for i := range dst {
		n, ok := canonjson.AsNumber(list[i])
		if !ok {
			return false
		}
		dst[i] = n
	}
	return true
}

func failInvalidText(val any) {
	fail("undefined method 'match?' for %T", val)
}

func failMissingKey(key string) {
	stagefail.LookupFail(key)
}
