package bundle

import (
	"maps"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// layoutRecord captures storage and codec fields. Its base is read-only and
// carries through all layout metadata, including extension fields.
type layoutRecord struct {
	base        object
	version     field[string]
	pdfSHA256   field[string]
	helperSHA   field[string]
	coordinates field[object]
	measurement field[object]
	pages       field[[]any]
	parts       field[[]any]
	pageCount   field[int64]
	storage     field[string]
	directory   field[string]
	sharedPaths field[[]any]
}

func layoutFromRecord(m object) layoutRecord {
	return layoutRecord{base: m, version: readField[string](m, "schema_version"),
		pdfSHA256: readField[string](m, "pdf_sha256"), helperSHA: readField[string](m, "helper_sha256"),
		coordinates: readField[object](m, "coordinates"), measurement: readField[object](m, "measurement"),
		pages: readField[[]any](m, "pages"), parts: readField[[]any](m, "parts"),
		pageCount: readField[int64](m, "page_count"), storage: readField[string](m, "storage"),
		directory: readField[string](m, directoryKey), sharedPaths: readField[[]any](m, sharedPathsKey)}
}

func (l layoutRecord) record() object {
	m := maps.Clone(l.base)
	if m == nil {
		return nil
	}
	l.pages.write(m)
	l.parts.write(m)
	l.pageCount.write(m)
	l.storage.write(m)
	l.directory.write(m)
	l.sharedPaths.write(m)
	return m
}

func (l layoutRecord) count() int {
	if l.parts.present {
		return int(l.pageCount.required())
	}
	return len(l.pages.required())
}

func (l layoutRecord) withParts(count int, parts []partReceipt) layoutRecord {
	if l.base == nil {
		l.base = object{}
	}
	l.pages.clear()
	l.storage.set(storedVersion)
	l.pageCount.set(int64(count))
	l.parts.set(partRecords(parts))
	return l
}

type partReceipt struct {
	file          string
	first, last   int64
	sha256        string
	bytes         int64
	expandedBytes int64
}

func (p partReceipt) record() object {
	return object{"file": p.file, "first_page": p.first, "last_page": p.last, "sha256": p.sha256,
		"bytes": p.bytes, "expanded_bytes": p.expandedBytes}
}

func partRecords(parts []partReceipt) []any {
	if parts == nil {
		return []any(nil)
	}
	records := make([]any, len(parts))
	for index, part := range parts {
		records[index] = part.record()
	}
	return records
}

// Part readers consume these fields at different times. In particular Read
// checks the cover without loading any part or inspecting its byte counts.
type partReference struct {
	file          field[string]
	first, last   field[int64]
	sha256        field[string]
	bytes         field[int64]
	expandedBytes field[int64]
}

func partFromRecord(value any) partReference {
	m := asMap(value)
	return partReference{file: readField[string](m, "file"), first: readField[int64](m, "first_page"),
		last: readField[int64](m, "last_page"), sha256: readField[string](m, "sha256"),
		bytes: readField[int64](m, "bytes"), expandedBytes: readField[int64](m, "expanded_bytes")}
}

type pageRecord struct {
	base          object
	number        field[int64]
	width, height field[float64]
	svg, svgText  field[string]
	svgSHA256     field[string]
	glyphs, words field[[]any]
}

func pageFromRecord(m object) pageRecord {
	return pageRecord{base: m, number: readField[int64](m, "number"),
		width: readField[float64](m, "width"), height: readField[float64](m, "height"),
		svg: readField[string](m, "svg"), svgText: readField[string](m, svgTextKey),
		svgSHA256: readField[string](m, "svg_sha256"), glyphs: readField[[]any](m, "glyphs"),
		words: readField[[]any](m, "words")}
}

func (p pageRecord) record() object {
	m := maps.Clone(p.base)
	p.svg.write(m)
	p.svgText.write(m)
	p.glyphs.write(m)
	return m
}

type glyphRecord struct {
	base                           object
	id, text                       field[string]
	size                           field[float64]
	baseline, inkQuad, metricQuad  field[[]any]
	outlineBinding, unicodeBinding field[object]
	components                     field[[]any]
	changed                        bool
}

func glyphFromRecord(m object) glyphRecord {
	return glyphRecord{base: m, id: readField[string](m, "id"), text: readField[string](m, "text"),
		size: readField[float64](m, "size"), baseline: readField[[]any](m, "baseline"),
		inkQuad: readField[[]any](m, "ink_quad"), metricQuad: readField[[]any](m, "metric_quad"),
		outlineBinding: readField[object](m, "outline_binding"), unicodeBinding: readField[object](m, "unicode_binding"),
		components: readField[[]any](m, "unicode_components")}
}

func (g glyphRecord) record() object {
	if !g.changed {
		return g.base
	}
	m := maps.Clone(g.base)
	g.inkQuad.write(m)
	g.outlineBinding.write(m)
	g.components.write(m)
	return m
}

type outlineRecord struct {
	base          object
	use           field[int64]
	status        field[string]
	bounds        field[[]any]
	paint, origin field[any]
}

func outlineFromRecord(m object) outlineRecord {
	return outlineRecord{base: m, use: readField[int64](m, "use"), status: readField[string](m, "status"),
		bounds: readField[[]any](m, "bounds"), paint: readField[any](m, "paint"),
		origin: readField[any](m, "origin_binding")}
}

func (o outlineRecord) compactRecord() object {
	return object{"use": o.use.raw, "paint": o.paint.raw, "origin_binding": o.origin.raw}
}

func (o outlineRecord) withPaint(painted outlineRecord) object {
	m := cloneObject(o.base)
	m["paint"], m["origin_binding"] = painted.paint.raw, painted.origin.raw
	return m
}

type partBody struct {
	first, last int64
	pages       []any
	shared      []string
}

func (p partBody) record() object {
	m := object{"schema_version": partVersion, "first_page": p.first, "last_page": p.last, "pages": p.pages}
	if len(p.shared) > 0 {
		m[sharedPathsKey] = canonjson.Strings(p.shared)
	}
	return m
}

func decodePartPages(value any, first, last int64, name string) []any {
	m := asMap(value)
	header := partFromRecord(m)
	layout := layoutFromRecord(m)
	if layout.version.raw != partVersion || !equalValues(header.first.raw, first) || !equalValues(header.last.raw, last) {
		fail("Layout part differs from its reference: %s", name)
	}
	return codePages(restorePageSVGs(layout.pages.required(), layout.sharedPaths.raw), expandGlyph)
}

type measurementRecord struct {
	metric, ink, extent, outline, paintSHA field[string]
}

func measurementFromRecord(m object) measurementRecord {
	return measurementRecord{metric: readField[string](m, "metric_options"), ink: readField[string](m, "ink_options"),
		extent: readField[string](m, "ink_extent"), outline: readField[string](m, "outline_contract"),
		paintSHA: readField[string](m, "paint_sha256")}
}

type wordRecord struct {
	base                       object
	id                         field[string]
	page                       field[int64]
	text, normalized, boxKind  field[string]
	boxes, characters, origins field[[]any]
}

func wordFromRecord(m object) wordRecord {
	return wordRecord{base: m, id: readField[string](m, "id"), page: readField[int64](m, "page"),
		text: readField[string](m, "text"), normalized: readField[string](m, "normalized_text"),
		boxKind: readField[string](m, "box_kind"), boxes: readField[[]any](m, "boxes"),
		characters: readField[[]any](m, "characters_to_glyphs"), origins: readField[[]any](m, "origins")}
}

func (w wordRecord) withoutOrigins() wordRecord {
	w.origins.set([]any{})
	return w
}

func (w wordRecord) record() object {
	m := maps.Clone(w.base)
	w.origins.write(m)
	return m
}

type glyphRelation struct {
	glyphID    field[string]
	characters field[[]any]
}

func relationFromRecord(value any) glyphRelation {
	m := asMap(value)
	return glyphRelation{glyphID: readField[string](m, "glyph"), characters: readField[[]any](m, "characters")}
}

// IDs in older layouts are scalar wire keys. Comparing their original Go
// values keeps integer and floating-point IDs distinct, as in the inventory.
func identity(value any) any {
	switch value.(type) {
	case object, []any:
		fail("expected a scalar layout identity, got %T", value)
	}
	return value
}

func optionalLayout(layout field[object]) layoutRecord {
	record, _ := layout.typed()
	if record == nil {
		return layoutRecord{}
	}
	return layoutFromRecord(record)
}

type unicodeBinding struct {
	baseline, advance field[[]any]
	text              field[string]
}

func bindingFromRecord(m object) unicodeBinding {
	return unicodeBinding{baseline: readField[[]any](m, "baseline"),
		advance: readField[[]any](m, "advance"), text: readField[string](m, "text")}
}

type validationReceipt struct {
	nodes, images, fonts int
}

func (v validationReceipt) record() object {
	return object{"status": "verified", "scope": "IR, embedded assets and cross-layer bindings; no TeX/browser or source-semantic acceptance",
		"qualified": false, "nodes": int64(v.nodes), "images": int64(v.images), "fonts": int64(v.fonts)}
}

type reconstructionReceipt struct {
	pages     int
	helperSHA string
	pdfSHA    any
}

func (r reconstructionReceipt) record() object {
	return object{"file": "reconstructed.pdf", "pages": int64(r.pages), "helper_sha256": r.helperSHA,
		"source_pdf_sha256": r.pdfSHA, "fidelity": "unverified until rendered comparison",
		"losses": []any{object{"node": "document", "original": "searchable source PDF text and interactive annotations",
			"replacement": "outlined vector page graphics", "reason": "Layout reconstruction preserves page graphics",
			"properties": []any{"text_search", "editability", "annotations"}}}}
}
