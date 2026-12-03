package paintmodel

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
)

type paintFragment struct {
	page          int64
	trace         string
	glyphs, rules jsonNumber
	origin        [2]float64
	originErr     error
	model         string
	modelErr      error
	maximum       [2]jsonNumber
	glyphBindings paintBindings
	ruleBindings  paintBindings
}

type paintBindings struct {
	items []any
	err   error
}

func readPaintFragment(read *recordReader, record map[string]any) paintFragment {
	fragment := paintFragment{
		page: readInt(read, record, "page"), trace: readText(read, record, "trace_sha256"),
		glyphs: numberFromJSON(record["glyphs"]), rules: numberFromJSON(record["rules"]),
		maximum: [2]jsonNumber{
			numberFromJSON(record["maximum_error_bp"]), numberFromJSON(record["maximum_residual_bp"]),
		},
		glyphBindings: readPaintBindings(record, "glyph_bindings"),
		ruleBindings:  readPaintBindings(record, "rule_bindings"),
	}
	origin, err := readCoordinates(record, "origin_bp", 2)
	fragment.originErr = err
	if err == nil {
		fragment.origin = [2]float64(origin)
	}
	var model recordReader
	fragment.model, _ = model.field(record, "position_model").(string)
	fragment.modelErr = model.err
	return fragment
}

func readPaintBindings(record map[string]any, key string) paintBindings {
	var read recordReader
	items := readList(&read, record, key)
	return paintBindings{items: items, err: read.err}
}

func (f paintFragment) summary() (PageFragmentSummary, error) {
	var read recordReader
	summary := PageFragmentSummary{TraceSHA256: f.trace}
	for _, bindings := range []paintBindings{f.glyphBindings, f.ruleBindings} {
		for _, raw := range bindings.items {
			binding := recordValue(&read, raw)
			pdf := readRecord(&read, binding, "pdf")
			id := stringValue(&read, read.field(pdf, "id"))
			summary.BindingIDs = append(summary.BindingIDs, id)
		}
	}
	return summary, read.err
}

func (t tableEntry) checkFragments(grid any, version string, fonts FontProof) error {
	if version == RichVersion {
		ink, err := ReadGridInk(grid)
		if err != nil {
			return err
		}
		color, err := ink.Color()
		if err != nil {
			return err
		}
		if t.color != color {
			return refusal("Rich paint colour differs from the table's recorded ink")
		}
	}
	pages := make([]int64, 0, len(t.fragments))
	for _, fragment := range t.fragments {
		pages = append(pages, fragment.page)
	}
	if err := validateFragmentPages(pages); err != nil {
		return err
	}
	record, ok := grid.(map[string]any)
	if !ok || !RichGrid(grid) {
		return nil
	}
	return t.checkNativeFragments(record, pages, version, fonts)
}

func (t tableEntry) checkNativeFragments(grid map[string]any, pages []int64, version string, fonts FontProof) error {
	var read recordReader
	native := readList(&read, grid, "native_fragments")
	expected := make([]int64, 0, len(native))
	for _, fragment := range native {
		expected = append(expected, readInt(&read, recordValue(&read, fragment), "page"))
	}
	if read.err != nil {
		return read.err
	}
	if !slices.Equal(pages, expected) {
		return refusal("Rich paint page coverage differs")
	}
	for index, fragment := range t.fragments {
		nativeRecord := recordValue(&read, native[index])
		if read.err != nil {
			return read.err
		}
		if err := fragment.checkNative(nativeRecord, version, fonts); err != nil {
			return err
		}
	}
	return nil
}

func (f paintFragment) checkNative(native map[string]any, version string, fonts FontProof) error {
	var read recordReader
	glyphs := readList(&read, native, "glyphs")
	if read.err != nil {
		return read.err
	}
	if !f.glyphs.equal(jsonNumber{number: float64(len(glyphs)), valid: true}) {
		return refusal("Rich paint node coverage differs")
	}
	rules := readList(&read, native, "rules")
	if read.err != nil {
		return read.err
	}
	if !f.rules.equal(jsonNumber{number: float64(len(rules)), valid: true}) {
		return refusal("Rich paint node coverage differs")
	}
	if f.originErr != nil {
		return f.originErr
	}
	if version == geometryProof {
		value := f.maximum[0]
		if !value.valid || value.big != "" || !(value.number >= 0 && value.number <= RichToleranceBP) {
			return refusal("Rich paint geometry exceeds tolerance")
		}
		return nil
	}
	if f.modelErr != nil {
		return f.modelErr
	}
	if f.model != PositionModel {
		return refusal("Unknown table text emission model")
	}
	return f.checkPrecision(glyphs, rules, fonts)
}

type precisionErrors struct {
	raw      []float64
	residual []float64
}

func (f paintFragment) checkPrecision(glyphs, rules []any, fonts FontProof) error {
	errors, err := f.checkGlyphs(glyphs, fonts)
	if err != nil {
		return err
	}
	ruleErrors, err := f.checkRules(rules)
	if err != nil {
		return err
	}
	expected := [2]float64{Maximum(append(errors.raw, ruleErrors...)), Maximum(append(errors.residual, ruleErrors...))}
	for index, value := range f.maximum {
		if !value.valid || value.big != "" || math.IsInf(value.number, 0) || math.IsNaN(value.number) || value.number != expected[index] {
			return refusal("Table paint precision summary differs from bindings")
		}
	}
	return nil
}

func (f paintFragment) checkGlyphs(native []any, fonts FontProof) (precisionErrors, error) {
	bindings, err := f.glyphBindings.readAtoms(len(native), "g")
	if err != nil {
		return precisionErrors{}, err
	}
	var errors precisionErrors
	for index, paint := range bindings {
		glyph, err := projectRecordedGlyph(native[index], fonts)
		if err != nil {
			return precisionErrors{}, err
		}
		observed, err := readObservedGlyph(paint)
		if err != nil {
			return precisionErrors{}, err
		}
		if !observed.Safe || !PrecisionMatch(glyph, observed, f.origin) {
			return precisionErrors{}, refusal("Native/PDF text precision binding differs")
		}
		raw, residual := PrecisionErrors(glyph, observed, f.origin)
		errors.raw = append(errors.raw, raw...)
		errors.residual = append(errors.residual, residual...)
	}
	return errors, nil
}

func (f paintFragment) checkRules(native []any) ([]float64, error) {
	bindings, err := f.ruleBindings.readAtoms(len(native), "r")
	if err != nil {
		return nil, err
	}
	var errors []float64
	for index, paint := range bindings {
		var read recordReader
		record := recordValue(&read, native[index])
		if read.err != nil {
			return nil, read.err
		}
		rect, err := readCoordinates(record, "rect_sp", 4)
		if err != nil {
			return nil, err
		}
		nativeRect := NativeRect([4]float64(rect))
		target := Translated(nativeRect[:], f.origin)
		observed, err := readCoordinates(paint, "rect", 4)
		if err != nil {
			return nil, err
		}
		errorBP, err := checkRuleMatch(target, observed, paint["safe"] == true)
		if err != nil {
			return nil, err
		}
		errors = append(errors, errorBP...)
	}
	return errors, nil
}

func (b paintBindings) readAtoms(count int, prefix string) ([]map[string]any, error) {
	if b.err != nil {
		return nil, b.err
	}
	var read recordReader
	for index, raw := range b.items {
		binding := recordValue(&read, raw)
		slot := read.field(binding, "native")
		if read.err != nil {
			return nil, read.err
		}
		if !canonjson.Equal(slot, int64(index)) {
			return nil, refusal("Native/PDF binding coverage differs")
		}
	}
	if len(b.items) != count {
		return nil, refusal("Native/PDF binding coverage differs")
	}
	bindings := make([]map[string]any, 0, len(b.items))
	ids := make([]string, 0, len(b.items))
	for _, raw := range b.items {
		pdf := readRecord(&read, recordValue(&read, raw), "pdf")
		id, _ := read.field(pdf, "id").(string)
		ids = append(ids, id)
		bindings = append(bindings, pdf)
	}
	if read.err != nil {
		return nil, read.err
	}
	return bindings, validateBindingIDs(ids, prefix)
}

func readCoordinates(record map[string]any, key string, count int) ([]float64, error) {
	var read recordReader
	values := readList(&read, record, key)
	if read.err != nil {
		return nil, read.err
	}
	return geometry.ReadNumbers(values, count)
}

func readObservedGlyph(record map[string]any) (ObservedGlyph, error) {
	baseline, err := readCoordinates(record, "baseline", 2)
	if err != nil {
		return ObservedGlyph{}, err
	}
	var read recordReader
	width, size := read.field(record, "width"), read.field(record, "size")
	if read.err != nil {
		return ObservedGlyph{}, read.err
	}
	dimensions, err := geometry.ReadNumbers([]any{width, size}, 2)
	if err != nil {
		return ObservedGlyph{}, err
	}
	text, _ := record["text"].(string)
	font, _ := record["font"].(string)
	safe := read.field(record, "safe") == true
	return ObservedGlyph{Text: text, Font: font, Safe: safe, Baseline: [2]float64(baseline),
		Width: dimensions[0], Size: dimensions[1]}, read.err
}

func projectRecordedGlyph(value any, fonts FontProof) (ExpectedGlyph, error) {
	var read recordReader
	record := recordValue(&read, value)
	text, _ := read.field(record, "text").(string)
	rawFont := read.field(record, "font")
	if read.err != nil {
		return ExpectedGlyph{}, read.err
	}
	glyph := nativeFontInput(record, rawFont)
	glyph.Text = text
	if _, present := record["baseline_sp"]; present {
		base, err := readCoordinates(record, "baseline_sp", 2)
		if err != nil {
			return ExpectedGlyph{}, err
		}
		glyph.BaselineSP = [2]float64(base)
	}
	glyph.WidthSP = readOptionalNumber(&read, record, "width_sp")
	glyph.SizeSP = readOptionalNumber(&read, record, "size_sp")
	if read.err != nil {
		return ExpectedGlyph{}, read.err
	}
	projected, err := ProjectGlyph(glyph, fonts)
	if err != nil {
		return ExpectedGlyph{}, err
	}
	if glyph.InvalidFont {
		return ExpectedGlyph{}, refusal("expected a string, got %T", rawFont)
	}
	return projected, nil
}

func readOptionalNumber(read *recordReader, record map[string]any, key string) float64 {
	if value, present := record[key]; present {
		number, ok := canonjson.AsNumber(value)
		if !ok && read.err == nil {
			read.err = refusal("expected a number, got %T", value)
		}
		return number
	}
	return 0
}

func nativeFontInput(record map[string]any, rawFont any) NativeGlyphInput {
	font, named := rawFont.(string)
	slot, hasSlot := record["slot"]
	number, valid := slot.(int64)
	return NativeGlyphInput{Font: font, InvalidFont: !named, HasSlot: hasSlot, Slot: number, InvalidSlot: hasSlot && !valid}
}
