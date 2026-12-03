package bookindex

import (
	"iter"
	"slices"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Project is the index graph of a paper document, nil when the paper issued no index entry and
// typeset no index.
func Project(inspection map[string]any, uid func(scope string, key any) string) (map[string]any, []Diagnostic) {
	rawBlocks := fetchArray(fetchObj(inspection, "reading"), "blocks")
	rawDiags, _ := inspection["diagnostics"].([]any)
	rawTyped, _ := inspection["typed_records"].([]any)
	graph, diags := ProjectTyped(decodeBlocks(rawBlocks), decodeRows(objects(rawDiags), objects(rawTyped)), uid)
	return graph.Record(), diags
}

// DecodeInput reads the block owners, anchors and typeset index entries in inspection order.
func DecodeInput(rawBlocks []any, diagnostics, typed []map[string]any) (_ []BlockInput, _ []StreamRow, err error) {
	defer stagefail.Recover(&err)
	return decodeBlocks(rawBlocks), decodeRows(slices.Values(diagnostics), slices.Values(typed)), nil
}

func decodeBlocks(rawBlocks []any) []BlockInput {
	blocks := make([]BlockInput, 0, len(rawBlocks))
	for _, value := range rawBlocks {
		block := asObj(value)
		owner, hasOwner := block["owner"].(int64)
		blocks = append(blocks, BlockInput{
			ID:       fetchKey(block, "id"),
			HasOwner: hasOwner,
			Owner:    owner,
			Content:  decodeSpans(fetchArray(block, "content")),
		})
	}
	return blocks
}

func decodeRows(diagnostics, typed iter.Seq[map[string]any]) []StreamRow {
	var rows []StreamRow
	for row := range diagnostics {
		if row["code"] == "index_anchor" {
			owner, _ := row["owner"].(int64)
			rows = append(rows, StreamRow{
				Code: "index_anchor", Anchor: asInt64(row["anchor"]), Key: ojson.ToS(row["key"]),
				Printed: ojson.ToS(row["printed"]), Name: ojson.ToS(row["name"]), Owner: owner,
			})
		}
	}
	for row := range typed {
		if row["kind"] != "index" {
			continue
		}
		switch row["type"] {
		case "source":
			part, _ := row["part"].(int64)
			rows = append(rows, StreamRow{
				Code: "index_source", File: ojson.ToS(row["file"]), Part: part,
				Missing: row["missing"] == true, Text: ojson.ToS(row["text"]),
			})
		case "item":
			rows = append(rows, StreamRow{Code: "index_item", Level: asInt64(row["level"])})
		case "item_owner":
			rows = append(rows, StreamRow{Code: "index_item_owner", Item: asInt64(row["item"]), Owner: asInt64(row["owner"])})
		}
	}
	return rows
}

func objects(list []any) iter.Seq[map[string]any] {
	return func(yield func(map[string]any) bool) {
		for _, value := range list {
			if !yield(asObj(value)) {
				return
			}
		}
	}
}

func decodeSpans(list []any) []SpanInput {
	out := make([]SpanInput, len(list))
	for i, value := range list {
		span := asObj(value)
		kind, _ := span["type"].(string)
		out[i] = SpanInput{Type: kind, Text: ojson.ToS(span["text"])}
	}
	return out
}

// Record encodes a projected index graph for document.json.
func (g *Graph) Record() map[string]any {
	if g == nil {
		return nil
	}
	anchors := make([]any, len(g.Anchors))
	for i, a := range g.Anchors {
		anchors[i] = map[string]any{"id": a.ID, "block": a.Block, "span": a.Span, "page": a.Page, "key": a.Key}
	}
	indexes := make([]any, len(g.Indexes))
	for i, idx := range g.Indexes {
		indexes[i] = indexRecordToMap(idx)
	}
	return map[string]any{"schema_version": g.SchemaVersion, "anchors": anchors, "indexes": indexes}
}

func indexRecordToMap(idx IndexRecord) map[string]any {
	entries := make([]any, len(idx.Entries))
	for i, entry := range idx.Entries {
		entries[i] = indexEntryToMap(entry)
	}
	return map[string]any{"source": idx.Source, "status": idx.Status, "entries": entries}
}

func indexEntryToMap(entry IndexEntry) map[string]any {
	locs := make([]any, len(entry.Locators))
	for i, loc := range entry.Locators {
		locs[i] = locatorToMap(loc)
	}
	m := map[string]any{"level": entry.Level, "term": entry.Term, "locators": locs}
	if entry.Block != "" {
		m["block"] = entry.Block
	}
	return m
}

func locatorToMap(loc PlacedLocator) map[string]any {
	if loc.Kind != "page" {
		return map[string]any{"kind": loc.Kind, "target": loc.Target}
	}
	m := map[string]any{"kind": "page", "text": loc.Text, "page": loc.Page, "anchors": stringSliceToAny(loc.Anchors)}
	if loc.Placed {
		m["block"] = loc.Block
		m["span"] = loc.Span
		m["start"] = loc.Start
	}
	return m
}

func stringSliceToAny(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// Validate checks a document's index graph.
func Validate(document map[string]any) {
	value, present := document["index"]
	if !present {
		return
	}
	raw, ok := value.(map[string]any)
	if !ok || !exactKeys(raw, "anchors", "indexes", "schema_version") || raw["schema_version"] != Version {
		stagefail.Fail("Index graph is malformed")
	}
	rawNodes := fetchObj(document, "nodes")
	nodes := make(map[string]DocNode, len(rawNodes))
	for id, v := range rawNodes {
		if m, isMap := v.(map[string]any); isMap {
			kind, _ := m["type"].(string)
			var content []SpanInput
			if list, has := m["content"].([]any); has {
				content = decodeSpans(list)
			}
			nodes[id] = DocNode{Type: kind, Content: content}
		}
	}
	graph := decodeGraph(raw)
	if err := ValidateGraph(nodes, graph); err != nil {
		stagefail.Fail("%s", err.Error())
	}
}

func decodeGraph(raw map[string]any) *Graph {
	g := &Graph{SchemaVersion: Version}
	for _, value := range fetchArray(raw, "anchors") {
		a := asObj(value)
		id := fetchStr(a, "id")
		block, isBlock := a["block"].(string)
		span, isSpan := a["span"].(int64)
		if !exactKeys(a, "block", "id", "key", "page", "span") || !isBlock || !isSpan {
			stagefail.Fail("Malformed index anchor")
		}
		g.Anchors = append(g.Anchors, AnchorRecord{ID: id, Block: block, Span: span, Page: ojson.ToS(a["page"]), Key: ojson.ToS(a["key"])})
	}
	for _, value := range fetchArray(raw, "indexes") {
		idx := IndexRecord{}
		for _, entryVal := range fetchArray(asObj(value), "entries") {
			entry := IndexEntry{}
			for _, locVal := range fetchArray(asObj(entryVal), "locators") {
				entry.Locators = append(entry.Locators, decodeLocator(asObj(locVal)))
			}
			idx.Entries = append(idx.Entries, entry)
		}
		g.Indexes = append(g.Indexes, idx)
	}
	return g
}

func decodeLocator(loc map[string]any) PlacedLocator {
	kind, _ := loc["kind"].(string)
	pl := PlacedLocator{Kind: kind}
	if kind != "page" {
		return pl
	}
	for _, id := range fetchArray(loc, "anchors") {
		name, ok := id.(string)
		if !ok {
			stagefail.Fail("Index link to an unknown anchor")
		}
		pl.Anchors = append(pl.Anchors, name)
	}
	if blockVal, placed := loc["block"]; placed {
		pl.Placed = true
		block, isBlock := blockVal.(string)
		if !isBlock {
			stagefail.Fail("Index page number outside a block")
		}
		pl.Block = block
		pl.Span = fetchIntVal(loc, "span")
		pl.Start = fetchIntVal(loc, "start")
		pl.Text = fetchStr(loc, "text")
	}
	return pl
}

// Links are the placed page numbers of a document's index with anchors.
func Links(document map[string]any) map[string][]map[string]any {
	result := map[string][]map[string]any{}
	graph, _ := document["index"].(map[string]any)
	indexes, _ := graph["indexes"].([]any)
	for _, value := range indexes {
		for _, entry := range fetchArray(asObj(value), "entries") {
			for _, item := range fetchArray(asObj(entry), "locators") {
				locator := asObj(item)
				anchors, _ := locator["anchors"].([]any)
				block, placed := locator["block"].(string)
				if !placed || len(anchors) == 0 {
					continue
				}
				result[block] = append(result[block], map[string]any{"span": locator["span"], "start": locator["start"],
					"text": locator["text"], "anchor": anchors[0]})
			}
		}
	}
	return result
}

// Anchors are the index anchors of a document by block node, in issue order.
func Anchors(document map[string]any) map[string][]map[string]any {
	result := map[string][]map[string]any{}
	graph, _ := document["index"].(map[string]any)
	anchors, _ := graph["anchors"].([]any)
	for _, value := range anchors {
		a := asObj(value)
		block := fetchStr(a, "block")
		result[block] = append(result[block], a)
	}
	return result
}

func exactKeys(m map[string]any, names ...string) bool {
	if len(m) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := m[name]; !ok {
			return false
		}
	}
	return true
}

func fetchKey(m map[string]any, key string) any {
	val, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return val
}

func asObj(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func asInt64(v any) int64 {
	n, ok := v.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", v)
	}
	return n
}

func fetchObj(m map[string]any, key string) map[string]any { return asObj(fetchKey(m, key)) }

func fetchArray(m map[string]any, key string) []any {
	v := fetchKey(m, key)
	list, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return list
}

func fetchStr(m map[string]any, key string) string {
	v := fetchKey(m, key)
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

func fetchIntVal(m map[string]any, key string) int64 { return asInt64(fetchKey(m, key)) }
