package extlinks

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

const testLinkID = "n-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const otherLinkID = "n-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func TestGraphRecordFromTypedFields(t *testing.T) {
	graph := &Graph{SchemaVersion: Version, Items: map[string]LinkItem{
		otherLinkID: {Href: "https://example.org/b", Native: 9223372036854775807},
		testLinkID:  {Href: "https://example.org/a", Native: 1},
	}}
	record := graph.Record()
	graph.Items[testLinkID] = LinkItem{}
	want := `{"items":{"` + testLinkID + `":{"href":"https://example.org/a","native":1},"` +
		otherLinkID + `":{"href":"https://example.org/b","native":9223372036854775807}},"schema_version":"external-links-1"}`
	assertRecordJSON(t, record, want)
	parsed, err := canonjson.Decode(strings.NewReader(want))
	if err != nil {
		t.Fatal(err)
	}
	decoded := GraphFromRecord(parsed.(map[string]any))
	record["items"].(map[string]any)[testLinkID] = map[string]any{}
	assertRecordJSON(t, decoded.Record(), want)

	assertRecordJSON(t, (&Graph{SchemaVersion: Version}).Record(), `{"items":null,"schema_version":"external-links-1"}`)
	assertRecordJSON(t, (&Graph{SchemaVersion: Version, Items: map[string]LinkItem{}}).Record(),
		`{"items":{},"schema_version":"external-links-1"}`)
	if absent := (*Graph)(nil).Record(); absent != nil {
		t.Fatalf("absent graph = %#v", absent)
	}
}

func assertRecordJSON(t *testing.T, record any, want string) {
	t.Helper()
	bytes, err := canonjson.Marshal(record)
	if err != nil || string(bytes) != want {
		t.Fatalf("record = %s, %v\nwant %s", bytes, err, want)
	}
}

func execution(id int64, href any) map[string]any {
	return map[string]any{"kind": "external_link", "type": "definition", "source": "hyperref-execution",
		"link": id, "href": href, "seq": id}
}

func linkDocument(spans ...any) map[string]any {
	content := append([]any{}, spans...)
	return map[string]any{"schema_version": "paper-0.2", "block_order": []any{"n-block"},
		"nodes": map[string]any{"n-block": map[string]any{"content": content}}}
}

func linkSpan(link any, kind string) map[string]any {
	return map[string]any{"type": kind, "text": "ref", Field: link}
}

func TestProjectSelectsExecutedDefinitionsInIdentityOrder(t *testing.T) {
	inspection := map[string]any{"typed_records": []any{execution(5, " https://example.org/a [2] "),
		execution(2, "https://example.org/unused"), execution(4, "about:blank")}}
	doc := linkDocument(linkSpan(testLinkID, "text"), linkSpan(testLinkID, "math"),
		linkSpan(nil, "text"), linkSpan(false, "text"))
	var ids []int64
	graph, err := ProjectRecord("../../..", inspection, doc, func(id int64) string {
		ids = append(ids, id)
		if id == 5 {
			return testLinkID
		}
		return otherLinkID
	})
	if err != nil || !slices.Equal(ids, []int64{2, 5}) {
		t.Fatalf("UID calls = %v, projection error = %v", ids, err)
	}
	assertRecordJSON(t, graph.Record(), `{"items":{"`+testLinkID+
		`":{"href":"https://example.org/a%20%5B2%5D","native":5}},"schema_version":"external-links-1"}`)
	empty, err := ProjectRecord("../../..", map[string]any{"external_link_collection": "hyperref-execution-1"}, linkDocument(), nil)
	if err != nil {
		t.Fatal(err)
	}
	assertRecordJSON(t, empty.Record(), `{"items":{},"schema_version":"external-links-1"}`)
}

func TestProjectRecordRefusalOrder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rows   []any
		doc    map[string]any
		want   string
		lookup bool
	}{
		{"bad row before definitions", []any{execution(1, false), false}, nil, "expected an object, got bool", false},
		{"bad href before duplicate", []any{execution(1, false), execution(1, "")}, nil, "expected a string, got bool", false},
		{"duplicate before missing nodes", []any{execution(1, "https://example.org"), execution(1, "")}, nil,
			"Malformed or duplicate external-link execution", false},
		{"missing nodes", []any{execution(1, "https://example.org")}, nil, `key not found: "nodes"`, true},
		{"unsupported use", []any{execution(1, "about:blank")}, linkDocument(linkSpan(testLinkID, "text")),
			"Undeclared retained external link", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inspection := map[string]any{"typed_records": tc.rows}
			_, err := ProjectRecord("../../..", inspection, tc.doc, func(int64) string { return testLinkID })
			assertLinkRefusal(t, err, tc.want, tc.lookup)
		})
	}
}

func TestCheckRecordRefusalOrder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   func(map[string]any, map[string]any, map[string]any)
		want   string
		lookup bool
	}{
		{"locations before graph", func(d, _, _ map[string]any) { delete(d, "nodes"); d["external_links"] = 2 },
			`key not found: "nodes"`, true},
		{"graph before paper schema", func(d, _, _ map[string]any) { delete(d, "external_links"); delete(d, "schema_version") },
			"External link graph is missing or malformed", false},
		{"items type before paper schema", func(d, g, _ map[string]any) { g["items"] = false; delete(d, "schema_version") },
			"undefined method 'each' for bool", false},
		{"paper schema before item shape", func(d, g, _ map[string]any) {
			d["schema_version"] = "paper-0.1"
			g["items"] = map[string]any{"bad": false}
		},
			"Executed links require paper-0.2", false},
		{"sorted href check before later identity", func(_, g, _ map[string]any) {
			g["items"] = map[string]any{testLinkID: map[string]any{"href": false, "native": int64(1)}, otherLinkID: false}
		}, "Unsafe external link characters", false},
		{"image dimensions before coverage", func(_, _, s map[string]any) { s["type"], s[Field] = "image", otherLinkID },
			`key not found: "width_sp"`, true},
		{"coverage before nesting", func(_, _, s map[string]any) { s[Field], s["citation_link"] = nil, int64(1) },
			"External link graph coverage differs", false},
		{"citation field present", func(_, _, s map[string]any) { s["citation_link"] = nil },
			"Unsupported nested external/internal link", false},
		{"graph identity type", func(_, g, _ map[string]any) {
			g["items"] = map[string]any{testLinkID: map[string]any{"href": "https://example.org", "native": canonjson.Float(1)}}
		}, "Malformed external link identity", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			span := linkSpan(testLinkID, "text")
			doc := linkDocument(span)
			graph := (&Graph{SchemaVersion: Version, Items: map[string]LinkItem{testLinkID: {Href: "https://example.org", Native: 1}}}).Record()
			doc["external_links"] = graph
			tc.edit(doc, graph, span)
			assertLinkRefusal(t, CheckRecord("../../..", doc), tc.want, tc.lookup)
		})
	}
}

func assertLinkRefusal(t *testing.T, err error, want string, lookup bool) {
	t.Helper()
	var failure stagefail.Failure
	if !errors.As(err, &failure) || failure.Message != want || failure.Lookup != lookup {
		t.Fatalf("refusal = %#v, want %q (lookup %t)", err, want, lookup)
	}
}

func TestValidateOrcidDimensionsAndHref(t *testing.T) {
	href := "https://orcid.org/0000-0001-9416-1742"
	graph := &Graph{SchemaVersion: Version, Items: map[string]LinkItem{testLinkID: {Href: href, Native: 1}}}
	span := LinkedSpan{LinkID: testLinkID, SpanType: "image", Source: links.OrcidSource, WidthSP: 10, HeightSP: links.OrcidLogoLimitSP}
	if err := ValidateGraph("paper-0.2", graph, []LinkedSpan{span}); err != nil {
		t.Fatal(err)
	}
	span.HeightSP++
	if err := ValidateGraph("paper-0.2", graph, []LinkedSpan{span}); !errors.Is(err, linkError("A linked image is not the ORCID logo")) {
		t.Fatalf("typed refusal = %#v", err)
	}
	_, err := ReadHref("javascript:alert(1)")
	assertLinkRefusal(t, err, "Unsupported external link scheme or target", false)
}

func TestDescriptorRecordsPreserveTextMathAndImage(t *testing.T) {
	empty := map[string]any{"type": "text", "text": " \t", Field: "n-link"}
	math := map[string]any{"type": "math", "node": "n-math", Field: "n-link"}
	image := map[string]any{"type": "image", Field: "n-link"}
	doc := linkDocument(empty, math, image)
	doc["nodes"].(map[string]any)["n-math"] = map[string]any{"mathml": "<math><msqrt><mi>x</mi></msqrt></math>"}
	doc["external_links"] = map[string]any{"items": map[string]any{"n-link": map[string]any{"href": "https://example.org"}}}
	records, err := ReadDescriptors("../../..", doc, false)
	if err != nil || len(records) != 3 {
		t.Fatalf("descriptors = %v, %v", records, err)
	}
	assertRecordJSON(t, records[0], `{"block":"n-block","href":"https://example.org","id":"n-1ec0035152c8bc580d893bf4e44ffa9a4edd451ef4715d2bc6ad4bd7f7968a2b","span":0,"start":0,"text":" \t"}`)
	assertRecordJSON(t, records[1], `{"href":"https://example.org","id":"n-c0fe033b9e03ab43dddf9db43634014a1cbb9f104382f7cd6c60310b79a4148b","math_node":"n-math","text":"√x"}`)
	assertRecordJSON(t, records[2], `{"block":"n-block","href":"https://example.org","id":"n-369c90da5a2d3c4dc745bacb95a00b7807c0a6e9da390e6307960d81933d9fb7","span":2,"start":0,"text":""}`)
	if anchors, anchorErr := AnchoredRecords(doc, records); anchorErr != nil || len(anchors) != 2 {
		t.Fatalf("anchors = %v, %v", anchors, anchorErr)
	}
	delete(doc["nodes"].(map[string]any), "n-math")
	_, err = ReadDescriptors("../../..", doc, false)
	assertLinkRefusal(t, err, `key not found: "n-math"`, true)
}

func TestRichTableLocationsIncludeTheOuterSpan(t *testing.T) {
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "cell"}}}, nil)
	cells := grid["cells"].([]any)
	cell := cells[0].(map[string]any)
	cell["content"].([]any)[0].(map[string]any)[Field] = testLinkID
	doc := linkDocument(map[string]any{"type": "text", "text": "before"}, tablefixture.Span("table", grid))
	doc["external_links"] = (&Graph{SchemaVersion: Version, Items: map[string]LinkItem{
		testLinkID: {Href: "https://example.org", Native: 1},
	}}).Record()
	if err := CheckRecord("../../..", doc); err != nil {
		t.Fatal(err)
	}
	locations := Locations("../../..", doc, true)
	if len(locations) != 2 {
		t.Fatalf("locations = %v", locations)
	}
	record := locations[1]
	if record["span"] != int64(0) || record["table_span"] != int64(1) || record["cell"] != cell["id"] {
		t.Fatalf("locations = %v", locations)
	}
	desc := NativeDescriptors("../../..", doc, true)
	if len(desc) != 1 || desc[0]["table_span"] != nil || Resolve(doc, desc[0])["text"] != "cell" {
		t.Fatalf("descriptors = %v", desc)
	}
}

func TestDescriptorRecordsKeepSourceOrderAndOwnTheirValues(t *testing.T) {
	extra := []any{map[string]any{"count": int64(1), "empty": []any{}}}
	source := map[string]any{"id": "declared", "href": "https://example.org", "extra": extra}
	doc := linkDocument()
	doc["frontmatter"] = map[string]any{"links": []any{source}}
	records, err := ReadDescriptors("../../..", doc, false)
	if err != nil || len(records) != 1 {
		t.Fatalf("descriptors = %v, %v", records, err)
	}
	extra[0].(map[string]any)["count"] = int64(2)
	source["id"] = "changed"
	assertRecordJSON(t, records[0], `{"extra":[{"count":1,"empty":[]}],"href":"https://example.org","id":"declared"}`)
}
