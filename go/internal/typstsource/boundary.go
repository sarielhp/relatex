package typstsource

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Write is TypstSourceExport.new(document, directory:).write! and its losses: main.typ, its
// images in figs/ and relatex's Typst in prefix.typ.
func Write(document map[string]any, directory, root string) (report map[string]any, losses []any) {
	return WriteWith(document, directory, root, nil)
}

// WriteWith is Write with the conversion's bibliography inputs: a styled bibliography when they make
// one (decision 172); the report's "bibliography" records the choice.
func WriteWith(document map[string]any, directory, root string, bibliography *Bibliography) (report map[string]any, losses []any) {
	return WriteWithLayout(document, nil, directory, root, bibliography)
}

// WriteWithLayout is WriteWith with the bundle's layout record: the page geometry the
// document model does not record (page size, text block, columns) is derived from the
// layout's first part (pagesetup.go), its float caption heads from every part; a nil
// or unreadable layout leaves the A4 default.
func WriteWithLayout(document, layout map[string]any, directory, root string, bibliography *Bibliography) (report map[string]any, losses []any) {
	paperdoc.Validate(document, root)
	doc := paperdoc.FromMap(document)
	typedReport, typedLosses := writeTyped(doc, document, layout, directory, root, bibliography)
	return reportToMap(typedReport), lossesToAny(typedLosses)
}

func fail(format string, args ...any) {
	stagefail.Fail(format, args...)
}

func lookupFail(message string) {
	panic(stagefail.Failure{Message: message, Lookup: true})
}

func recoverLoss(recovered any) (string, bool) {
	failure, ok := recovered.(stagefail.Failure)
	if !ok || failure.Lookup {
		return "", false
	}
	return failure.Message, true
}

func reportToMap(r Report) map[string]any {
	anchors := make([]any, len(r.AnchorLabels))
	for index, name := range r.AnchorLabels {
		anchors[index] = name
	}
	m := map[string]any{
		"labels":                r.Labels,
		"frozen_references":     r.FrozenReferences,
		"unexpressed_citations": r.UnexpressedCitations,
		"losses":                r.Losses,
		"collapsed_displays":    r.CollapsedDisplays,
		"anchor_labels":         anchors,
	}
	if r.Bibliography != nil {
		m["bibliography"] = bibReportToMap(r.Bibliography)
	}
	return m
}

func bibReportToMap(b *BibReport) map[string]any {
	names := make([]any, len(b.Names))
	for index, name := range b.Names {
		names[index] = name
	}
	var style any
	if b.Style != nil {
		style = map[string]any{"name": b.Style.Name, "path": b.Style.Path, "sha256": b.Style.SHA256, "origin": b.Style.Origin}
	}
	databases := make([]any, len(b.Databases))
	for index, db := range b.Databases {
		var sha any
		if db.SHA256 != nil {
			sha = *db.SHA256
		}
		databases[index] = map[string]any{"path": db.Path, "sha256": sha}
	}
	m := map[string]any{
		"status":    b.Status,
		"processor": b.Processor,
		"names":     names,
		"path":      b.Path,
		"style":     style,
		"databases": databases,
		"entries":   b.Entries,
	}
	if len(b.Differing) > 0 {
		diff := make([]any, len(b.Differing))
		for index, entry := range b.Differing {
			diff[index] = map[string]any{"key": entry.Key, "field": entry.Field, "latex": entry.Latex, "typst": entry.Typst}
		}
		m["differing"] = diff
	}
	if b.Reason != "" {
		m["reason"] = b.Reason
	}
	return m
}

func lossesToAny(losses []Loss) []any {
	result := make([]any, len(losses))
	for index, loss := range losses {
		result[index] = map[string]any{"node": loss.Node, "reason": loss.Reason}
	}
	return result
}

func typstObj(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func typstField(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func decodeCitations(doc *paperdoc.Document) citationGraph {
	graph := citationGraph{calls: map[string]citationCall{}}
	if doc == nil || doc.Citations == nil {
		return graph
	}
	for _, value := range sliceOf(doc.Citations["calls"]) {
		call := typstObj(value)
		id := jsonToS(typstField(call, "id"))
		graph.calls[id] = citationCall{id: id, keys: stringListAny(typstField(call, "keys"))}
	}
	for _, value := range sliceOf(doc.Citations["entries"]) {
		entry := typstObj(value)
		rawBlocks, ok := typstField(entry, "blocks").([]any)
		if !ok {
			stagefail.Fail("expected an array, got %T", entry["blocks"])
		}
		blocks := make([]string, 0, len(rawBlocks))
		for _, b := range rawBlocks {
			if b != nil {
				blocks = append(blocks, jsonToS(b))
			}
		}
		firstBlock := ""
		if len(rawBlocks) > 0 && rawBlocks[0] != nil {
			firstBlock = jsonToS(rawBlocks[0])
		}
		graph.entries = append(graph.entries, citationEntry{
			id:         jsonToS(typstField(entry, "id")),
			key:        jsonToS(typstField(entry, "key")),
			number:     jsonToS(typstField(entry, "number")),
			firstBlock: firstBlock,
			blocks:     blocks,
		})
	}
	return graph
}

func decodeFrontmatter(doc *paperdoc.Document) frontMatterData {
	front, ok := doc.FrontmatterRecord()
	if !ok {
		return frontMatterData{}
	}
	data := frontMatterData{
		title:          jsonToS(front["title"]),
		abstractBlocks: stringListAny(front["abstract_blocks"]),
	}
	for _, value := range sliceOf(front["authors"]) {
		author := typstObj(value)
		data.authors = append(data.authors, authorInfo{
			name:         jsonToS(author["name"]),
			affiliations: stringListAny(author["affiliations"]),
			emails:       stringListAny(author["emails"]),
		})
	}
	return data
}

func decodeLanguage(doc *paperdoc.Document) languageData {
	if doc == nil || doc.Language == nil {
		return languageData{}
	}
	return languageData{
		present: true,
		tag:     jsonToS(doc.Language["tag"]),
		source:  jsonToS(doc.Language["source"]),
	}
}

func decodeExternalLinks(doc *paperdoc.Document) map[string]string {
	hrefs := map[string]string{}
	if doc == nil || doc.ExternalLinks == nil {
		return hrefs
	}
	for _, value := range sliceOf(doc.ExternalLinks["links"]) {
		row := typstObj(value)
		if target := linkTarget(row); target != "" {
			hrefs[jsonToS(row["id"])] = target
		}
	}
	if items, ok := doc.ExternalLinks["items"].(map[string]any); ok {
		for id, row := range items {
			if record, isMap := row.(map[string]any); isMap {
				if target := linkTarget(record); target != "" {
					hrefs[id] = target
				}
			}
		}
	}
	return hrefs
}

func linkTarget(row map[string]any) string {
	for _, field := range []string{"href", "uri", "url"} {
		if value := row[field]; value != nil && value != false {
			return jsonToS(value)
		}
	}
	return ""
}

func (e *exporter) strictExternalHref(span *paperdoc.Span) string {
	href := paperdoc.ExternalHrefDoc(e.document, span)
	if text, ok := href.(string); ok {
		return text
	}
	fail("expected a string, got %T", href)
	return ""
}

func (e *exporter) rawDocument() map[string]any {
	if raw, ok := e.rawDoc.(map[string]any); ok && raw != nil {
		return raw
	}
	var raw map[string]any
	if e.document != nil {
		raw = e.document.Map()
	} else {
		raw = map[string]any{}
	}
	e.rawDoc = raw
	return raw
}

func (e *exporter) materializeImageFile(span *paperdoc.Span) string {
	if span.Asset == nil {
		lookupFail(`key not found: "asset"`)
	}
	assetID := *span.Asset
	keyBytes, err := canonjson.Marshal([]any{assetID, span.Placement})
	if err != nil {
		fail("%v", err)
	}
	key := string(keyBytes)
	if name, ok := e.writtenImages[key]; ok {
		return name
	}
	rawDoc := e.rawDocument()
	items := typstObj(typstField(typstObj(typstField(rawDoc, "assets")), "items"))
	asset, ok := items[assetID].(map[string]any)
	if !ok {
		lookupFail("key not found: " + assetID)
	}
	figure := mediamodel.NewMediaAsset(asset)
	item := figure.Representation("typst", span.Placement)
	rawMime := typstField(item, "mime_type")
	mimeType, isStr := rawMime.(string)
	if !isStr {
		stagefail.Fail("expected a string, got %T", rawMime)
	}
	extension, known := mediamodel.Extensions[mimeType]
	if !known {
		fail("key not found: %s", typstString(mimeType))
	}
	if e.names == nil {
		e.names = figures.Stems(e.root, rawDoc)
	}
	if err := os.MkdirAll(filepath.Join(e.directory, figuresDirectory), 0o755); err != nil {
		fail("%v", err)
	}
	rawSHA := typstField(item, "sha256")
	sha, isSHAStr := rawSHA.(string)
	if !isSHAStr {
		stagefail.Fail("expected a string, got %T", rawSHA)
	}
	name := figuresDirectory + "/" + figure.Materialize(filepath.Join(e.directory, figuresDirectory), "typst", span.Placement,
		e.names.Claim(sha, e.names.Stem(assetID, span.Map())+"."+extension))
	e.writtenImages[key] = name
	return name
}

func semanticsUntitled(s *paperdoc.Semantics) bool {
	return s != nil && s.Extra["untitled"] == true
}

func semanticsCounterRegister(s *paperdoc.Semantics) (string, bool) {
	if s == nil {
		return "", false
	}
	if s.CounterRegister != nil {
		return strconv.FormatInt(*s.CounterRegister, 10), true
	}
	if value := s.Extra["counter_register"]; value != nil && value != false {
		return fmt.Sprint(value), true
	}
	return "", false
}

func intOrExtraString(value *int64, extra map[string]any, key string) (string, bool) {
	if value != nil {
		return strconv.FormatInt(*value, 10), true
	}
	if raw := extra[key]; raw != nil && raw != false {
		return jsonToS(raw), true
	}
	return "", false
}

func semanticsEntity(s *paperdoc.Semantics) (string, bool) {
	if s == nil {
		return "", false
	}
	return intOrExtraString(s.Entity, s.Extra, "entity")
}

func spanCitationID(span *paperdoc.Span) (string, bool) {
	if span == nil {
		return "", false
	}
	return intOrExtraString(span.Citation, span.Extra, "citation")
}

func noteCallsiteCount(note *paperdoc.Node) int {
	if note == nil {
		return 0
	}
	if note.HasNote {
		return len(note.Callsites)
	}
	return len(sliceOf(note.Extra["callsites"]))
}

func sliceOf(value any) []any {
	items, _ := value.([]any)
	return items
}

func stringListAny(value any) []string {
	items := sliceOf(value)
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, jsonToS(item))
	}
	return result
}

func jsonToS(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	}
	bytes, err := canonjson.Marshal(value)
	if err != nil {
		fail("%v", err)
	}
	return string(bytes)
}
