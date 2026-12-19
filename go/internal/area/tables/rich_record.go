package tables

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// DecodeGridSpan reads a published table span. Projection checks geometry
// separately, so this adapter can also read grids with extension fields.
func DecodeGridSpan(raw map[string]any) (_ *Span, err error) {
	defer stagefail.Recover(&err)
	if raw["type"] != "table_grid" {
		fail("expected a table_grid span")
	}
	asMap(raw["grid"])
	return decodeSpan(cloneRecord(raw)), nil
}

func (g *RichGrid) bindRecord(c *recordCodec) {
	required(c, "schema_version", &g.SchemaVersion, scalarType[string]())
	required(c, "row_count", &g.RowCount, scalarType[int64]())
	required(c, "column_count", &g.ColumnCount, scalarType[int64]())
	required(c, "cells", &g.Cells, arrayType(objectType[GridCell]()))
	bindFlagged(c, "column_widths_sp", &g.ColumnWidthsSP, g.HasColumnWidths, integerArrayType())
	bindFlagged(c, "width_sp", &g.WidthSP, g.HasWidthSP, integerType())
	bindField(c, "native_fragments", &g.NativeFragments, g.NativeFragments != nil, arrayType(objectType[NativeFragment]()))
	field(c, "native_table", &g.NativeTable, g.NativeTable != nil)
	field(c, "source_version", &g.SourceVersion, g.SourceVersion != "")
	bindFlagged(c, "sections", &g.Sections, g.HasSections, sectionsType())
	fieldFlagged(c, "native_preamble", &g.NativePreamble, g.HasNativePreamble)
	bindField(c, "vrules", &g.VRules, len(g.VRules) > 0, int64SliceType())
	bindField(c, "rule_width_sp", &g.RuleWidthSP, g.RuleWidthSP != nil, pointerType(scalarType[int64]()))
	bindField(c, "double_rule_sep_sp", &g.DoubleRuleSepSP, g.DoubleRuleSepSP != nil, pointerType(scalarType[int64]()))
	bindField(c, "booktabs_rules", &g.BooktabsRules, g.BooktabsRules != nil, booktabsRulesType())
	bindField(c, "body_rows", &g.BodyRows, g.BodyRows != nil, integerArrayType())
	bindField(c, "header_rows", &g.HeaderRows, g.HeaderRows != nil, integerArrayType())
	bindField(c, "footer_rows", &g.FooterRows, g.FooterRows != nil, integerArrayType())
	bindField(c, "declared_header_rows", &g.DeclaredHeaderRows, len(g.DeclaredHeaderRows) > 0, integerArrayType())
	if c.read {
		g.HasColumnWidths = c.fields.present["column_widths_sp"]
		g.HasSections = c.fields.present["sections"]
		g.HasWidthSP = c.hasField("width_sp")
		g.HasNativePreamble = c.hasField("native_preamble")
	}
}

func (g *GridCell) bindRecord(c *recordCodec) {
	projected := c.fields.present == nil
	required(c, "id", &g.ID, scalarType[string]())
	required(c, "row", &g.Row, scalarType[int64]())
	required(c, "column", &g.Column, scalarType[int64]())
	required(c, "rowspan", &g.Rowspan, scalarType[int64]())
	required(c, "colspan", &g.Colspan, scalarType[int64]())
	field(c, "alignment", &g.Alignment, projected || g.Alignment != "")
	field(c, "vertical_align", &g.VerticalAlign, projected || g.VerticalAlign != nil)
	bindField(c, "width_sp", &g.WidthSP, projected || g.WidthSP != nil, integerType())
	bindField(c, "height_sp", &g.HeightSP, projected || g.HeightSP != nil, integerType())
	bindField(c, "depth_sp", &g.DepthSP, projected || g.DepthSP != nil, integerType())
	field(c, "wrap", &g.Wrap, projected || g.Wrap)
	field(c, "padding_sp", &g.PaddingSP, projected || g.PaddingSP != nil)
	field(c, "role", &g.Role, projected || g.Role != "")
	fieldFlagged(c, "source_cell", &g.SourceCell, g.HasSourceCell)
	bindField(c, "decimal_fraction", &g.DecimalFraction, g.DecimalFraction != nil, pointerType(scalarType[string]()))
	field(c, "fill", &g.Fill, g.Fill != "")
	required(c, "content", &g.Content, arrayType(spanType()))
	bindField(c, "lists", &g.Lists, len(g.Lists) > 0, arrayType(objectType[CellList]()))
	bindField(c, tablemodel.BlocksKey, &g.Blocks, len(g.Blocks) > 0, arrayType(objectType[CellBlock]()))
	if c.read {
		g.HasSourceCell = c.hasField("source_cell")
	}
}

func spanType() wireType[*Span] {
	return wireType[*Span]{decode: func(raw any) *Span { return decodeSpan(asMap(raw)) },
		encode: func(span *Span) any { return spanToMap(span) }}
}

func (l *CellList) bindRecord(c *recordCodec) {
	required(c, "type", &l.Type, scalarType[string]())
	required(c, "entity", &l.Entity, scalarType[int64]())
	fieldFlagged(c, "item", &l.Item, l.HasItem)
	required(c, "items", &l.Items, arrayType(objectType[CellListItem]()))
	if c.read {
		l.HasItem = c.hasField("item")
	}
}

func (i *CellListItem) bindRecord(c *recordCodec) {
	required(c, "entity", &i.Entity, scalarType[int64]())
	required(c, "start", &i.Start, scalarType[int64]())
	required(c, "end", &i.End, scalarType[int64]())
}

func (b *CellBlock) bindRecord(c *recordCodec) {
	required(c, "type", &b.Type, scalarType[string]())
	extent := [2]int64{b.Start, b.End}
	required(c, "range", &extent, wireType[[2]int64]{
		decode: func(raw any) [2]int64 {
			list := asList(raw)
			if len(list) != 2 {
				fail("expected two indices for a cell block range")
			}
			return [2]int64{asInt(list[0]), asInt(list[1])}
		},
		encode: func(r [2]int64) any { return []any{r[0], r[1]} },
	})
	field(c, "list", &b.List, b.List != "")
	fieldFlagged(c, "caption", &b.Caption, b.HasCaption)
	bindField(c, "children", &b.Children, b.Children != nil, arrayType(objectType[CellBlock]()))
	if c.read {
		b.Start, b.End, b.HasCaption = extent[0], extent[1], c.hasField("caption")
	}
}

func int64SliceType() wireType[[]int64] {
	return wireType[[]int64]{
		decode: func(raw any) []int64 {
			list := asList(raw)
			out := make([]int64, len(list))
			for i, item := range list {
				out[i] = asInt(item)
			}
			return out
		},
		encode: func(values []int64) any {
			out := make([]any, len(values))
			for i, value := range values {
				out[i] = value
			}
			return out
		},
	}
}

func booktabsRulesType() wireType[*tablemodel.BooktabsRules] {
	return wireType[*tablemodel.BooktabsRules]{
		decode: func(raw any) *tablemodel.BooktabsRules {
			if raw == nil {
				return nil
			}
			return tablemodel.DecodeBooktabsRules(asMap(raw))
		},
		encode: func(rules *tablemodel.BooktabsRules) any {
			if rules == nil {
				return nil
			}
			out := map[string]any{}
			setIf(out, "heavy_rule_width_sp", *ptrOrZero(rules.HeavyRuleWidthSP), rules.HeavyRuleWidthSP != nil)
			setIf(out, "light_rule_width_sp", *ptrOrZero(rules.LightRuleWidthSP), rules.LightRuleWidthSP != nil)
			setIf(out, "cmidrule_width_sp", *ptrOrZero(rules.CmidRuleWidthSP), rules.CmidRuleWidthSP != nil)
			return out
		},
	}
}

func ptrOrZero(p *int64) *int64 {
	if p == nil {
		return new(int64(0))
	}
	return p
}

func sectionsType() wireType[map[string][]any] {
	return wireType[map[string][]any]{
		decode: func(raw any) map[string][]any {
			record := asMap(raw)
			sections := make(map[string][]any, len(record))
			for role, indices := range record {
				if indices == nil {
					sections[role] = nil
					continue
				}
				sections[role] = integerArrayType().decode(indices)
			}
			return sections
		},
		encode: func(sections map[string][]any) any {
			record := make(map[string]any, len(sections))
			for role, indices := range sections {
				if indices == nil {
					record[role] = nil
					continue
				}
				record[role] = indices
			}
			return record
		},
	}
}
