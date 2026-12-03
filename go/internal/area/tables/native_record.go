package tables

import (
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func (f *NativeFragment) bindRecord(c *recordCodec) {
	projected := c.fields.present == nil
	field(c, "page", &f.Page, projected || f.Page != nil)
	bindNativeArray(c, "rows", &f.Rows, projected || f.Rows != nil, objectType[NativeRow]())
	bindNativeArray(c, "glyphs", &f.Glyphs, projected || f.Glyphs != nil, glyphType())
	bindNativeArray(c, "rules", &f.Rules, projected || f.Rules != nil, objectType[NativeRule]())
}

func (r *NativeRow) bindRecord(c *recordCodec) {
	generated := c.fields.present == nil
	field(c, "table", &r.Table, generated || r.Table != nil)
	field(c, "page", &r.Page, generated || r.Page != nil)
	field(c, "logical_row", &r.LogicalRow, generated || r.LogicalRow != nil)
	field(c, "origin_sp", &r.OriginSP, generated || r.OriginSP != nil)
	field(c, "width", &r.Width, generated || r.Width != nil)
	field(c, "height", &r.Height, generated || r.Height != nil)
	field(c, "depth", &r.Depth, generated || r.Depth != nil)
	field(c, "preamble", &r.Preamble, !generated && r.HasPreamble)
	field(c, "blank_fills", &r.BlankFills, !generated && r.BlankFills != 0)
	field(c, "noalign", &r.Noalign, r.Noalign)
	bindField(c, "row", &r.RowIndex, generated || r.inFragment || r.RowIndex != nil, pointerType(scalarType[int64]()))
	bindNativeArray(c, "cells", &r.Cells, !generated && r.Cells != nil, objectType[NativeRowCell]())
	if c.read {
		r.HasPreamble = c.hasField("preamble")
	}
}

func (r *NativeRowCell) bindRecord(c *recordCodec) {
	field(c, "cell", &r.Cell, r.Cell != nil)
	fieldFlagged(c, "left", &r.Left, r.HasLeft)
	fieldFlagged(c, "width", &r.Width, r.HasWidth)
	field(c, "height", &r.Height, r.Height != nil)
	field(c, "depth", &r.Depth, r.Depth != nil)
	field(c, "font_size", &r.FontSize, r.FontSize != nil)
	fieldFlagged(c, "glyphs", &r.Glyphs, r.HasGlyphs)
	fieldFlagged(c, "rules", &r.Rules, r.HasRules)
	field(c, "unowned_glyphs", &r.UnownedGlyphs, r.UnownedGlyphs != nil)
	field(c, "unowned_rules", &r.UnownedRules, r.UnownedRules != nil)
	field(c, "layout_glyphs", &r.LayoutGlyphs, r.LayoutGlyphs != nil)
	field(c, "graphic_ink", &r.GraphicInk, r.GraphicInk != nil)
	field(c, "graphics", &r.Graphics, r.Graphics != nil)
	bindNativeArray(c, "borders", &r.Borders, r.Borders != nil, nativeBorderType())
	bindNativeArray(c, "runs", &r.Runs, r.HasRuns, valueType[CellRun]())
	if c.read {
		r.HasLeft, r.HasWidth = c.hasField("left"), c.hasField("width")
		r.HasGlyphs, r.HasRules = c.hasField("glyphs"), c.hasField("rules")
		r.HasRuns = c.fields.present["runs"]
	}
}

func (r *CellRun) bindRecord(c *recordCodec) {
	field(c, "owner", &r.Owner, r.Owner != nil)
	field(c, "first", &r.First, r.First != nil)
	field(c, "last", &r.Last, r.Last != nil)
}

func (r *NativeRule) bindRecord(c *recordCodec) {
	// A synthetic rule previously supplied only colour, geometry, and row membership.
	fieldFlagged(c, "owner", &r.Owner, r.HasOwner)
	fieldFlagged(c, "slot", &r.Slot, r.HasSlot)
	field(c, "width", &r.Width, false)
	field(c, "height", &r.Height, false)
	field(c, "depth", &r.Depth, false)
	field(c, "box_height", &r.BoxHeight, false)
	field(c, "box_depth", &r.BoxDepth, false)
	field(c, "box_kind", &r.BoxKind, false)
	field(c, "native_leader", &r.NativeLeader, false)
	field(c, "math", &r.Math, false)
	fieldFlagged(c, "in_row", &r.InRow, r.HasInRow)
	field(c, "rect_sp", &r.RectSP, r.RectSP != nil)
	fieldFlagged(c, "color", &r.Color, r.HasColor)
	field(c, "rule_style", &r.RuleStyle, r.RuleStyle != "")
	field(c, "dash_sp", &r.DashSP, r.DashSP != nil)
	field(c, "gap_sp", &r.GapSP, r.GapSP != nil)
	if c.read {
		r.HasOwner = c.hasField("owner")
		r.HasSlot = c.hasField("slot")
		r.HasInRow = c.hasField("in_row")
		r.HasColor = c.hasField("color")
	}
}

// Collector provenance names the original event. Fragment rules publish only
// the physical rule and its final ink, which projection resolves separately.
func decodeCollectorRule(raw map[string]any) *NativeRule {
	rule := decodeObject[NativeRule](cloneRecord(raw))
	rule.Table, rule.Page = rule.extra["table"], rule.extra["page"]
	rule.Cell, rule.HasCell = rule.extra["cell"]
	for _, name := range []string{"seq", "kind", "type", "source", "table", "page", "cell", "color"} {
		delete(rule.extra, name)
		delete(rule.present, name)
	}
	return rule
}

func (g *NativeGlyph) bindRecord(c *recordCodec) {
	generated := c.fields.present == nil
	field(c, "cell", &g.Cell, generated || g.Cell != nil)
	field(c, "text", &g.Text, generated || c.fields.present["text"])
	field(c, "size_sp", &g.SizeSP, generated || g.SizeSP != nil)
	field(c, "baseline_sp", &g.BaselineSP, generated || g.BaselineSP != nil)
	fieldFlagged(c, "width_sp", &g.WidthSP, g.HasWidth)
	if c.read {
		g.HasWidth = c.hasField("width_sp")
	}
}

func glyphType() wireType[NativeGlyph] {
	wire := valueType[NativeGlyph]()
	encode := wire.encode
	wire.decode = decodeCollectorGlyph
	wire.encode = func(g NativeGlyph) any {
		if g.decodedNull {
			return nil
		}
		return encode(g)
	}
	return wire
}

func decodeCollectorGlyph(raw any) NativeGlyph {
	if raw == nil {
		return NativeGlyph{decodedNull: true}
	}
	m := cloneRecord(asMap(raw))
	value, hasText := m["text"]
	if _, ok := value.(string); !ok {
		delete(m, "text")
		g := *decodeObject[NativeGlyph](m)
		g.Text = ojson.ToS(value)
		setIf(g.extra, "text", value, hasText)
		return g
	}
	return *decodeObject[NativeGlyph](m)
}

// Lua publishes empty evidence arrays as empty objects. Keep that spelling
// in a native fragment while projection treats the missing items as empty.
func bindNativeArray[T any](c *recordCodec, name string, dst *[]T, emit bool, item wireType[T]) {
	if c.read {
		if raw, ok := c.record[name].(map[string]any); ok && len(raw) == 0 {
			return
		}
	}
	bindField(c, name, dst, emit, arrayType(item))
}

// decodeGlyphs records the size of the collector's paint group. Lua can write
// an empty group as an object.
func (e *RichEvent) decodeGlyphs(raw any) {
	switch value := raw.(type) {
	case []any:
		e.Glyphs = mapArray(value, decodeCollectorGlyph)
	case map[string]any:
		e.glyphsOutsideList = len(value)
	case string:
		e.glyphsOutsideList = utf8.RuneCountInString(value)
	default:
		e.invalidGlyphs = "undefined method 'size' for " + tablemodel.Inspect(value)
	}
}

func cloneNativeRow(row *NativeRow) *NativeRow {
	cp := *row
	cp.OriginSP = cloneList(row.OriginSP)
	cp.Cells = mapArray(row.Cells, cloneNativeRowCell)
	cp.recordFields = cloneFields(row.recordFields)
	return &cp
}

func cloneNativeRowCell(cell *NativeRowCell) *NativeRowCell {
	cp := *cell
	cp.Glyphs = cloneValue(cell.Glyphs)
	cp.Rules = cloneValue(cell.Rules)
	cp.UnownedGlyphs = cloneValue(cell.UnownedGlyphs)
	cp.UnownedRules = cloneValue(cell.UnownedRules)
	cp.LayoutGlyphs = cloneValue(cell.LayoutGlyphs)
	cp.GraphicInk = cloneValue(cell.GraphicInk)
	cp.Graphics = cloneValue(cell.Graphics)
	cp.Borders = mapArray(cell.Borders, (*classicVerticalBorder).clone)
	cp.Runs = cloneCellRuns(cell.Runs)
	cp.recordFields = cloneFields(cell.recordFields)
	return &cp
}

func cloneCellRuns(runs []CellRun) []CellRun {
	if runs == nil {
		return nil
	}
	cloned := make([]CellRun, len(runs))
	for i, run := range runs {
		cloned[i] = run
		cloned[i].recordFields = cloneFields(run.recordFields)
	}
	return cloned
}

func cloneNativeGlyph(glyph NativeGlyph) NativeGlyph {
	cp := glyph
	cp.BaselineSP = cloneList(glyph.BaselineSP)
	cp.recordFields = cloneFields(glyph.recordFields)
	return cp
}

func cloneNativeRule(rule *NativeRule) *NativeRule {
	cp := *rule
	cp.RectSP = cloneList(rule.RectSP)
	cp.recordFields = cloneFields(rule.recordFields)
	return &cp
}

func cloneList(list []any) []any {
	if list == nil {
		return nil
	}
	cloned := make([]any, len(list))
	for i, value := range list {
		cloned[i] = cloneValue(value)
	}
	return cloned
}

func (e *RichEvent) paintedGlyphCount() int64 {
	if e.invalidGlyphs != "" {
		fail("%s", e.invalidGlyphs)
	}
	return int64(len(e.Glyphs) + e.glyphsOutsideList)
}
