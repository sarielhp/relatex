package pdfpaint

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fontbinding"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func lookupFail(message string) { panic(stagefail.Failure{Message: message, Lookup: true}) }

func raiseArgument(format string, args ...any) { stagefail.RaiseArgument(format, args...) }

func stripText(s string) string { return strings.Trim(s, " \t\n\v\f\r\x00") }

func toInt(s string) int64 { return rubynum.ToI(s) }

func mapGet(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func expect[T any](v any, label string) T {
	out, ok := v.(T)
	if !ok {
		fail("expected %s, got %T", label, v)
	}
	return out
}

func expectMap(v any) map[string]any { return expect[map[string]any](v, "an object") }
func expectList(v any) []any         { return expect[[]any](v, "an array") }
func expectStr(v any) string         { return expect[string](v, "a string") }
func expectInt(v any) int64          { return expect[int64](v, "an integer") }

// rescueArgument turns an ArgumentError or lookup Failure into a Failure with prefix; others continue.
func rescueArgument(prefix string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	if failure, ok := recovered.(stagefail.ArgumentError); ok {
		panic(stagefail.Failure{Message: prefix + failure.Message})
	}
	if failure, ok := recovered.(stagefail.Failure); ok && failure.Lookup {
		panic(stagefail.Failure{Message: prefix + failure.Message})
	}
	panic(recovered)
}

// rescueFailure turns a stagefail.Failure panic into ok = false.
func rescueFailure(ok *bool) {
	recovered := recover()
	if recovered == nil {
		return
	}
	if _, isFailure := recovered.(stagefail.Failure); !isFailure {
		panic(recovered)
	}
	*ok = false
}

// rescueClassicMatch turns a non-lookup stagefail.Failure into *result = nil.
func rescueClassicMatch(result **ClassicMatch) {
	recovered := recover()
	if recovered == nil {
		return
	}
	if failure, ok := recovered.(stagefail.Failure); !ok || failure.Lookup {
		panic(recovered)
	}
	*result = nil
}

func textProofToMap(proof TextPaintProof) map[string]any {
	paint := map[string]any{
		"pages":         proof.Pages,
		"glyphs":        proof.Glyphs,
		"status":        proof.Status,
		"pdf_sha256":    proof.PDFSHA256,
		"helper_sha256": proof.HelperSHA256,
		"trace_sha256":  proof.TraceSHA256,
		"color":         proof.Color,
	}
	if proof.SchemaVersion != "" {
		paint["schema_version"] = proof.SchemaVersion
		paint["group_profile"] = proof.GroupProfile
	}
	if proof.Canvas != "" {
		paint["canvas"] = proof.Canvas
	}
	if len(proof.Inks) > 0 {
		paint["inks"] = canonjson.Strings(proof.Inks)
	}
	if len(proof.Backdrops) > 0 {
		drops := make([]any, len(proof.Backdrops))
		for i, b := range proof.Backdrops {
			drops[i] = map[string]any{"ink": b.Ink, "fill": b.Fill, "text": b.Text}
		}
		paint["backdrops"] = drops
	}
	return paint
}

func writeTextProofJSON(path string, proof TextPaintProof) {
	fontbinding.WriteJSON(path, textProofToMap(proof))
}

func writeClassicMatchJSON(path string, match *ClassicMatch) {
	fontbinding.WriteJSON(path, classicMatchToMap(match))
}

func classicMatchToMap(match *ClassicMatch) map[string]any {
	return map[string]any{
		"rules":            match.Rules,
		"glyphs":           match.Glyphs,
		"maximum_error_bp": match.MaximumErrorBP,
	}
}

func decodePaintTables(root string, reading, document map[string]any) ([]TableEntry, error) {
	sources := map[any]sourcePage{}
	rawBlocks := expectList(mapGet(reading, "blocks"))
	blocks := make([]any, len(rawBlocks))
	copy(blocks, rawBlocks)
	for _, note := range expectList(mapGet(expectMap(mapGet(reading, "notes")), "notes")) {
		blocks = append(blocks, expectList(mapGet(expectMap(note), "blocks"))...)
	}
	for _, block := range blocks {
		record := expectMap(block)
		id := mapGet(record, "id")
		sources[id] = readSourcePage(record)
	}
	nodes := expectMap(mapGet(document, "nodes"))
	result := []TableEntry{}
	for _, id := range expectList(mapGet(document, "block_order")) {
		node := expectMap(mapGet(nodes, expectStr(id)))
		for _, item := range expectList(mapGet(node, "content")) {
			span := expectMap(item)
			if span["type"] != "table_grid" {
				continue
			}
			table, err := decodePaintTable(root, span, node, sources)
			if err != nil {
				return nil, err
			}
			result = append(result, table)
		}
	}
	return result, nil
}

// Only a classic table consumes its source block's page. Unused blocks and
// earlier occurrences of an inspection key can have any page inventory.
type sourcePage struct {
	number int64
	err    error
}

func readSourcePage(record map[string]any) (page sourcePage) {
	defer stagefail.Recover(&page.err)
	pages := expectList(mapGet(record, "pages"))
	if len(pages) != 1 {
		return sourcePage{err: stagefail.Failure{Message: "PDF paint requires a table on one page"}}
	}
	return sourcePage{number: expectInt(pages[0])}
}

func decodePaintTable(root string, span, node map[string]any, sources map[any]sourcePage) (TableEntry, error) {
	gridValue := mapGet(span, "grid")
	table := TableEntry{ID: expectStr(mapGet(span, "id")), Rich: paintmodel.RichGrid(gridValue), root: root}
	if !table.Rich {
		key := mapGet(expectMap(mapGet(node, "provenance")), "inspection_key")
		source, ok := sources[key]
		if !ok {
			lookupFail(fmt.Sprintf("key not found: %q", slotText(key)))
		}
		if source.err != nil {
			return TableEntry{}, source.err
		}
		table.Page = source.number
	}
	rawGrid := expectMap(gridValue)
	digest, err := paintmodel.DigestOf(gridValue)
	if err != nil {
		return TableEntry{}, err
	}
	ink, err := paintmodel.ReadGridInk(gridValue)
	if err != nil {
		return TableEntry{}, err
	}
	table.Color, err = ink.Color()
	if err != nil {
		return TableEntry{}, err
	}
	table.GridSHA256, table.Inks = digest, ink.Inks()
	if table.Rich {
		table.Fragments = decodeNativeFragments(rawGrid)
	} else {
		table.classicGrid = snapshotGrid(rawGrid)
	}
	return table, nil
}

func snapshotGrid(grid map[string]any) map[string]any {
	cloned := maps.Clone(grid)
	for key, value := range cloned {
		cloned[key] = snapshotGridValue(value)
	}
	return cloned
}

func snapshotGridValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		return snapshotGrid(v)
	case []any:
		items := slices.Clone(v)
		for i, item := range items {
			items[i] = snapshotGridValue(item)
		}
		return items
	default:
		return value
	}
}

func readClassicGrid(root string, raw map[string]any) (_ *ClassicGrid, err error) {
	defer recoverPaintError(&err)
	grid, err := tablemodel.ReadClassicGrid(root, raw)
	if err != nil {
		return nil, err
	}
	rows := make([][]ClassicCell, len(grid.Rows))
	for rowIndex, row := range grid.Rows {
		cells := make([]ClassicCell, len(row))
		for column, cell := range row {
			borders := make([]ClassicBorder, len(cell.Borders))
			for i, border := range cell.Borders {
				borders[i] = ClassicBorder{
					X: spNumber(border.X), Width: spNumber(border.Width),
					Height: spNumber(border.Height), Depth: spNumber(border.Depth),
				}
			}
			cells[column] = ClassicCell{
				Text: cell.Text, WidthSP: spNumber(cell.WidthSP),
				HeightSP: spNumber(cell.HeightSP), DepthSP: spNumber(cell.DepthSP), Borders: borders,
			}
		}
		rows[rowIndex] = cells
	}
	horizontal := make([]ClassicHorizBorder, len(grid.HorizontalBorders))
	for i, border := range grid.HorizontalBorders {
		horizontal[i] = ClassicHorizBorder{
			AfterRow: expectInt(border.AfterRow), Width: spNumber(border.Width), Height: spNumber(border.Height),
		}
	}
	return &ClassicGrid{Rows: rows, HorizontalBorders: horizontal}, nil
}

func slotText(value any) string {
	switch value := value.(type) {
	case int64:
		return strconv.FormatInt(value, 10)
	case nil:
		return ""
	default:
		return expectStr(value)
	}
}

func paintNumber(record map[string]any, key string) float64 {
	value := mapGet(record, key)
	number, ok := canonjson.AsNumber(value)
	if !ok {
		fail("undefined method '-' for %T", value)
	}
	return number
}

func spNumber(value any) float64 {
	number, ok := canonjson.AsNumber(value)
	if !ok {
		fail("undefined method '+' for %T", value)
	}
	return number
}

func decodeNativeFragments(grid map[string]any) []NativeFragment {
	rawFragments, _ := grid["native_fragments"].([]any)
	out := make([]NativeFragment, 0, len(rawFragments))
	for _, item := range rawFragments {
		f := expectMap(item)
		page := expectInt(mapGet(f, "page"))
		rawGlyphs := expectList(mapGet(f, "glyphs"))
		glyphs := make([]paintmodel.NativeGlyphInput, len(rawGlyphs))
		for i, gVal := range rawGlyphs {
			glyphs[i] = decodeNativeGlyphInput(expectMap(gVal))
		}
		rawRules := expectList(mapGet(f, "rules"))
		rules := make([]NativeRuleInput, len(rawRules))
		for i, rVal := range rawRules {
			rules[i] = decodeNativeRuleInput(expectMap(rVal))
		}
		rawRows := expectList(mapGet(f, "rows"))
		rows := make([]NativeRowInput, len(rawRows))
		for i, rowVal := range rawRows {
			rows[i] = decodeNativeRowInput(expectMap(rowVal))
		}
		out = append(out, NativeFragment{
			Page:   page,
			Glyphs: glyphs,
			Rules:  rules,
			Rows:   rows,
		})
	}
	return out
}

func decodeNativeGlyphInput(g map[string]any) paintmodel.NativeGlyphInput {
	textVal := mapGet(g, "text")
	text, _ := textVal.(string)
	fontVal := mapGet(g, "font")
	font, okFont := fontVal.(string)
	base := geometry.Numbers(expectList(mapGet(g, "baseline_sp")), 2)
	width, okW := canonjson.AsNumber(mapGet(g, "width_sp"))
	if !okW {
		fail("expected a number, got %T", g["width_sp"])
	}
	size, okS := canonjson.AsNumber(mapGet(g, "size_sp"))
	if !okS {
		fail("expected a number, got %T", g["size_sp"])
	}
	color, hasColor := g["color"].(string)
	cell, hasCell := g["cell"].(int64)
	input := paintmodel.NativeGlyphInput{
		Text: text,

		Font:        font,
		InvalidFont: !okFont,

		BaselineSP: [2]float64{base[0], base[1]},
		WidthSP:    width,
		SizeSP:     size,

		Color:    color,
		HasColor: hasColor,
		Cell:     cell,
		HasCell:  hasCell,
	}
	if slot, hasSlot := g["slot"]; hasSlot {
		input.HasSlot = true
		if n, isInt := slot.(int64); isInt {
			input.Slot = n
		} else {
			input.InvalidSlot = true
			input.Slot = -1
		}
	}
	return input
}

func decodeNativeRuleInput(r map[string]any) NativeRuleInput {
	vals := geometry.Numbers(expectList(mapGet(r, "rect_sp")), 4)
	color, _ := r["color"].(string)
	return NativeRuleInput{
		RectSP:   [4]float64{vals[0], vals[1], vals[2], vals[3]},
		Color:    color,
		HasOwner: r["owner"] != nil,
		HasSlot:  r["slot"] != nil,
	}
}

func decodeNativeRowInput(row map[string]any) NativeRowInput {
	origin := geometry.Numbers(expectList(mapGet(row, "origin_sp")), 2)
	height := paintNumber(row, "height")
	depth := paintNumber(row, "depth")
	rawCells := expectList(mapGet(row, "cells"))
	cells := make([]NativeCellBox, len(rawCells))
	for i, cVal := range rawCells {
		c := expectMap(cVal)
		cells[i] = NativeCellBox{
			Left:  paintNumber(c, "left"),
			Width: paintNumber(c, "width"),
		}
	}
	return NativeRowInput{
		OriginSP: [2]float64{origin[0], origin[1]},
		Height:   height,
		Depth:    depth,
		Cells:    cells,
	}
}

type stageResult struct {
	exit    int64
	hasExit bool
	timeout bool
}

func runCommandAndReceipt(arguments []string, workdir, logPath, receiptPath string, timeout time.Duration) stageResult {
	stage := command.Run(arguments, workdir, logPath, timeout, nil)
	fontbinding.WriteJSON(receiptPath, stage)
	exit, hasExit := stage["exit"].(int64)
	return stageResult{exit: exit, hasExit: hasExit, timeout: stage["timeout"] == true}
}

type qpdfFontDict struct {
	Subtype        string          `json:"/Subtype"`
	BaseFont       string          `json:"/BaseFont"`
	ToUnicode      *string         `json:"/ToUnicode"`
	Encoding       json.RawMessage `json:"/Encoding"`
	FontDescriptor *string         `json:"/FontDescriptor"`
}

type qpdfDescriptorDict struct {
	FontFile string `json:"/FontFile"`
}

type qpdfStreamLength struct {
	Length1 *int64 `json:"/Length1"`
}

// fontRow decodes a Type1 font object of the inventory: its typed dictionary and base font name.
func fontRow(reference string, obj qpdfObject) (qpdfFontDict, bool) {
	if !paintmodel.ObjectRef.MatchString(reference) || len(obj.Value) == 0 {
		return qpdfFontDict{}, false
	}
	var font qpdfFontDict
	if err := json.Unmarshal(obj.Value, &font); err != nil {
		return qpdfFontDict{}, false
	}
	if font.Subtype != "/Type1" || font.BaseFont == "" {
		return qpdfFontDict{}, false
	}
	return font, true
}

func fetchObject(inventory objects, reference string) qpdfObject {
	value, ok := inventory.Get(reference)
	if !ok {
		lookupFail("key not found: " + strconv.Quote(reference))
	}
	return value
}

// cmapStream is the font's ToUnicode stream data (base64).
func cmapStream(inventory objects, font qpdfFontDict) string {
	if font.ToUnicode == nil {
		fail("PDF font has no ToUnicode map")
	}
	obj := fetchObject(inventory, "obj:"+*font.ToUnicode)
	if obj.Stream == nil {
		lookupFail(`key not found: "stream"`)
	}
	if obj.Stream.Data == nil {
		lookupFail(`key not found: "data"`)
	}
	return *obj.Stream.Data
}

func collectFaces(inventory objects, name string, aliased bool) []FontFace {
	result := []FontFace{}
	for _, reference := range inventory.Keys() {
		if !paintmodel.ObjectRef.MatchString(reference) || !inventory.mentions(reference, []byte(`"/Type1"`)) {
			continue
		}
		row, _ := inventory.Get(reference)
		font, ok := fontRow(reference, row)
		if !ok || paintmodel.FontName(strings.TrimPrefix(font.BaseFont, "/")) != name {
			continue
		}
		data := cmapStream(inventory, font)
		encoding := resolveFontEncoding(inventory, font, aliased)
		result = append(result, FontFace{
			Reference:      reference,
			PostScriptName: strings.TrimPrefix(font.BaseFont, "/"),
			CMap:           data,
			Encoding:       encoding,
		})
	}
	return result
}

func resolveFontEncoding(inventory objects, font qpdfFontDict, aliased bool) json.RawMessage {
	raw := font.Encoding
	if len(raw) > 0 {
		var ref string
		if json.Unmarshal(raw, &ref) == nil && strings.HasSuffix(ref, " R") {
			raw = fetchObject(inventory, "obj:"+ref).Value
		}
	} else if aliased {
		return builtInEncoding(inventory, font)
	}
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	decoded, err := canonjson.Decode(bytes.NewReader(raw))
	if err != nil {
		fail("%v", err)
	}
	encoded, err := canonjson.Marshal(decoded)
	if err != nil {
		fail("%v", err)
	}
	return encoded
}

func builtInEncoding(inventory objects, font qpdfFontDict) json.RawMessage {
	if font.FontDescriptor == nil {
		return json.RawMessage("null")
	}
	var desc qpdfDescriptorDict
	if err := json.Unmarshal(fetchObject(inventory, "obj:"+*font.FontDescriptor).Value, &desc); err != nil || desc.FontFile == "" {
		return json.RawMessage("null")
	}
	obj := fetchObject(inventory, "obj:"+desc.FontFile)
	if obj.Stream == nil || obj.Stream.Data == nil {
		return json.RawMessage("null")
	}
	var meta qpdfStreamLength
	_ = json.Unmarshal(obj.Stream.Dict, &meta)
	data, err := base64.StdEncoding.DecodeString(*obj.Stream.Data)
	if meta.Length1 == nil || err != nil || *meta.Length1 <= 0 || *meta.Length1 > int64(len(data)) {
		return json.RawMessage("null")
	}
	encoded, err := json.Marshal(map[string]string{paintmodel.BuiltInKey: base64.StdEncoding.EncodeToString(data[:*meta.Length1])})
	if err != nil {
		fail("%v", err)
	}
	return encoded
}

func fragmentMatchToMap(m FragmentMatch, page int64, trace string) map[string]any {
	glyphList := make([]any, len(m.GlyphBindings))
	for i, b := range m.GlyphBindings {
		glyphList[i] = map[string]any{
			"native": b.Native,
			"pdf": map[string]any{
				"id":       b.PDF.ID,
				"text":     b.PDF.Text,
				"baseline": []any{b.PDF.Baseline[0], b.PDF.Baseline[1]},
				"width":    b.PDF.Width,
				"font":     b.PDF.Font,
				"size":     b.PDF.Size,
				"safe":     b.PDF.Safe,
			},
		}
	}
	ruleList := make([]any, len(m.RuleBindings))
	for i, b := range m.RuleBindings {
		ruleList[i] = map[string]any{
			"native": b.Native,
			"pdf": map[string]any{
				"id":   b.PDF.ID,
				"rect": []any{b.PDF.Rect[0], b.PDF.Rect[1], b.PDF.Rect[2], b.PDF.Rect[3]},
				"safe": b.PDF.Safe,
			},
		}
	}
	return map[string]any{
		"page":                page,
		"trace_sha256":        trace,
		"glyphs":              m.Glyphs,
		"rules":               m.Rules,
		"origin_bp":           []any{m.OriginBP[0], m.OriginBP[1]},
		"position_model":      m.PositionModel,
		"maximum_error_bp":    m.MaximumErrorBP,
		"maximum_residual_bp": m.MaximumResidualBP,
		"glyph_bindings":      glyphList,
		"rule_bindings":       ruleList,
	}
}

func (p *TableProof) classicMap() map[string]any {
	tables := make([]any, len(p.Classic))
	for i, c := range p.Classic {
		tables[i] = map[string]any{
			"id":           c.ID,
			"page":         c.Page,
			"rules":        c.Rules,
			"glyphs":       c.Glyphs,
			"color":        c.Color,
			"grid_sha256":  c.GridSHA256,
			"trace_sha256": c.TraceSHA256,
		}
	}
	return map[string]any{
		"status":        "native_paint_verified",
		"qualified":     false,
		"pdf_sha256":    p.PDFSHA256,
		"helper_sha256": p.HelperSHA256,
		"tables":        tables,
	}
}

func (p *TableProof) richMap() (map[string]any, error) {
	tables := make([]any, len(p.Rich))
	for i, c := range p.Rich {
		frags := make([]any, len(c.Fragments))
		for j, fragment := range c.Fragments {
			frags[j] = fragment.record()
		}
		tables[i] = map[string]any{
			"id":          c.ID,
			"color":       c.Color,
			"grid_sha256": c.GridSHA256,
			"fragments":   frags,
		}
	}
	bindings, encodings, err := p.FontBindings.records(true)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"schema_version": paintmodel.RichVersion,
		"status":         "native_paint_verified",
		"qualified":      false,
		"pdf_sha256":     p.PDFSHA256,
		"helper_sha256":  p.HelperSHA256,
		"font_encodings": encodings,
		"font_bindings":  bindings,
		"tables":         tables,
	}, nil
}

func (f PageFragment) record() map[string]any {
	if f.Rich != nil {
		return fragmentMatchToMap(*f.Rich, f.Page, f.TraceSHA256)
	}
	record := classicMatchToMap(&f.Classic)
	record["page"], record["trace_sha256"] = f.Page, f.TraceSHA256
	return record
}
