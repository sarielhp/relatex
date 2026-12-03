package tables

import (
	"maps"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stylemodel"

	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// ClassicGrid is the published grid of a classic alignment.
type ClassicGrid struct {
	Preamble          string
	WidthSP           any
	Rows              [][]*classicCellRecord
	HorizontalBorders []*classicHorizontalBorder
	recordFields
}

type classicCellRecord struct {
	Text     string
	WidthSP  any
	HeightSP any
	DepthSP  any
	FontSize any
	Borders  []*classicVerticalBorder
	Runs     []*classicRun
	recordFields
}

type classicVerticalBorder struct {
	tablemodel.VerticalBorder
	recordFields
}

type classicHorizontalBorder struct {
	tablemodel.HorizontalBorder
	recordFields
}

type classicRun struct {
	Text  string
	Style any
	recordFields
}

func (g *ClassicGrid) bindRecord(c *recordCodec) {
	required(c, "preamble", &g.Preamble, scalarType[string]())
	required(c, "width_sp", &g.WidthSP, integerType())
	required(c, "rows", &g.Rows, arrayType(arrayType(objectType[classicCellRecord]())))
	required(c, "horizontal_borders", &g.HorizontalBorders, arrayType(objectType[classicHorizontalBorder]()))
}

func (r *classicCellRecord) bindRecord(c *recordCodec) {
	required(c, "text", &r.Text, scalarType[string]())
	required(c, "width_sp", &r.WidthSP, integerType())
	required(c, "height_sp", &r.HeightSP, integerType())
	required(c, "depth_sp", &r.DepthSP, integerType())
	required(c, "font_size_sp", &r.FontSize, integerType())
	required(c, "borders", &r.Borders, arrayType(objectType[classicVerticalBorder]()))
	bindField(c, "runs", &r.Runs, r.Runs != nil, arrayType(objectType[classicRun]()))
}

func (b *classicVerticalBorder) bindRecord(c *recordCodec) {
	coordinate := borderCoordinateType(c)
	required(c, "x", &b.X, coordinate)
	bindBorderExtent(c, &b.Width, &b.Height, &b.Depth, coordinate)
}

func (b *classicHorizontalBorder) bindRecord(c *recordCodec) {
	coordinate := borderCoordinateType(c)
	required(c, "after_row", &b.AfterRow, coordinate)
	bindBorderExtent(c, &b.Width, &b.Height, &b.Depth, coordinate)
}

func bindBorderExtent(c *recordCodec, width, height, depth *any, wire wireType[any]) {
	required(c, "width", width, wire)
	required(c, "height", height, wire)
	required(c, "depth", depth, wire)
}

// nativeBorderType reads a rich collector border, whose coordinates may be fractional.
func nativeBorderType() wireType[*classicVerticalBorder] {
	return wireType[*classicVerticalBorder]{
		decode: func(raw any) *classicVerticalBorder {
			obj := new(classicVerticalBorder)
			fields := obj.recordExtras()
			fields.extra = maps.Clone(asMap(raw))
			fields.present = make(map[string]bool)
			fields.nulls = make(map[string]bool)
			obj.bindRecord(&recordCodec{fields: fields, record: fields.extra, read: true, native: true})
			return obj
		},
		encode: func(obj *classicVerticalBorder) any { return encodeObject(obj) },
	}
}

func borderCoordinateType(c *recordCodec) wireType[any] {
	if c.native {
		return numberType()
	}
	return integerType()
}

func (b *classicVerticalBorder) clone() *classicVerticalBorder {
	cp := *b
	cp.recordFields = cloneFields(b.recordFields)
	return &cp
}

func (b *classicHorizontalBorder) clone() *classicHorizontalBorder {
	cp := *b
	cp.recordFields = cloneFields(b.recordFields)
	return &cp
}

func (r *classicRun) bindRecord(c *recordCodec) {
	required(c, "text", &r.Text, scalarType[string]())
	field(c, "style", &r.Style, r.Style != nil)
}

func integerType() wireType[any] {
	return wireType[any]{
		decode: func(value any) any {
			if !canonjson.IsInt(value) {
				fail("expected an integer, got %T", value)
			}
			return value
		},
		encode: func(value any) any { return value },
	}
}

// numberType preserves a rich coordinate as written: an int64, a canonical integer
// beyond int64, or a float.
func numberType() wireType[any] {
	return wireType[any]{
		decode: func(value any) any {
			if _, ok := canonjson.AsNumber(value); !ok {
				fail("expected a number, got %T", value)
			}
			return value
		},
		encode: func(value any) any { return value },
	}
}

func validateClassicShape(root string, grid *ClassicGrid) {
	if err := tablemodel.ValidateGridRecord(root, encodeObject(grid), nil); err != nil {
		panic(err)
	}
}

type classicSnapshot struct {
	preamble string
	width    int64
	rows     []classicEvidenceRow
	borders  []*classicHorizontalBorder
}

type classicEvidenceRow struct {
	width  int64
	height int64
	depth  int64
	cells  []classicEvidenceCell
}

type classicEvidenceCell struct {
	width   int64
	height  int64
	depth   int64
	font    int64
	borders []*classicVerticalBorder
	runs    []classicSlotRange
}

type classicSlotRange struct {
	owner any
	first int64
	last  int64
}

func readClassicEvidence(root string, m map[string]any) (_ classicSnapshot, err error) {
	defer schema.Recover(&err)
	schema.Validate(m, tablemodel.Contract(root, "table-grid-evidence.schema.json"), "$")
	return classicSnapshot{
		preamble: asString(m["preamble"]), width: asInt(m["width"]),
		rows:    mapArray(asList(m["rows"]), decodeClassicEvidenceRow),
		borders: mapArray(asList(m["horizontal_borders"]), objectType[classicHorizontalBorder]().decode),
	}, nil
}

func decodeClassicEvidenceRow(raw any) classicEvidenceRow {
	m := asMap(raw)
	return classicEvidenceRow{
		width: asInt(m["width"]), height: asInt(m["height"]), depth: asInt(m["depth"]),
		cells: mapArray(asList(m["cells"]), decodeClassicEvidenceCell),
	}
}

func decodeClassicEvidenceCell(raw any) classicEvidenceCell {
	m := asMap(raw)
	return classicEvidenceCell{
		width: asInt(m["width"]), height: asInt(m["height"]), depth: asInt(m["depth"]), font: asInt(m["font_size"]),
		borders: mapArray(asList(m["borders"]), objectType[classicVerticalBorder]().decode),
		runs: mapArray(asList(m["runs"]), func(value any) classicSlotRange {
			run := asMap(value)
			return classicSlotRange{owner: run["owner"], first: asInt(run["first"]), last: asInt(run["last"])}
		}),
	}
}

func spanRunWithoutType(sp *Span) *classicRun {
	fields := maps.Clone(sp.publishedFields())
	delete(fields, "type")
	text := sp.Text
	if value, ok := fields["text"]; ok && !sp.HasText {
		text = asString(value)
	}
	delete(fields, "text")
	style := fields["style"]
	if sp.style != nil {
		style = stylemodel.StyleToMap(*sp.style)
	}
	if style != nil {
		delete(fields, "style")
	}
	return &classicRun{Text: text, Style: style, recordFields: recordFields{extra: fields}}
}
