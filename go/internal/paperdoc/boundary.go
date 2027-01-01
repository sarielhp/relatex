package paperdoc

import (
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/language"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/sourcealt"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// The boundary for package paperdoc: legacy map[string]any entry points,
// inspection decoding into BuildInput, schema/paintmodel/legacy validation bridging,
// and PaperError -> stagefail.Failure translation.

var schemas sync.Map

// schemaRoot is the repository root a caller named.
func schemaRoot(roots []string) string {
	if len(roots) > 0 {
		return roots[0]
	}
	return ""
}

func contract(root, name string) map[string]any {
	path := filepath.Join(root, "schemas", name)
	if cached, ok := schemas.Load(path); ok {
		record, isMap := cached.(map[string]any)
		if !isMap {
			stagefail.Fail("expected a cached object, got %T", cached)
		}
		return record
	}
	file, err := os.Open(path)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	record := needMap(value)
	schemas.Store(path, record)
	return record
}

func needKey(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func needMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func needList(v any) []any {
	l, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return l
}

func needString(v any) string {
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

func needInt(v any) int64 {
	n, ok := v.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", v)
	}
	return n
}

func needMapKey(m map[string]any, key string) map[string]any { return needMap(needKey(m, key)) }
func needListKey(m map[string]any, key string) []any         { return needList(needKey(m, key)) }
func needStrKey(m map[string]any, key string) string         { return needString(needKey(m, key)) }
func needIntKey(m map[string]any, key string) int64          { return needInt(needKey(m, key)) }

func rethrowRecFailure() {
	recovered := recover()
	if recovered == nil {
		return
	}
	switch err := recovered.(type) {
	case PaperError:
		panic(stagefail.Failure{Message: err.Message, Lookup: err.Lookup})
	case tablemodel.ModelError:
		panic(stagefail.Failure{Message: err.Message, Lookup: err.Lookup})
	}
	panic(recovered)
}

func validateRawExtras(root string, data, nodes map[string]any, doc *Document) error {
	validateRawImages(data, doc)
	validateRawTableGrids(root, nodes, doc)
	if err := paintmodel.ValidateTables(root, data); err != nil {
		return err
	}
	if err := paintmodel.ValidateText(data); err != nil {
		return err
	}
	if err := fontmodel.Validate(data, root); err != nil {
		return err
	}
	if err := frontpage.CheckStored(data); err != nil {
		return err
	}
	if err := extlinks.CheckRecord(root, data); err != nil {
		panic(err)
	}
	bookindex.Validate(data)
	return nil
}

func validateRawImages(data map[string]any, doc *Document) {
	images := []map[string]any{}
	for _, id := range sortedKeys(doc.Nodes) {
		for _, sp := range deepSpans(doc.Nodes[id].Content) {
			if sp.Type == "image" {
				images = append(images, sp.Map())
			}
		}
	}
	for _, row := range frontpage.PreviewDecorationRecords(frontpage.DecorationRecords(data)) {
		for _, image := range row.Images {
			images = append(images, (&Span{Type: "image", Asset: &image.Asset, Placement: image.Placement}).Map())
		}
	}
	assetData := needMapKey(data, "assets")
	mediamodel.ValidatePNGAssets(assetData, images)
	for _, image := range images {
		if placement, placed := image["placement"].(map[string]any); placed {
			mediamodel.ValidatePlacement(placement)
			asset := needMapKey(needMapKey(assetData, "items"), needStrKey(image, "asset"))
			mediamodel.ValidatedAsset(asset).Representation("html", placement)
		}
	}
}

func validateRawTableGrids(root string, nodes map[string]any, doc *Document) {
	for _, id := range doc.BlockOrder {
		node := doc.Nodes[id]
		if node == nil {
			continue
		}
		for _, sp := range node.Content {
			if sp.Type != "table_grid" {
				continue
			}
			if err := tablemodel.ValidateGridRecord(root, sp.Grid.Map(), nodes); err != nil {
				panic(err)
			}
		}
	}
}

// ValidateCitations is PaperCitations.validate!(graph, nodes, order).
func ValidateCitations(graph, nodes map[string]any, order []any, roots ...string) map[string]any {
	defer rethrowRecFailure()
	if graph != nil {
		schema.Validate(graph, contract(schemaRoot(roots), "paper-citations.schema.json"), "$")
	}
	typedNodes := nodesFromMap(nodes)
	strOrder := make([]string, len(order))
	for i, id := range order {
		strOrder[i] = needString(id)
	}
	validateCitations(CitationGraphFromMap(graph), typedNodes, strOrder)
	return graph
}

// ExternalHref is PaperExternalLinks.href.
func ExternalHref(document, span map[string]any) any {
	defer rethrowRecFailure()
	return ExternalHrefDoc(docExternalLinks(document), SpanFromMap(span))
}

// ExternalHrefDoc is ExternalHref on a typed document and span.
func ExternalHrefDoc(doc *Document, span *Span) any {
	defer rethrowRecFailure()
	href, err := ExternalHrefTyped(doc, span)
	if err != nil {
		panic(err)
	}
	return href
}

func docExternalLinks(document map[string]any) *Document {
	if document == nil {
		return nil
	}
	links, _ := document["external_links"].(map[string]any)
	if graph, valid := extlinks.GraphFromCanonical(links); valid {
		return &Document{ExternalLinks: graph}
	}
	if links == nil {
		return &Document{}
	}
	return &Document{Extra: map[string]any{"external_links": links}}
}

// DrawnRule reports a rule span that represents only paint, never text (job 113m).
func DrawnRule(span map[string]any) bool {
	return DrawnRuleSpan(SpanFromMap(span))
}

// LeadingRules are the drawn rules (DrawnRule) a block's spans open with, as a count of spans.
func LeadingRules(spans []map[string]any) int {
	typed := make([]*Span, len(spans))
	for i, sp := range spans {
		typed[i] = SpanFromMap(sp)
	}
	return LeadingRuleSpans(typed)
}

func decodeBuildInput(inspection map[string]any, bindings func() BuildInput) BuildInput {
	readingMap := needMapKey(inspection, "reading")
	reading := decodeReading(readingMap)
	semantics := map[string]*Semantics{}
	if rawSem, ok := inspection["semantics"].(map[string]any); ok {
		for entity, value := range rawSem {
			if found, isMap := value.(map[string]any); isMap {
				semantics[entity] = SemanticsFromMap(found)
			}
		}
	}
	frames, captions, equations := decodeFloatRecords(inspection)
	diagRows := mapRows(inspection, "diagnostics")
	typedRows := mapRows(inspection, "typed_records")
	citations, citeDegraded, citeEvents := decodeCitations(inspection, diagRows)
	input := bindings()
	input.Reading = reading
	input.Semantics = semantics
	input.FloatFrames, input.Captions, input.Equations = frames, captions, equations
	input.MathDefinitions = formulaDefinitions(inspection)
	reading.mathColors = decodeFormulaColors(mapRows(inspection, "math"), typedRows)
	input.MathOccurrences = decodeMathOccurrences(inspection)
	input.MathRetention = decodeMathRetention(inspection)
	input.Citations, input.CitationDegraded, input.HasCitationEvents = citations, citeDegraded, citeEvents
	input.LanguageRecords = language.DecodeRecords(typedRows)
	input.PageGeometry = decodePageGeometry(typedRows)
	input.PageNumbers = decodePageNumbers(typedRows, diagRows)
	input.RoleLayout = frontpage.DecodeRoleLayout(typedRows)
	input.RoleMarkFormulas = frontpage.RoleMarkFormulas(mapRows(inspection, "math"))
	input.DrawnTitleCount = countDrawnTitlesRaw(diagRows)
	input.Alternatives = sourcealt.Read(diagRows)
	var err error
	input.BookIndexBlocks, input.BookIndexRows, err = bookindex.DecodeInput(needListKey(readingMap, "blocks"), diagRows, typedRows)
	if err != nil {
		panic(err)
	}
	return input
}

func decodeFloatRecords(inspection map[string]any) ([]FloatFrameIn, []CaptionIn, []EquationContextIn) {
	var frames []FloatFrameIn
	var captions []CaptionIn
	var equations []EquationContextIn
	widths := map[int64]int64{}
	heights := map[int64]int64{}
	placements := map[int64]string{}
	subs := map[int64]int64{}
	for _, value := range needListKey(inspection, "typed_records") {
		row := needMap(value)
		switch {
		case row["kind"] == "float" && row["type"] == "context":
			source, _ := row["source"].(string)
			cat, _ := row["category"].(string)
			frames = append(frames, FloatFrameIn{
				Entity: needIntKey(row, "entity"), Seq: needIntKey(row, "seq"),
				Parent: needKey(row, "parent"), Source: source, Category: cat,
			})
		case row["kind"] == "float" && row["type"] == "captions":
			recordFloatCaptions(row, widths, heights, placements)
		case row["kind"] == "caption" && row["type"] == "context":
			source, _ := row["source"].(string)
			captions = append(captions, CaptionIn{
				Entity: needIntKey(row, "entity"), Float: needIntKey(row, "float"),
				Seq: needIntKey(row, "seq"), Parent: needKey(row, "parent"),
				Source: source, Numbered: row["numbered"] == true,
			})
		case row["kind"] == "caption" && row["type"] == "panel":
			key := needIntKey(row, "entity")
			if _, ok := subs[key]; !ok {
				subs[key] = needIntKey(row, "sub")
			}
		case row["kind"] == "equation" && row["type"] == "context":
			equations = append(equations, EquationContextIn{Entity: needIntKey(row, "entity")})
		}
	}
	for i := range captions {
		captions[i].Sub = subs[captions[i].Entity]
	}
	attachFloatDimensions(frames, widths, heights, placements)
	return frames, captions, equations
}

func recordFloatCaptions(row map[string]any, widths, heights map[int64]int64, placements map[int64]string) {
	floatID := needIntKey(row, "float")
	if width := readGeomInt(row["width_sp"]); width != nil && *width > 0 {
		widths[floatID] = *width
	}
	if height := readGeomInt(row["height_sp"]); height != nil && *height > 0 {
		heights[floatID] = *height
	}
	if placement, ok := row["placement"].(string); ok && placement != "" {
		placements[floatID] = placement
	}
}

func attachFloatDimensions(frames []FloatFrameIn, widths, heights map[int64]int64, placements map[int64]string) {
	for index := range frames {
		entity := frames[index].Entity
		if width, ok := widths[entity]; ok {
			frames[index].WidthSP = new(width)
		}
		if height, ok := heights[entity]; ok {
			frames[index].HeightSP = new(height)
		}
		if placement, ok := placements[entity]; ok {
			frames[index].Placement = new(placement)
		}
	}
}

func formulaDefinitions(inspection map[string]any) map[int64][]string {
	definitions := map[int64][]string{}
	for _, value := range needListKey(inspection, "math") {
		entry := needMap(value)
		formula, payload := needIntKey(entry, "formula"), needStrKey(entry, "mathml")
		if !slices.Contains(definitions[formula], payload) {
			definitions[formula] = append(definitions[formula], payload)
		}
	}
	return definitions
}

func decodeMathOccurrences(inspection map[string]any) []MathOccurrenceIn {
	raw := needListKey(needMapKey(inspection, "math_retention"), "occurrences")
	out := make([]MathOccurrenceIn, len(raw))
	for i, value := range raw {
		occ := needMap(value)
		out[i] = MathOccurrenceIn{ID: needStrKey(occ, "id"), Formula: needIntKey(occ, "formula")}
	}
	// The inner formulas of dismantled mixed tag rows carry synthetic occurrences from
	// the reading (tag_formula_occurrences): the collector retained no occurrence for
	// them (their glyphs ship inside the tag row's display conversion).
	if extra, ok := needMapKey(inspection, "reading")["tag_formula_occurrences"].([]any); ok {
		for _, value := range extra {
			occ := needMap(value)
			out = append(out, MathOccurrenceIn{ID: needStrKey(occ, "id"), Formula: needIntKey(occ, "formula")})
		}
	}
	return out
}

func decodeMathRetention(inspection map[string]any) MathRetentionIn {
	math := needMapKey(inspection, "math_retention")
	status, _ := needKey(math, "status").(string)
	rawDiags := needListKey(math, "diagnostics")
	diags := make([]MathRetentionDiagIn, len(rawDiags))
	for i, value := range rawDiags {
		row := needMap(value)
		code, _ := row["code"].(string)
		var formulas []any
		if code == "math_without_visible_nodes" {
			formulas = needListKey(row, "formulas")
		}
		diags[i] = MathRetentionDiagIn{Code: code, Formulas: formulas}
	}
	return MathRetentionIn{Status: status, Diagnostics: diags, RawDiags: rawDiags}
}

func decodeCitations(inspection map[string]any, diagRows []map[string]any) (*CitationInput, string, bool) {
	retention, _ := inspection["citation_retention"].(map[string]any)
	events := false
	for _, row := range diagRows {
		src, _ := row["source"].(string)
		events = events || slices.Contains(citationSources, src)
	}
	reason, _ := inspection["citation_degraded"].(string)
	if retention == nil {
		return nil, reason, events
	}
	status, _ := retention["status"].(string)
	diagList, _ := retention["diagnostics"].([]any)
	out := &CitationInput{Status: status, DiagnosticsCount: len(diagList)}
	if warnings, ok := retention["warnings"].([]any); ok {
		for _, v := range warnings {
			w := needMap(v)
			out.Warnings = append(out.Warnings, CitationWarningIn{
				Code:         ojson.ToS(needKey(w, "code")),
				Citation:     intIn(w, "citation"),
				Key:          ojson.ToS(needKey(w, "key")),
				Recorded:     ojson.ToS(w["recorded"]),
				Bibliography: ojson.ToS(w["bibliography"]),
			})
		}
	}
	if status != "verified" {
		return out, reason, events
	}
	for _, v := range needListKey(retention, "entries") {
		e := needMap(v)
		out.Entries = append(out.Entries, CitationEntry{
			ID: needIntKey(e, "id"), Key: needStrKey(e, "key"), Number: needStrKey(e, "number"), Section: intIn(e, "section"),
		})
	}
	for _, v := range needListKey(retention, "calls") {
		c := needMap(v)
		out.Calls = append(out.Calls, CitationCall{
			ID: needIntKey(c, "id"), Keys: stringSlice(needListKey(c, "keys")), Targets: intSlice(needListKey(c, "targets")),
			Section: intIn(c, "section"),
		})
	}
	if links, ok := retention["links"].([]any); ok {
		for _, v := range links {
			l := needMap(v)
			out.Links = append(out.Links, CitationLink{
				ID: needIntKey(l, "id"), Citation: needIntKey(l, "citation"),
				Key: needStrKey(l, "key"), Number: needStrKey(l, "number"), Entry: needIntKey(l, "entry"),
			})
		}
	}
	return out, reason, events
}

func countDrawnTitlesRaw(rows []map[string]any) int {
	drawn := 0
	for _, row := range rows {
		if needKey(row, "code") == drawnTitleCode {
			drawn++
		}
	}
	return drawn
}

func mapRows(inspection map[string]any, key string) []map[string]any {
	rows := []map[string]any{}
	list, _ := inspection[key].([]any)
	for _, value := range list {
		if row, ok := value.(map[string]any); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

func decodeDegradationRow(row map[string]any) DegradationRow {
	pages, _ := row["pages"].([]any)
	columns, _ := row["columns"].([]any)
	contexts, _ := row["contexts"].([]any)
	reason, hasReason := row["reason"]
	ruleAfter, hasRuleAfter := row["rule_after"]
	return DegradationRow{
		Code: needStrKey(row, "code"), Table: row["table"], Page: row["page"], Block: row["block"],
		Name: optional[string](row, "name"), Label: row["label"], Target: row["target"],
		Reference: row["reference"], Printed: row["printed"], Pages: pages,
		Reason: reason, HasReason: hasReason, Image: optional[string](row, "image"),
		Environment: row["environment"], Contexts: contexts, Counter: row["counter"],
		File: row["file"], Line: row["line"], Href: row["href"], Cell: row["cell"],
		Row: row["row"], Column: row["column"], Columns: columns, Kept: row["kept"], Rowspan: row["rowspan"],
		PrintedRow: row["printed_row"], RuleAfter: ruleAfter, HasRuleAfter: hasRuleAfter,
		Role: row["role"], List: row["list"], Items: row["items"], Picture: row["picture"],
		Text: row["text"], Hook: row["hook"], Marker: optional[string](row, "marker"),
		FrontMark: row["front_mark"] == true,
	}
}

func decodeReading(reading map[string]any) *readingIn {
	r := &readingIn{verified: needKey(reading, "status") == "verified", blocks: decodeBlocks(needListKey(reading, "blocks")),
		structure: decodeStructure(needMapKey(reading, "structure")), nestedMath: map[string]bool{}, taggedFormulas: map[string]bool{},
		mergedTags: map[string]bool{}}
	notes := needMapKey(reading, "notes")
	r.notesVerified, r.notesDetail = needKey(notes, "status") == "verified", notes["diagnostics"]
	titleNotes := titleNoteIDs(notes["diagnostics"])
	for _, value := range needListKey(notes, "notes") {
		decoded := decodeNote(needMap(value))
		decoded.isTitleNote = titleNotes[decoded.id]
		r.notes = append(r.notes, decoded)
	}
	for _, value := range needListKey(reading, "targets") {
		r.targets = append(r.targets, decodeTarget(needMap(value)))
	}
	for _, value := range needListKey(reading, "diagnostics") {
		r.diagnostics = append(r.diagnostics, decodeDegradationRow(needMap(value)))
	}
	for _, value := range needListKey(reading, "math_rows") {
		row := needMap(value)
		decoded := &mathRowIn{id: needStrKey(row, "id"), occurrence: needStrKey(row, "occurrence"),
			mathmlPath: needStrKey(row, "mathml_path"), index: needIntKey(row, "index")}
		if tag, ok := needKey(row, "tag").(string); ok {
			decoded.tag = &tag
		}
		r.mathRows = append(r.mathRows, decoded)
	}
	decodeReadingMath(r, reading)
	return r
}

func decodeReadingMath(r *readingIn, reading map[string]any) {
	references, _ := reading["math_references"].([]any)
	for _, value := range references {
		entry := needMap(value)
		r.mathReferences = append(r.mathReferences, mathReferenceIn{occurrence: needStrKey(entry, "occurrence"),
			content: decodeSpans(needListKey(entry, "content"))})
	}
	continuations, _ := reading["math_continuations"].([]any)
	for _, value := range continuations {
		entry := needMap(value)
		rows := []string{}
		for _, row := range needListKey(entry, "rows") {
			rows = append(rows, needString(row))
		}
		r.continuations = append(r.continuations, continuationIn{occurrence: needStrKey(entry, "occurrence"), rows: rows})
	}
	nested, _ := reading["nested_math"].([]any)
	for _, occurrence := range nested {
		r.nestedMath[needString(occurrence)] = true
	}
	tagged, _ := reading["tagged_formulas"].([]any)
	for _, formula := range tagged {
		r.taggedFormulas[ojson.ToS(formula)] = true
	}
	merged, _ := reading["merged_tag_formulas"].([]any)
	for _, formula := range merged {
		r.mergedTags[ojson.ToS(formula)] = true
	}
}

func decodeBlocks(values []any) []*blockIn {
	blocks := make([]*blockIn, 0, len(values))
	for _, value := range values {
		block := needMap(value)
		decoded := &blockIn{id: needStrKey(block, "id"), kind: needStrKey(block, "type"), entity: needIntKey(block, "entity"),
			content: decodeSpans(needListKey(block, "content"))}
		if count, ok := block["title_spans"].(int64); ok {
			decoded.titleSpans = &count
		}
		if entity, ok := block["title_entity"].(int64); ok {
			decoded.titleEntity = &entity
		}
		if marker, ok := block["item_marker"].(map[string]any); ok {
			decoded.marker = markerFromMap(marker)
		}
		blocks = append(blocks, decoded)
	}
	return blocks
}

func decodeStructure(structure map[string]any) *structureIn {
	decoded := &structureIn{verified: needKey(structure, "status") == "verified"}
	for _, value := range needListKey(structure, "nodes") {
		node := needMap(value)
		item := &structureNodeIn{id: needIntKey(node, "id"), role: needStrKey(node, "role")}
		if first, ok := node["continues"].(int64); ok {
			item.continues = &first
		}
		for _, child := range needListKey(node, "content") {
			entry := needMap(child)
			if block, isBlock := entry["block"]; isBlock {
				id := needString(block)
				item.content = append(item.content, structureItemIn{block: &id})
				continue
			}
			item.content = append(item.content, structureItemIn{structure: needIntKey(entry, "structure")})
		}
		decoded.nodes = append(decoded.nodes, item)
	}
	displaced, _ := structure["displaced"].([]any)
	decoded.displaced = len(displaced)
	return decoded
}

func titleNoteIDs(raw any) map[int64]bool {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	ids := map[int64]bool{}
	for _, item := range list {
		row, isMap := item.(map[string]any)
		if !isMap || row["code"] != "footnote_title_note" {
			continue
		}
		if id, isInt := row["note"].(int64); isInt {
			ids[id] = true
		}
	}
	return ids
}

func decodeNote(note map[string]any) *noteIn {
	decoded := &noteIn{id: needIntKey(note, "id"), entity: needIntKey(note, "entity"), parent: needIntKey(note, "parent"),
		number: needStrKey(note, "number"), structure: decodeStructure(needMapKey(note, "structure")),
		blocks: decodeBlocks(needListKey(note, "blocks"))}
	if rawKind, ok := note["note_kind"].(string); ok && NoteKind(rawKind).Valid() {
		decoded.noteKind = NoteKind(rawKind)
	}
	for _, value := range needListKey(note, "labels") {
		label := needMap(value)
		entry := noteLabelIn{text: needStrKey(label, "text"), block: needStrKey(label, "block")}
		entry.style, entry.hasStyle = readingStyle(label)
		if occurrence, ok := label["occurrence"].(string); ok {
			entry.occurrence = &occurrence
		}
		decoded.labels = append(decoded.labels, entry)
	}
	for _, value := range needListKey(note, "callsites") {
		callsite := needMap(value)
		decoded.callsites = append(decoded.callsites, Callsite{ID: needStrKey(callsite, "id"), Block: needStrKey(callsite, "block")})
	}
	return decoded
}

func decodeTarget(target map[string]any) *targetIn {
	decoded := &targetIn{grid: strField(target, "grid"), cell: strField(target, "cell"), label: needStrKey(target, "label"), number: needStrKey(target, "number"),
		counter: strField(target, "counter"), block: optional[string](target, "block"), row: optional[string](target, "row"), kind: optional[string](target, "kind"),
		anchor: optional[string](target, "anchor"), pdfSHA: optional[string](target, "pdf_sha256"), count: optional[int64](target, "count")}
	if decoded.row == nil && decoded.block == nil && (decoded.kind == nil || *decoded.kind != "document_page_total") {
		needKey(target, "block")
	}
	return decoded
}

func optional[T any](m map[string]any, key string) *T {
	value, ok := m[key].(T)
	if !ok {
		return nil
	}
	return &value
}

func decodeSpans(values []any) []*spanIn {
	spans := make([]*spanIn, 0, len(values))
	for _, value := range values {
		spans = append(spans, decodeSpan(needMap(value)))
	}
	return spans
}

func decodeSpan(span map[string]any) *spanIn {
	decoded := &spanIn{kind: needStrKey(span, "type"), text: optional[string](span, "text"), color: optional[string](span, "color"),
		lang: optional[string](span, "lang"), glyphName: optional[string](span, "glyph_name"), decoration: optional[string](span, "decoration"),
		script: optional[string](span, "script"), lineBreak: span["line_break"] == true, citation: optional[int64](span, "citation"),
		citationLink: optional[int64](span, "citation_link"), entry: optional[int64](span, "bibliography_entry"),
		externalLink: optional[int64](span, "external_link")}
	decoded.style, decoded.hasStyle = readingStyle(span)
	if id, ok := span["id"].(string); ok {
		decoded.id = id
	}
	switch decoded.kind {
	case "text":
		decoded.text = new(needStrKey(span, "text"))
	case "math":
		decoded.occurrence, decoded.display = needStrKey(span, "occurrence"), span["display"] == true
		decoded.use = optionalUse(span)
		if link, ok := span["link"].(map[string]any); ok {
			decoded.link = &spanIn{target: new(needStrKey(link, "target")), resolved: decodeResolved(link)}
		}
	case "reference":
		decoded.mathTextBox, decoded.use = optional[string](span, "mtext"), optionalUse(span)
		decoded.page = optional[string](span, "page")
		decoded.text, decoded.resolved, decoded.reference = new(needStrKey(span, "text")), decodeResolved(span), span["reference"]
		if !decoded.resolved.unresolved() {
			decoded.target = new(needStrKey(span, "target"))
		} else {
			decoded.target = optional[string](span, "target")
		}
	case "note_reference":
		decoded.text, decoded.id = new(needStrKey(span, "text")), needStrKey(span, "id")
		decoded.note = new(needIntKey(span, "note"))
	case "symbol":
		decoded.name = optional[string](span, "name")
		if mark, ok := span["image"].(map[string]any); ok {
			decoded.image = decodeSpan(mark)
		}
	case "image":
		decodeImage(decoded, span)
	case "rule":
		decoded.rule = readRule(span)
	case "table_grid":
		decoded.id, decoded.grid = needStrKey(span, "id"), decodeGrid(needMapKey(span, "grid"))
	}
	return decoded
}

func decodeResolved(span map[string]any) resolvedIn {
	return resolvedIn{block: optional[string](span, "target_block"), row: optional[string](span, "target_row"),
		pageTotal: optional[string](span, "target_page_total")}
}

func decodeImage(s *spanIn, span map[string]any) {
	s.sha256, s.filename, s.graphicUse = needStrKey(span, "sha256"), optional[string](span, "filename"), span["graphic_use"]
	s.id, s.widthSP, s.heightSP, s.depthSP = needStrKey(span, "id"), needKey(span, "width_sp"), needKey(span, "height_sp"), span["depth_sp"]
	_, s.hasDepth = span["depth_sp"]
	s.placement, _ = span["placement"].(map[string]any)
	if _, placed := span["placement"]; placed && s.placement == nil {
		s.placement = needMapKey(span, "placement")
	}
	if rendered, ok := span["rendered_from"].(map[string]any); ok {
		s.rendered, s.isRendered = rendered["graphic"], true
	}
}

func decodeGrid(grid map[string]any) *gridIn {
	if grid["schema_version"] != tablemodel.Version {
		return &gridIn{shape: GridFromMap(grid)}
	}
	shape := newFields(grid)
	delete(shape.rest, "cells")
	decoded := &gridIn{shape: gridFromFields(shape)}
	for _, value := range needListKey(grid, "cells") {
		cell := needMap(value)
		fields := newFields(cell)
		delete(fields.rest, "content")
		delete(fields.rest, tablemodel.BlocksKey)
		entry := &cellIn{shape: cellFromFields(fields), id: needKey(cell, "id"), content: decodeSpans(needListKey(cell, "content"))}
		if blocks, ok := cell[tablemodel.BlocksKey].([]any); ok {
			entry.blocks, entry.hasBlocks = decodeCellBlocks(blocks), true
		} else if blocks, present := cell[tablemodel.BlocksKey]; present {
			keepField(&entry.shape.Extra, tablemodel.BlocksKey, blocks)
		}
		decoded.cells = append(decoded.cells, entry)
	}
	return decoded
}

func decodeCellBlocks(values []any) []*cellBlockIn {
	blocks := make([]*cellBlockIn, 0, len(values))
	for _, value := range values {
		block := needMap(value)
		decoded := &cellBlockIn{kind: needStrKey(block, "type"), span: block["range"], list: optional[string](block, "list"),
			caption: optional[int64](block, "caption")}
		if inner, ok := block["children"].([]any); ok {
			decoded.children = decodeCellBlocks(inner)
		}
		blocks = append(blocks, decoded)
	}
	return blocks
}

// Read optional observed fonts without validating them until their span or note is built.
func readingStyle(row map[string]any) (*Style, bool) {
	raw, present := row["style"]
	record, ok := raw.(map[string]any)
	if !ok {
		return nil, present
	}
	return StyleFromMap(record), true
}

// Only these painted-rule fields pass from the reading into the document.
// Keep an ill-typed dimension at the wire boundary for the ordinary rule refusal.
func readRule(row map[string]any) *Span {
	rule := &Span{Type: "rule"}
	rule.WidthSP = ruleField[int64](row, "width_sp", &rule.Extra)
	rule.HeightSP = ruleField[int64](row, "height_sp", &rule.Extra)
	rule.DepthSP = ruleField[int64](row, "depth_sp", &rule.Extra)
	rule.MarginLeftSP = ruleField[int64](row, "margin_left_sp", &rule.Extra)
	rule.MarginRightSP = ruleField[int64](row, "margin_right_sp", &rule.Extra)
	rule.Color = ruleField[string](row, "color", &rule.Extra)
	return rule
}

func ruleField[T any](row map[string]any, key string, extra *map[string]any) *T {
	if field := optional[T](row, key); field != nil {
		return field
	}
	if raw, exists := row[key]; exists {
		keepField(extra, key, raw)
	}
	return nil
}

func optionalUse(span map[string]any) *int64 {
	if span["use"] == nil {
		return nil
	}
	return new(needIntKey(span, "use"))
}
