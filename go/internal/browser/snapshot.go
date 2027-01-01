package browser

import (
	"maps"

	"github.com/sarielhp/relatex/internal/reportclone"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// A field keeps absence distinct from JSON null. Required reads refuse at the check that
// consumes the field, so unrelated malformed observations cannot change the first refusal.
type field struct {
	name    string
	raw     any
	present bool
}

func readField(m map[string]any, key string) field {
	value, ok := m[key]
	return field{key, value, ok}
}
func (f field) required() any {
	if !f.present {
		stagefail.LookupFail(f.name)
	}
	return f.raw
}
func (f field) list() []any { return asListVal(f.required()) }

type domSnapshot struct {
	blocks, structures, math, notes, lists, floats, tables, images                                        field
	ids, pageBreaks, citationAnchors, citationBacklinks, brokenLinks                                      field
	rowLinks, rowDisplays, contentsLinks, contentsTitles, smallFormulas, betweenSizes, closeLines, panels field
	invisible, nativeMath, mathNamespaces, fractions, strokes, resources, unsafeNodes, scripts            field
	textStyles, platformFonts, textPaint, citations, frontmatter, pageTotals                              field
}

func readDOM(record map[string]any) *domSnapshot {
	read := fieldsOf(record)
	return &domSnapshot{
		blocks: read("blocks"), structures: read("structures"), math: read("math"), notes: read("notes"),
		lists: read("lists"), floats: read("floats"), tables: read("tables"), images: read("images"),
		ids: read("ids"), pageBreaks: read("pageBreaks"), citationAnchors: read("citationAnchors"),
		citationBacklinks: read("citationBacklinks"), brokenLinks: read("brokenLinks"),
		rowLinks: read("rowLinks"), rowDisplays: read("rowDisplays"),
		contentsLinks: read("contentsLinks"), contentsTitles: read("contentsTitles"), smallFormulas: read("smallFormulas"), betweenSizes: read("betweenSizes"),
		closeLines: read("closeLines"), panels: read("panels"),
		invisible: read("invisible"), nativeMath: read("nativeMath"), mathNamespaces: read("mathNamespaces"),
		fractions: read("fractions"), strokes: read("strokes"), resources: read("resources"), unsafeNodes: read("unsafeNodes"),
		scripts:    read("scripts"),
		textStyles: read("text_styles"), platformFonts: read("platform_fonts"), textPaint: read("text_paint"),
		citations: read("citations"), frontmatter: read("frontmatter"), pageTotals: read("page_totals"),
	}
}

// Verification is the browser's evidence for DOM retention and rendering.
type Verification struct {
	blocks, math, rows, references, labels, notes, images, pages int64
	assetStatus                                                  field
	requirements                                                 any
	cells                                                        []shrunkCell
	session                                                      Session
}

// Record returns the browser-verification.json fields in their existing wire form.
func (v Verification) Record() map[string]any {
	assets := verificationAssets{Count: v.images}
	if v.assetStatus.present {
		status := reportclone.Clone(v.assetStatus.raw, nil)
		assets.Status = &status
	}
	cells := make([]shrunkCellWire, len(v.cells))
	for i, c := range v.cells {
		cells[i] = shrunkCellWire{Table: c.table, NativePX: c.native, BrowserPX: c.browser}
	}
	result := map[string]any{"status": "diagnostic", "ferrum": ferrumVersion, "offline": true, "browser_sandbox": true,
		"qualified": false, "scope": "DOM retention and browser rendering only", "dom_status": "verified",
		"blocks": v.blocks, "math": v.math, "rows": v.rows, "references": v.references,
		"labels": v.labels, "notes": v.notes, "assets": toCanon(assets), "shrunk_cells": toCanon(cells),
		"unverified_requirements": reportclone.Clone(v.requirements, nil)}
	maps.Copy(result, v.session.Evidence())
	if v.pages != 0 {
		result["pages"] = v.pages
	}
	return result
}

type fieldReader func(string) field

func fieldsOf(raw any) fieldReader {
	m := asMap(raw)
	return func(k string) field { return readField(m, k) }
}
func (f field) stringValue() string { return require[string](f.required(), "a string") }

type boxObservation struct{ attributes, visible, width, height field }

func (r fieldReader) box() boxObservation {
	return boxObservation{attributes: r("attributes"), visible: r("visible"), width: r("width"), height: r("height")}
}

type tableObservation struct {
	boxObservation
	id, kind, name, schema, shape, text, parentText, rem, rows, columns field
	repeatOf, repeatRow                                                 field
}

func readTable(raw any) tableObservation {
	r := fieldsOf(raw)
	return tableObservation{
		boxObservation: r.box(), id: r("id"), kind: r("kind"), name: r("name"),
		schema: r("schema"), shape: r("shape"), text: r("text"), parentText: r("parent_text"),
		rem: r("rem"), rows: r("rows"), columns: r("columns"), repeatOf: r("repeat_of"), repeatRow: r("repeat_row"),
	}
}

type rowObservation struct{ richRow, attributes, shape, cells field }

func readRow(raw any) rowObservation {
	r := fieldsOf(raw)
	return rowObservation{
		richRow: r("rich_row"), attributes: r("attributes"), shape: r("shape"), cells: r("cells"),
	}
}

type positionedBox struct {
	boxObservation
	left, top field
}

func (r fieldReader) positionedBox() positionedBox {
	return positionedBox{boxObservation: r.box(), left: r("left"), top: r("top")}
}

type cellSemantics struct {
	tag, id, scope, headers, tabIndex field
}

type cellObservation struct {
	positionedBox
	cellSemantics
	textContent, text, rules, rich, shape field
}

func readCell(raw any) cellObservation {
	r := fieldsOf(raw)
	return cellObservation{
		positionedBox: r.positionedBox(),
		cellSemantics: cellSemantics{tag: r("tag"), id: r("id"), scope: r("scope"), headers: r("headers"), tabIndex: r("tabindex")},
		textContent:   r("text_content"),
		text:          r("text"), rules: r("rules"), rich: r("rich"), shape: r("shape"),
	}
}

type ruleAppearance struct{ position, background, color, image field }

func (r fieldReader) ruleAppearance() ruleAppearance {
	return ruleAppearance{position: r("position"), background: r("background"), color: r("color"), image: r("image")}
}

type ruleObservation struct {
	positionedBox
	ruleAppearance
	kind, children, text, hidden, metadata field
}

func readRule(raw any) ruleObservation {
	r := fieldsOf(raw)
	return ruleObservation{
		positionedBox: r.positionedBox(), ruleAppearance: r.ruleAppearance(),
		kind: r("kind"), children: r("children"), text: r("text"), hidden: r("hidden"),
		metadata: r("metadata"),
	}
}

type cellStyleObservation struct{ metadata, rowspan, colspan, alignment, verticalAlign, wrapping, background, paddingLeft, paddingRight, needs, lead, rules field }

func readCellStyle(raw any) cellStyleObservation {
	r := fieldsOf(raw)
	return cellStyleObservation{
		metadata: r("metadata"), rowspan: r("rowspan"), colspan: r("colspan"), alignment: r("alignment"),
		verticalAlign: r("vertical_align"), wrapping: r("wrapping"), background: r("background"),
		paddingLeft: r("padding_left"), paddingRight: r("padding_right"), needs: r("needs"), lead: r("lead"), rules: r("rules"),
	}
}

type cellTextObservation struct{ attributes, children, visible, alignment, color, runColors, height, lineHeight, lead, fontSize field }

func readCellText(raw any) cellTextObservation {
	r := fieldsOf(raw)
	return cellTextObservation{
		attributes: r("attributes"), children: r("children"), visible: r("visible"), alignment: r("alignment"),
		color: r("color"), runColors: r("run_colors"), height: r("height"), lineHeight: r("line_height"), lead: r("lead"),
		fontSize: r("font_size"),
	}
}

type imageDecoding struct{ current, complete, naturalWidth, naturalHeight field }

func (r fieldReader) imageDecoding() imageDecoding {
	return imageDecoding{current: r("current"), complete: r("complete"), naturalWidth: r("natural_width"), naturalHeight: r("natural_height")}
}

type imageObservation struct {
	boxObservation
	imageDecoding
	id, asset, src, srcset, inline, style, root, rem, content field
}

func readImage(raw any) imageObservation {
	r := fieldsOf(raw)
	return imageObservation{
		boxObservation: r.box(), imageDecoding: r.imageDecoding(),
		id: r("id"), asset: r("asset"), src: r("src"), srcset: r("srcset"), inline: r("inline"),
		style: r("style"), root: r("root"), rem: r("rem"), content: r("content"),
	}
}

func (f field) object() map[string]any { return asMap(f.required()) }

// paperView borrows fields for the duration of a check. Writers and model validators
// consume the original document schema, including fields the browser does not inspect.
type paperView struct {
	resourceRoot                                                                    string
	record                                                                          map[string]any
	nodeIndex, blockOrder, noteOrder, mainOrder, root, assets, labels, requirements field
	fonts, frontmatter, citations, tablePaint, textPaint                            field
}

func readPaper(resourceRoot string, record map[string]any) paperView {
	r := fieldsOf(record)
	return paperView{resourceRoot: resourceRoot, record: record, nodeIndex: r("nodes"), blockOrder: r("block_order"), noteOrder: r("note_order"), mainOrder: r("main_block_order"),
		root: r("root"), assets: r("assets"), labels: r("labels"), requirements: r("unverified_requirements"), fonts: r("fonts"), frontmatter: r("frontmatter"),
		citations: r("citations"), tablePaint: r("table_paint"), textPaint: r("text_paint")}
}
func (p paperView) nodes() map[string]any { return p.nodeIndex.object() }
func (p paperView) blocks() []any         { return p.blockOrder.list() }

type projectedNode struct{ id, kind, body field }

func readNode(record map[string]any, body string) projectedNode {
	r := fieldsOf(record)
	return projectedNode{r("id"), r("type"), r(body)}
}
func (n projectedNode) record() map[string]any { return fieldRecord(n.id, n.kind, n.body) }
func fieldRecord(fields ...field) map[string]any {
	record := map[string]any{}
	for _, f := range fields {
		if f.present {
			record[f.name] = f.raw
		}
	}
	return record
}
