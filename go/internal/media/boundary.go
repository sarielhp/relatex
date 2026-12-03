package media

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
)

// Graphics is GraphicEvidence: retained image slots bound to the native resources TeX loaded.
type Graphics struct {
	modern  *mediaGraphics
	sources map[any]map[string]any
	uses    map[any]map[string]any
	indices []any
	count   int
}

// NewGraphics is GraphicEvidence.new(records).
func NewGraphics(records []map[string]any) *Graphics {
	if stream.Enabled(records[0], "graphics-0.2") {
		return &Graphics{modern: newMediaGraphics(records)}
	}
	g := &Graphics{sources: map[any]map[string]any{}, uses: map[any]map[string]any{}}
	rows := []map[string]any{}
	for _, record := range records {
		if _, known := legacyFields[asString(record["code"])]; known && record["kind"] == "diagnostic" {
			rows = append(rows, record)
		}
	}
	if len(rows) > 0 && !stream.Enabled(records[0], "graphics-0.1") {
		stagefail.Fail("Graphic evidence requires its declared extension")
	}
	for _, row := range rows {
		if !sameKeys(row, legacyFields[mustStr(row, "code")]) || row["source"] != "graphics-def-luatex-png" {
			stagefail.Fail("Malformed graphic provenance")
		}
		if row["code"] == "graphic_source" {
			g.source(row)
		} else {
			g.use(row)
		}
	}
	return g
}

// Span is GraphicEvidence#span: the image span for a retained slot inside owner.
func (g *Graphics) Span(item, owner map[string]any) map[string]any {
	span, err := g.Image(DecodeImageItem(item), owner["seq"], hasField(owner, "seq"))
	if err != nil {
		panic(err)
	}
	return span.Record()
}

// Image resolves a retained image against its native resource.
func (g *Graphics) Image(item ImageItem, ownerSeq any, hasSeq bool) (_ *ImageSpan, err error) {
	defer stagefail.Recover(&err)
	if g.modern != nil {
		return g.modern.span(item, ownerSeq, hasSeq), nil
	}
	return g.legacySpan(item, ownerSeq, hasSeq), nil
}

func (g *Graphics) legacySpan(item ImageItem, ownerSeq any, hasSeq bool) *ImageSpan {
	defer incomplete()
	if item.hasForm {
		stagefail.Fail("Form image requires graphics-0.2")
	}
	use, ok := g.uses[key(imageField(item.use, item.hasUse, "use"))]
	if !ok {
		stagefail.Fail("Dangling graphic use")
	}
	source := fetchKey(g.sources, mustVal(use, "resource"))
	shape := []any{imageField(item.width, item.hasWidth, "width"), imageField(item.height, item.hasHeight, "height"), imageField(item.depth, item.hasDepth, "depth")}
	if !(less(mustVal(use, "seq"), imageField(ownerSeq, hasSeq, "seq")) && canonjson.Equal(imageField(item.resource, item.hasResource, "resource"), mustVal(source, "resource")) &&
		canonjson.Equal(imageField(item.index, item.hasIndex, "index"), mustVal(source, "index")) &&
		canonjson.Equal(shape, values(source, "natural_width", "natural_height", "natural_depth"))) {
		stagefail.Fail("Retained image differs from its native resource")
	}
	if item.hasReference {
		stagefail.Fail("Image cannot replace a reference token")
	}
	g.count++
	return &ImageSpan{ID: fmt.Sprintf("g%d", g.count), Use: imageField(item.use, item.hasUse, "use"),
		Filename: mustVal(source, "filename"), SHA256: mustVal(source, "sha256"), Bytes: mustVal(source, "bytes"),
		PixelWidth: mustVal(source, "pixel_width"), PixelHeight: mustVal(source, "pixel_height"),
		WidthSP: mustVal(use, "width"), HeightSP: mustVal(use, "height")}
}

func incomplete() {
	recovered := recover()
	if recovered == nil {
		return
	}
	if failure, ok := recovered.(stagefail.Failure); ok && failure.Lookup {
		panic(stagefail.Failure{Message: "Incomplete graphic evidence: " + failure.Message})
	}
	panic(recovered)
}

func (g *Graphics) source(row map[string]any) {
	allPos := true
	for _, name := range []string{"resource", "index", "bytes", "pixel_width", "pixel_height", "natural_width", "natural_height"} {
		if !canonjson.PositiveInt(row[name]) {
			allPos = false
			break
		}
	}
	spec := LegacySourceSpec{Filename: mustVal(row, "filename"), AllPositive: allPos}
	if allPos {
		spec.Bytes = asInt(row["bytes"])
		spec.PixelWidth = asInt(row["pixel_width"])
		spec.PixelHeight = asInt(row["pixel_height"])
		spec.SHA256, spec.IsStringSHA = row["sha256"].(string)
		spec.NaturalDepth0 = zero(row["natural_depth"])
	}
	if err := ValidateLegacySource(spec); err != nil {
		stagefail.Fail("%s", err.Error())
	}
	if _, seen := g.sources[key(row["resource"])]; seen || slices.ContainsFunc(g.indices, func(index any) bool { return canonjson.Equal(index, row["index"]) }) {
		stagefail.Fail("Duplicate native graphic resource")
	}
	g.sources[key(row["resource"])] = row
	g.indices = append(g.indices, row["index"])
}

func (g *Graphics) use(row map[string]any) {
	source, bound := g.sources[key(mustVal(row, "resource"))]
	valid := true
	for _, name := range []string{"use", "width", "height"} {
		number, ok := row[name].(int64)
		valid = valid && ok && number >= 1 && number <= 1_073_741_823
	}
	_, seen := g.uses[key(row["use"])]
	if !bound || !less(mustVal(source, "seq"), mustVal(row, "seq")) || !valid || seen {
		stagefail.Fail("Invalid or premature graphic source use")
	}
	g.uses[key(row["use"])] = row
}

type mediaGraphics struct {
	sources    map[any]map[string]any
	uses       map[any]map[string]any
	placements map[any]map[string]any
	count      int
}

func newMediaGraphics(records []map[string]any) *mediaGraphics {
	g := &mediaGraphics{sources: map[any]map[string]any{}, uses: map[any]map[string]any{}, placements: map[any]map[string]any{}}
	for _, row := range records {
		allowed, known := mediaFields[asString(row["code"])]
		if row["kind"] != "diagnostic" || !known {
			continue
		}
		if _, form := row["form"]; form && row["code"] == "graphic_placement" {
			allowed = append(slices.Clone(allowed), "form")
		}
		if !sameKeys(row, allowed) || row["source"] != "graphics-def-luatex-media" {
			stagefail.Fail("Malformed media provenance")
		}
		switch row["code"] {
		case "graphic_source":
			g.source(row)
		case "graphic_use":
			g.use(row)
		case "graphic_placement":
			g.placement(row)
		}
	}
	if len(g.uses) != len(g.placements) {
		stagefail.Fail("Missing final media placement evidence")
	}
	for use := range g.uses {
		if _, ok := g.placements[use]; !ok {
			stagefail.Fail("Missing final media placement evidence")
		}
	}
	return g
}

func (g *mediaGraphics) span(item ImageItem, ownerSeq any, hasSeq bool) *ImageSpan {
	use, ok := g.uses[key(imageField(item.use, item.hasUse, "use"))]
	if !ok {
		stagefail.Fail("Dangling media use")
	}
	source := fetchKey(g.sources, mustVal(use, "resource"))
	placement := fetchKey(g.placements, imageField(item.use, item.hasUse, "use"))
	form := truthy(item.form)
	native := source
	keys := []string{"natural_width", "natural_height", "natural_depth"}
	if form {
		native = mustMap(placement, "form")
		keys = []string{"width", "height", "depth"}
	}
	if _, clipped := placement["form"]; clipped && !form {
		stagefail.Fail("Clipped media must retain its native form identity")
	}
	if !(less(mustVal(use, "seq"), imageField(ownerSeq, hasSeq, "seq")) && canonjson.Equal(imageField(item.resource, item.hasResource, "resource"), mustVal(source, "resource")) &&
		canonjson.Equal(mustVal(native, "index"), imageField(item.index, item.hasIndex, "index")) &&
		canonjson.Equal(values(native, keys...), []any{item.width, item.height, item.depth})) {
		stagefail.Fail("Retained media differs from its bound native resource")
	}
	if item.hasReference {
		stagefail.Fail("Media cannot replace a reference")
	}
	data := Placement(source, use, mustList(placement, "transforms"))
	g.count++
	return &ImageSpan{ID: fmt.Sprintf("g%d", g.count), Use: imageField(item.use, item.hasUse, "use"),
		Filename: source["filename"], SHA256: source["sha256"], Bytes: source["bytes"], MIMEType: source["mime_type"],
		HasFilename: hasField(source, "filename"), HasSHA256: hasField(source, "sha256"),
		HasBytes: hasField(source, "bytes"), HasMIMEType: hasField(source, "mime_type"),
		WidthSP: data["width_sp"], HeightSP: data["height_sp"], DepthSP: data["depth_sp"], Placement: data}
}

func (g *mediaGraphics) source(row map[string]any) {
	allPos := true
	for _, name := range []string{"resource", "index", "bytes", "natural_width", "natural_height", "page"} {
		allPos = allPos && canonjson.PositiveInt(row[name])
	}
	spec := SourceSpec{Filename: mustVal(row, "filename"), AllPositive: allPos}
	if allPos {
		spec.SHA256, spec.IsStringSHA = mustVal(row, "sha256").(string)
		spec.MimeType = asString(mustVal(row, "mime_type"))
		spec.NaturalDepth0 = zero(mustVal(row, "natural_depth"))
		spec.Bytes = asInt(row["bytes"])
	}
	if err := ValidateMediaSource(spec); err != nil {
		stagefail.Fail("%s", err.Error())
	}
	if _, seen := g.sources[key(row["resource"])]; seen {
		stagefail.Fail("Duplicate native media resource")
	}
	g.sources[key(row["resource"])] = row
}

func (g *mediaGraphics) use(row map[string]any) {
	source, bound := g.sources[key(mustVal(row, "resource"))]
	if !bound {
		stagefail.Fail("Unbound media use")
	}
	_, seen := g.uses[key(mustVal(row, "use"))]
	if !less(mustVal(source, "seq"), mustVal(row, "seq")) || !canonjson.PositiveInt(row["use"]) ||
		!canonjson.PositiveInt(row["width"]) || !canonjson.PositiveInt(row["height"]) || seen {
		stagefail.Fail("Invalid or premature media use")
	}
	geometry.Box(asList(mustVal(row, "viewport")))
	g.uses[key(row["use"])] = row
}

func (g *mediaGraphics) placement(row map[string]any) {
	use, bound := g.uses[key(mustVal(row, "use"))]
	if !bound {
		stagefail.Fail("Unbound final media placement")
	}
	if transforms, ok := mustVal(row, "transforms").(map[string]any); ok && len(transforms) == 0 {
		merged := map[string]any{}
		maps.Copy(merged, row)
		merged["transforms"] = []any{}
		row = merged
	}
	transforms, isList := row["transforms"].([]any)
	_, seen := g.placements[key(row["use"])]
	if !less(mustVal(use, "seq"), mustVal(row, "seq")) || !isList || len(transforms) > 32 || seen {
		stagefail.Fail("Invalid final media placement")
	}
	if value, ok := row["form"]; ok {
		form := asMap(value)
		if !sameKeys(form, []string{"depth", "height", "index", "width"}) || !zero(mustVal(form, "depth")) ||
			!canonjson.PositiveInt(form["index"]) || !canonjson.PositiveInt(form["width"]) || !canonjson.PositiveInt(form["height"]) {
			stagefail.Fail("Invalid clipped media form identity")
		}
	}
	g.placements[key(row["use"])] = row
}

// Placement is MediaPlacement.new(source, use, operations).data.
func Placement(source, use map[string]any, operations []any) map[string]any {
	ops := make([]TransformOp, len(operations))
	for i, rawOp := range operations {
		opMap := asMap(rawOp)
		kind, _ := mustVal(opMap, "kind").(string)
		op := TransformOp{Kind: kind}
		switch kind {
		case "rotate":
			vals := geometry.Numbers([]any{mustVal(opMap, "cos"), mustVal(opMap, "sin")}, 2)
			op.Cos, op.Sin = vals[0], vals[1]
			op.Depth = floatVal(mustVal(opMap, "depth"))
			op.Width = floatVal(mustVal(opMap, "width"))
			op.Height = floatVal(mustVal(opMap, "height"))
		case "scale":
			vals := geometry.Numbers([]any{mustVal(opMap, "x"), mustVal(opMap, "y")}, 2)
			op.X, op.Y = vals[0], vals[1]
		}
		ops[i] = op
	}
	in := PlacementInput{
		NaturalWidth:  floatVal(mustVal(source, "natural_width")),
		NaturalHeight: floatVal(mustVal(source, "natural_height")),
		Width:         floatVal(mustVal(use, "width")),
		Height:        floatVal(mustVal(use, "height")),
		Viewport:      geometry.Box(mustList(use, "viewport")),
		Operations:    ops,
	}
	out, err := ComputePlacement(in)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	data := map[string]any{
		"schema_version": mediamodel.PlacementVersion,
		"page":           mustVal(source, "page"),
		"pagebox":        mustVal(source, "pagebox"),
		"source_box_bp":  []any{int64(0), int64(0), out.NaturalWidth, out.NaturalHeight},
		"viewport_bp":    geometry.Floats(out.Viewport),
		"clip":           mustVal(use, "clip"),
		"matrix":         out.Matrix,
		"width_sp":       out.WidthSP,
		"height_sp":      out.HeightSP,
		"depth_sp":       out.DepthSP,
		"operations":     operations,
	}
	data["id"] = digest(data)
	mediamodel.ValidatePlacement(data)
	return data
}

// NewRendered is RenderedGraphicEvidence.new(records).
func NewRendered(records []map[string]any) *Rendered {
	var positions []PositionRecord
	for _, record := range records {
		if record["kind"] != "graphic" || record["type"] != "position" {
			continue
		}
		box, _ := mustVal(record, "box").(string)
		positions = append(positions, PositionRecord{
			Context:  mustVal(record, "context"),
			Page:     mustVal(record, "page"),
			Box:      box,
			XSP:      mustInt(record, "x_sp"),
			YSP:      mustInt(record, "y_sp"),
			WidthSP:  mustInt(record, "width_sp"),
			HeightSP: mustInt(record, "height_sp"),
			DepthSP:  mustInt(record, "depth_sp"),
		})
	}
	return NewRenderedTyped(positions)
}

// Span is the span for the first retained box of a picture.
func (r *Rendered) Span(item map[string]any, page any) (span map[string]any, inside bool) {
	sp, inside := r.SpanTyped(mustVal(item, "graphic"), page, item["depth"])
	if sp == nil {
		return nil, inside
	}
	return map[string]any{
		"type":      "rendered_graphic",
		"id":        sp.ID,
		"graphic":   sp.Graphic,
		"page":      sp.Page,
		"region_sp": []any{sp.RegionSP[0], sp.RegionSP[1], sp.RegionSP[2], sp.RegionSP[3]},
		"depth_sp":  mustVal(item, "depth"),
	}, false
}

// Pending reports whether Span would render the item's picture.
func (r *Rendered) Pending(item map[string]any, page any) bool {
	return r.PendingTyped(mustVal(item, "graphic"), page)
}

// Resolved reports whether the source limitation is resolved by the picture's own rendering.
func (r *Rendered) Resolved(diagnostic map[string]any) bool {
	code, _ := mustVal(diagnostic, "code").(string)
	return r.ResolvedTyped(code, asString(diagnostic["feature"]), diagnostic["context"])
}

func key(value any) any { return value }

func fetchKey(m map[any]map[string]any, name any) map[string]any {
	value, ok := m[key(name)]
	if !ok {
		panic(stagefail.Failure{Message: fmt.Sprintf("key not found: %v", name), Lookup: true})
	}
	return value
}

func values(m map[string]any, names ...string) []any {
	result := make([]any, len(names))
	for index, name := range names {
		result[index] = mustVal(m, name)
	}
	return result
}

func less(left, right any) bool {
	a, ok := canonjson.AsNumber(left)
	b, isNumber := canonjson.AsNumber(right)
	if !ok || !isNumber {
		stagefail.Fail("comparison of %T with %T failed", left, right)
	}
	return a < b
}

func zero(value any) bool {
	number, ok := canonjson.AsNumber(value)
	if !ok {
		stagefail.Fail("undefined method 'zero?' for %T", value)
	}
	return number == 0
}

func floatVal(value any) float64 {
	number, ok := canonjson.AsNumber(value)
	if !ok {
		stagefail.Fail("expected a number, got %T", value)
	}
	return number
}

func digest(value any) string {
	text, err := canonjson.Digest(value)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return text
}

func truthy(value any) bool { return value != nil && value != false }

func asString(value any) string {
	text, _ := value.(string)
	return text
}

func sameKeys(m map[string]any, names []string) bool {
	if len(m) != len(names) {
		return false
	}
	for _, n := range names {
		if _, ok := m[n]; !ok {
			return false
		}
	}
	return true
}

func mustVal(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func asMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func asList(v any) []any {
	l, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return l
}

func asInt(v any) int64 {
	n, ok := v.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", v)
	}
	return n
}

func mustMap(m map[string]any, key string) map[string]any { return asMap(mustVal(m, key)) }
func mustList(m map[string]any, key string) []any         { return asList(mustVal(m, key)) }
func mustInt(m map[string]any, key string) int64          { return asInt(mustVal(m, key)) }

func mustStr(m map[string]any, key string) string {
	v := mustVal(m, key)
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}
