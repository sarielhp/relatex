package extlinks

import (
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// ProjectRecord projects the typed graph from the inspection and document records.
func ProjectRecord(root string, inspection, document map[string]any, uid func(int64) string) (_ *Graph, err error) {
	return ProjectUses(inspection, uid, func() ([]string, error) {
		uses := []string{}
		for _, entry := range readLocations(root, document, false) {
			value := requireObj(entry.value)[Field]
			if value != nil && value != false {
				id, _ := value.(string)
				uses = append(uses, id)
			}
		}
		return uses, nil
	})
}

// ProjectUses projects the executed link definitions, reading document uses only when the collection ran.
func ProjectUses(inspection map[string]any, uid func(int64) string, readUses func() ([]string, error)) (_ *Graph, err error) {
	defer recoverRecord(&err)
	rows := []map[string]any{}
	typed, _ := inspection["typed_records"].([]any)
	for _, value := range typed {
		row := requireObj(value)
		if row["kind"] == "external_link" && row["type"] == "definition" {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 && inspection["external_link_collection"] != "hyperref-execution-1" {
		return nil, nil
	}
	definitions := links.Definitions(rows)
	items := make(map[string]LinkItem, len(definitions))
	for _, id := range sortedKeys(definitions) {
		row := definitions[id]
		if _, unsupported := row["unsupported"]; unsupported {
			continue
		}
		href, _ := row["href"].(string) // Definitions has decoded and checked this field.
		items[uid(id)] = LinkItem{Href: href, Native: id}
	}
	uses, err := readUses()
	if err != nil {
		return nil, err
	}
	return selectGraph(items, uses)
}

// Record encodes the graph with the canonical JSON field names and integer types.
func (g *Graph) Record() map[string]any {
	if g == nil {
		return nil
	}
	record := map[string]any{"schema_version": g.SchemaVersion, "items": nil}
	if g.Items == nil {
		return record
	}
	items := make(map[string]any, len(g.Items))
	for id, item := range g.Items {
		items[id] = map[string]any{"href": item.Href, "native": item.Native}
	}
	record["items"] = items
	return record
}

// GraphFromCanonical decodes record only when it has the exact canonical external_links shape
// (keys schema_version and items, string schema_version, and nil or object items whose entries
// carry only href string and native int64). Returning (nil, false) lets callers keep noncanonical
// records untouched in Extra for byte-identical round-tripping.
func GraphFromCanonical(record map[string]any) (*Graph, bool) {
	if record == nil || !hasKeys(record, "items", "schema_version") {
		return nil, false
	}
	version, ok := record["schema_version"].(string)
	if !ok {
		return nil, false
	}
	graph := &Graph{SchemaVersion: version}
	rawItems := record["items"]
	if rawItems == nil {
		return graph, true
	}
	items, ok := rawItems.(map[string]any)
	if !ok || items == nil {
		return nil, false
	}
	graph.Items = make(map[string]LinkItem, len(items))
	for id, value := range items {
		item, isMap := value.(map[string]any)
		if !isMap || !hasKeys(item, "href", "native") {
			return nil, false
		}
		href, hrefOK := item["href"].(string)
		native, nativeOK := item["native"].(int64)
		if !hrefOK || !nativeOK {
			return nil, false
		}
		graph.Items[id] = LinkItem{Href: href, Native: native}
	}
	return graph, true
}

// GraphFromRecord decodes fields for typed validation. CheckRecord additionally
// checks the exact raw item shapes and distinguishes malformed input values.
func GraphFromRecord(record map[string]any) *Graph {
	if record == nil {
		return nil
	}
	version, _ := record["schema_version"].(string)
	graph := &Graph{SchemaVersion: version}
	if raw, ok := record["items"].(map[string]any); ok && raw != nil {
		graph.Items = make(map[string]LinkItem, len(raw))
		for id, value := range raw {
			item, _ := value.(map[string]any)
			href, _ := item["href"].(string)
			native, _ := item["native"].(int64)
			graph.Items[id] = LinkItem{Href: href, Native: native}
		}
	}
	return graph
}

// CheckRecord validates the published schema in its original read order.
func CheckRecord(root string, document map[string]any) (err error) {
	defer recoverRecord(&err)
	graphRaw := document["external_links"]
	var used []map[string]any
	for _, entry := range readLocations(root, document, false) {
		span := requireObj(entry.value)
		if _, ok := span[Field]; ok {
			used = append(used, span)
		}
	}
	if graphRaw == nil && len(used) == 0 {
		return nil
	}
	items := validGraph(graphRaw)
	if document["schema_version"] != "paper-0.2" {
		return refusal("Executed links require paper-0.2")
	}
	graph := &Graph{SchemaVersion: Version, Items: make(map[string]LinkItem, len(items))}
	for _, key := range sortedKeys(items) {
		item, isMap := items[key].(map[string]any)
		native, isInt := item["native"].(int64)
		if !nodeID.MatchString(key) || !isMap || !hasKeys(item, "href", "native") || !isInt || native <= 0 {
			return refusal("Malformed external link identity")
		}
		href, hrefErr := ReadHref(getField(item, "href"))
		if hrefErr != nil {
			return hrefErr
		}
		graph.Items[key] = LinkItem{Href: href, Native: native}
	}
	spans := make([]LinkedSpan, len(used))
	for i, span := range used {
		spans[i] = decodeLinkedSpan(span)
	}
	if coverageErr := validateCoverage(graph, spans); coverageErr != nil {
		return refusal(coverageErr.Error())
	}
	if spanErr := validateSpans(graph, spans); spanErr != nil {
		return refusal(spanErr.Error())
	}
	return nil
}

func decodeLinkedSpan(span map[string]any) LinkedSpan {
	linkID, _ := getField(span, Field).(string)
	kind, _ := getField(span, "type").(string)
	_, cited := span["citation_link"]
	source, _ := span["source"].(string)
	result := LinkedSpan{LinkID: linkID, SpanType: kind, HasCitationLink: cited, Source: source}
	if kind == "image" {
		result.WidthSP = getInt(span, "width_sp")
		result.HeightSP = getInt(span, "height_sp")
	}
	return result
}

func validGraph(value any) map[string]any {
	graph, ok := value.(map[string]any)
	if !ok || !hasKeys(graph, "items", "schema_version") || graph["schema_version"] != Version {
		stagefail.Fail("External link graph is missing or malformed")
	}
	items, ok := graph["items"].(map[string]any)
	if !ok {
		stagefail.Fail("undefined method 'each' for %T", graph["items"])
	}
	return items
}

// ReadHref checks an href at a schema edge, preserving the refusal for non-string values.
func ReadHref(value any) (string, error) {
	href, ok := value.(string)
	if !ok {
		return "", refusal("Unsafe external link characters")
	}
	reason, err := links.SafeHref(href)
	if err != nil {
		return "", err
	}
	if reason != "" {
		return "", refusal(reason)
	}
	return href, nil
}

// locationRecord carries the original block, cell and value at the document schema edge.
// Positions are zero-based. A cell location includes the position of its outer table span.
type locationRecord struct {
	block, cell, value any
	span, tableSpan    int64
	inCell             bool
}

func (l locationRecord) record(includeTable bool) map[string]any {
	result := map[string]any{"block": copyDescriptorValue(l.block), "span": l.span}
	if l.inCell {
		result["cell"] = copyDescriptorValue(l.cell)
		if includeTable {
			result["table_span"] = l.tableSpan
		}
	}
	return result
}

// Locations encodes the document locations consumed by front matter.
func Locations(root string, document map[string]any, presentation bool) []map[string]any {
	locations := readLocations(root, document, presentation)
	result := make([]map[string]any, len(locations))
	for i, location := range locations {
		record := location.record(true)
		record["value"] = location.value
		result[i] = record
	}
	return result
}

func readLocations(root string, document map[string]any, presentation bool) []locationRecord {
	result := []locationRecord{}
	nodes := getObj(document, "nodes")
	for _, block := range getList(document, "block_order") {
		node := requireObj(fetchKey(nodes, block))
		for index, value := range getList(node, "content") {
			span := requireObj(value)
			if span["type"] != "table_grid" {
				result = append(result, locationRecord{block: block, span: int64(index), value: span})
				continue
			}
			grid, _ := span["grid"].(map[string]any)
			if grid["schema_version"] == tablemodel.Version {
				table := locationRecord{block: block, tableSpan: int64(index), inCell: true}
				result = appendCellLocations(result, table, inline.Cells(root, span, presentation))
			}
		}
	}
	return result
}

func appendCellLocations(out []locationRecord, loc locationRecord, cells []map[string]any) []locationRecord {
	for _, cell := range cells {
		for position, item := range getList(cell, "content") {
			loc.cell, loc.span, loc.value = getField(cell, "id"), int64(position), item
			out = append(out, loc)
		}
	}
	return out
}

// Resolve is the front matter compatibility adapter for resolving an inline span.
func Resolve(document, link map[string]any) map[string]any {
	content := getList(requireObj(fetchKey(getObj(document, "nodes"), getField(link, "block"))), "content")
	position := int(getInt(link, "span"))
	if _, inCell := link["cell"]; !inCell {
		return requireObj(listAt(content, position))
	}
	for _, value := range content {
		span := requireObj(value)
		if span["type"] != "table_grid" {
			continue
		}
		for _, cell := range getList(getObj(span, "grid"), "cells") {
			if item := requireObj(cell); canonjson.Equal(getField(item, "id"), getField(link, "cell")) {
				return requireObj(listAt(getList(item, "content"), position))
			}
		}
	}
	stagefail.Fail("External link has no owned table cell")
	return nil
}

// ReadProjectionRecords reads link locations and, when needed, executed descriptors from document JSON.
func ReadProjectionRecords(root string, document map[string]any, sourceLinks bool) (locations, descriptors []map[string]any, err error) {
	defer schema.Recover(&err)
	if _, ordered := document["block_order"]; ordered {
		locations = Locations(root, document, false)
		for _, place := range locations {
			getObj(place, "value")
		}
	}
	if !sourceLinks {
		descriptors = NativeDescriptors(root, document, false)
	}
	return locations, descriptors, nil
}

// ResolveChecked resolves a source link at the document JSON boundary.
func ResolveChecked(document, link map[string]any) (_ map[string]any, err error) {
	defer stagefail.Recover(&err)
	return Resolve(document, link), nil
}

// MathText is the front matter compatibility adapter for the text of a formula.
func MathText(mathml string) string {
	out, err := MathTextOf(mathml)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return out
}

func refusal(message string) stagefail.Failure { return stagefail.Failure{Message: message} }

func recoverRecord(err *error) {
	if r := recover(); r != nil {
		if failure, ok := r.(error); ok {
			*err = failure
			return
		}
		panic(r)
	}
}

func hasKeys(m map[string]any, keys ...string) bool {
	if len(m) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

func fetchKey(m map[string]any, key any) any {
	name, _ := key.(string)
	value, ok := m[name]
	if !ok {
		bytes, err := canonjson.Marshal(key)
		if err != nil {
			bytes = []byte("nil")
		}
		panic(stagefail.Failure{Message: "key not found: " + string(bytes), Lookup: true})
	}
	return value
}

func getField(m map[string]any, key string) any {
	val, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return val
}

func listAt(list []any, i int) any {
	if i < 0 || i >= len(list) {
		stagefail.IndexFail(i, len(list))
	}
	return list[i]
}

func requireObj(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func getObj(m map[string]any, key string) map[string]any { return requireObj(getField(m, key)) }

func getList(m map[string]any, key string) []any {
	v := getField(m, key)
	l, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return l
}

func getStr(m map[string]any, key string) string {
	v := getField(m, key)
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

func getInt(m map[string]any, key string) int64 {
	v := getField(m, key)
	n, ok := v.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", v)
	}
	return n
}

func sortedKeys[K interface{ ~int64 | ~string }, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
