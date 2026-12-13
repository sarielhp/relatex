package accessibility_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/accessibility"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func measuredReport(t *testing.T, axe *accessibility.AxeResult, rows []accessibility.StructuralRow) accessibility.ReportDoc {
	t.Helper()
	report, err := accessibility.ReportTyped("measured", "", axe, rows)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestReportFromExportedFields(t *testing.T) {
	node := accessibility.AxeNode{Target: []any{[]any{"#host", ".bad"}}, Failure: new(""), File: new("ch1.html")}
	violation := accessibility.AxeViolation{ID: new("rule"), Count: new(int64(2)), Tags: []string{}, Nodes: []accessibility.AxeNode{node}}
	axe := &accessibility.AxeResult{Version: new("4"), Pages: new(int64(0)), Tags: []string{}, Themes: map[string][]accessibility.AxeViolation{
		"light": {violation}, "dark": {}, "print": {{Count: new(int64(7))}},
	}}
	row := accessibility.StructuralRow{Check: "image", Criterion: "1.1.1", Status: "gap", Count: 1, HasDecorative: true, Items: []accessibility.Item{{Kind: accessibility.ItemImage}}}
	built := measuredReport(t, axe, []accessibility.StructuralRow{row})
	rebuilt := accessibility.ReportDoc{SchemaVersion: built.SchemaVersion, Status: built.Status, Target: built.Target, LegalBar: built.LegalBar,
		Claim: built.Claim, Reason: built.Reason, Axe: built.Axe, Structural: built.Structural, OpenItems: built.OpenItems}
	const want = `{"axe":{"axe":"4","pages":0,"tags":[],"themes":{"dark":[],"light":[{"count":2,"id":"rule","nodes":[{"failure":"","file":"ch1.html","target":[["#host",".bad"]]}],"tags":[]}],"print":[{"count":7}]}},"claim":null,"legal_bar":"WCAG 2.1 AA","open_items":[{"count":2,"id":"rule","source":"axe","themes":["light"]},{"count":1,"criterion":"1.1.1","id":"image","source":"structural"}],"schema_version":"accessibility-0.1","status":"measured","structural":[{"check":"image","count":1,"criterion":"1.1.1","decorative":0,"items":[{"id":null}],"status":"gap"}],"target":"WCAG 2.2 AA"}`
	if got := string(ojson.Marshal(rebuilt.Record())); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if nodes, rules, gaps, err := rebuilt.Violations(); err != nil || nodes != 9 || rules != 1 || gaps != 1 {
		t.Fatalf("counts %d %d %d, err %v", nodes, rules, gaps, err)
	}
}

func TestAxeBoundaryPreservesWireShapes(t *testing.T) {
	for _, raw := range []map[string]any{
		nil, {}, {"themes": nil}, {"themes": map[string]any(nil)}, {"themes": "unknown"},
		{"tags": []any(nil), "themes": map[string]any{"light": []any(nil), "dark": []any{}, "other": nil}},
		{"axe": false, "tags": []any{nil}, "themes": map[string]any{"light": []any{
			map[string]any(nil), map[string]any{}, map[string]any{"id": nil, "count": nil, "nodes": []any(nil)},
			map[string]any{"count": int(0), "nodes": []any{false}}, map[string]any{"count": canonjson.Float(1.5), "files": []any{}},
			map[string]any{"count": float64(2), "nodes": []any{map[string]any(nil), nil}},
			map[string]any{"impact": nil, "help": "", "nodes": []any{map[string]any{"target": []any(nil)}, map[string]any{"target": nil}, map[string]any{}}},
			map[string]any{"count": int64(9007199254740993), "extra": ojson.Object{{"z", nil}, {"a", canonjson.Integer("9223372036854775809")}}},
		}}},
	} {
		decoded, err := accessibility.AxeFromRecord(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := decoded.Record(); !reflect.DeepEqual(got, raw) {
			t.Fatalf("got %#v\nwant %#v", got, raw)
		}
	}
}

func TestReportOwnsInputsAndEncodedCopies(t *testing.T) {
	selectors := []any{".first"}
	ordered := ojson.Object{{"z", []any{"before"}}, {"a", true}}
	raw := map[string]any{"axe": "4", "pages": int64(2), "tags": []any{"wcag"}, "extension": ordered, "themes": map[string]any{
		"other": map[string]any{"extra": []any{1}},
		"dark": []any{map[string]any{"id": "r", "count": int64(4), "impact": "high", "help": "why", "files": []any{"ch"}, "tags": []any{"rule"},
			"nodes": []any{map[string]any{"file": "ch", "target": []any{selectors}, "failure": "f", "extra": ordered}}}},
	}}
	axe, err := accessibility.AxeFromRecord(raw)
	if err != nil {
		t.Fatal(err)
	}
	before := string(ojson.Marshal(axe.Record()))
	selectors[0] = "changed"
	ordered[0][1].([]any)[0] = "changed"
	if got := string(ojson.Marshal(axe.Record())); got != before {
		t.Fatal("decoder retained browser evidence")
	}
	id := "span"
	rows := []accessibility.StructuralRow{{Check: "colour", Items: []accessibility.Item{{Kind: accessibility.ItemPart, ID: &id}},
		Headers: map[string]int64{"known": 1}, Attested: []accessibility.Item{{Kind: accessibility.ItemColour, Colours: []string{"red"}}}}}
	report := measuredReport(t, axe, rows)
	want := string(ojson.Marshal(report.Record()))
	v := &axe.Themes["dark"][0]
	*axe.Version, *axe.Pages, axe.Tags[0] = "5", 3, "other"
	*v.ID, *v.Impact, *v.Help, *v.Count = "id", "low", "?", 9
	v.Files[0], v.Tags[0] = "file", "tag"
	n := &v.Nodes[0]
	*n.File, *n.Failure = "changed", "changed"
	n.Target[0].([]any)[0] = "changed"
	n.Extra["extra"].(ojson.Object)[0][1] = false
	axe.OtherThemes["other"].(map[string]any)["extra"].([]any)[0] = nil
	delete(axe.Themes, "dark")
	id, rows[0].Check, rows[0].Headers["known"], rows[0].Attested[0].Colours[0] = "new", "new", 2, "blue"
	rows[0].Items[0] = accessibility.Item{}
	encoded := report.Record()
	encoded["axe"].(map[string]any)["extension"].(ojson.Object)[0][1] = false
	encoded["structural"].([]any)[0].(map[string]any)["headers"].(map[string]any)["known"] = int64(-1)
	if got := string(ojson.Marshal(report.Record())); got != want {
		t.Fatalf("got %s after mutation, want %s", got, want)
	}
}

func TestReportPreservesRowsAndCountConversion(t *testing.T) {
	items := []any{map[string]any{"id": nil}}
	rows := []any{map[string]any{"count": canonjson.Float(3.75), "status": "gap", "items": items, "unknown": false}}
	raw := map[string]any{"themes": map[string]any{"dark": []any{map[string]any{"count": int64(9007199254740993)}}}}
	report, err := accessibility.Report("measured", "", raw, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got := report["structural"]; !reflect.DeepEqual(got, rows) {
		t.Fatalf("rows %#v", got)
	}
	before := string(ojson.Marshal(report))
	items[0].(map[string]any)["id"] = "edited"
	rows[0] = nil
	if got := string(ojson.Marshal(report)); got != before {
		t.Fatal("report retained source rows")
	}
	open := report["open_items"].([]any)
	if open[0].(map[string]any)["count"] != int64(9007199254740992) || open[1].(map[string]any)["count"] != int64(3) {
		t.Fatalf("items %#v", open)
	}
	for _, empty := range [][]any{nil, {}} {
		got, failure := accessibility.Report("unverified", "offline", nil, empty)
		if failure != nil || !reflect.DeepEqual(got["structural"], empty) || !reflect.DeepEqual(got["open_items"], []any{}) {
			t.Fatalf("empty rows %#v: %#v, %v", empty, got, failure)
		}
	}
}

func TestRefusalsRetainOrderAndClassification(t *testing.T) {
	for _, tc := range []struct {
		doc  map[string]any
		want string
	}{
		{nil, `key not found: "nodes"`}, {map[string]any{"nodes": false, "block_order": nil}, "expected an object, got bool"},
		{map[string]any{"nodes": map[string]any{}}, `key not found: "block_order"`},
		{map[string]any{"nodes": map[string]any{}, "block_order": nil}, "expected an array, got <nil>"},
		{map[string]any{"nodes": map[string]any{"p": map[string]any{"content": []any{map[string]any{"type": "table_grid"}, map[string]any{"type": "table_grid", "grid": map[string]any{}}}}}, "block_order": []any{"p"}}, `key not found: "grid"`},
	} {
		rows, err := accessibility.StructuralFromRecord("../../..", tc.doc, nil, t.TempDir(), false)
		var fatal stagefail.Failure
		if rows != nil || err == nil || err.Error() != tc.want || errors.As(err, &fatal) {
			t.Fatalf("got %v, %#v; want recoverable %q", rows, err, tc.want)
		}
	}
	axe := map[string]any{"themes": map[string]any{"other": []any{map[string]any{}, false, "later"}}}
	for _, tc := range []struct {
		axe  map[string]any
		want string
	}{{axe, "expected an object, got bool"}, {nil, "expected an object, got int64"}} {
		report, err := accessibility.Report("measured", "", tc.axe, []any{int64(1), nil})
		var failure stagefail.Failure
		if report != nil || !errors.As(err, &failure) || failure.Lookup || failure.Message != tc.want {
			t.Fatalf("got report %#v, refusal %#v, want %q", report, err, tc.want)
		}
	}
	count, err := accessibility.Nodes(axe)
	var failure stagefail.Failure
	if count != 0 || !errors.As(err, &failure) || failure.Lookup || failure.Message != "expected an object, got bool" {
		t.Fatalf("Nodes returned %d, %#v", count, err)
	}
}

func TestStructuralTypedOwnsSpanIDs(t *testing.T) {
	id := "figure"
	doc := &paperdoc.Document{BlockOrder: []string{"p"}, Nodes: map[string]*paperdoc.Node{"p": {Content: []*paperdoc.Span{{Type: "image", ID: &id}}}}}
	rows, err := accessibility.StructuralTyped("../../..", doc, nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id = "edited"
	for _, row := range rows {
		if row.Check == "image_alternatives" {
			if len(row.Items) != 1 || row.Items[0].ID == nil || *row.Items[0].ID != "figure" {
				t.Fatalf("items %+v", row.Items)
			}
			return
		}
	}
	t.Fatal("missing image_alternatives")
}

func TestCallerOwnedExtensionContainers(t *testing.T) {
	text := "original"
	type extension struct{ Values map[string][]*string }
	data := &extension{Values: map[string][]*string{"values": {&text}}}
	// An in-memory extension can have shared or recursive references even before a writer sees it.
	nested := map[string]any{"data": data}
	nested["self"] = nested
	axe, err := accessibility.AxeFromRecord(map[string]any{"extension": nested})
	if err != nil {
		t.Fatal(err)
	}
	text = "changed"
	delete(data.Values, "values")
	copied := axe.Record()["extension"].(map[string]any)
	v := copied["self"].(map[string]any)["data"].(map[string]any)
	if got := v["Values"].(map[string]any)["values"].([]any)[0]; got != "original" {
		t.Fatalf("extension data %q", got)
	}
	copied["marker"] = true
	if copied["self"].(map[string]any)["marker"] != true || nested["marker"] != nil {
		t.Fatal("record lost its internal reference or shared a caller map")
	}
}

func TestTypedStructuralRefusalFromPublishedDocument(t *testing.T) {
	doc := &paperdoc.Document{Labels: map[string]*paperdoc.Label{"broken": nil}}
	rows, err := accessibility.StructuralTyped("../../..", doc, nil, t.TempDir())
	var fatal stagefail.Failure
	if rows != nil || err == nil || err.Error() != "runtime error: invalid memory address or nil pointer dereference" || errors.As(err, &fatal) {
		t.Fatalf("published document read returned %v, %#v", rows, err)
	}
}

func TestTypedCountsKeepIntegerPrecision(t *testing.T) {
	const exact int64 = 9007199254740993
	axe := &accessibility.AxeResult{Themes: map[string][]accessibility.AxeViolation{"light": {{Count: new(exact)}}}}
	report := measuredReport(t, axe, nil)
	if nodes, err := accessibility.NodesTyped(report.Axe); err != nil || nodes != exact || report.OpenItems[0].Count != exact {
		t.Fatalf("nodes %d, items %v, err %v", nodes, report.OpenItems, err)
	}
}

func TestAxeNumericWireFollowsEditedFields(t *testing.T) {
	axe, err := accessibility.AxeFromRecord(map[string]any{"themes": map[string]any{"light": []any{map[string]any{"count": canonjson.Float(2.75)}}}})
	if err != nil {
		t.Fatal(err)
	}
	v := &axe.Themes["light"][0]
	if v.Count == nil || *v.Count != 2 {
		t.Fatalf("typed count %v", v.Count)
	}
	row := func() map[string]any {
		return axe.Record()["themes"].(map[string]any)["light"].([]any)[0].(map[string]any)
	}
	if got := row()["count"]; got != canonjson.Float(2.75) {
		t.Fatalf("original count %#v", got)
	}
	*v.Count = 3
	if got := row()["count"]; got != int64(3) {
		t.Fatalf("edited count %#v", got)
	}
	v.Count = nil
	if _, present := row()["count"]; present {
		t.Fatal("removed count reappeared")
	}
}

func TestAxeCountFallbackIsIndependentOfDecodedCount(t *testing.T) {
	const exact int64 = 9007199254740993
	axe, err := accessibility.AxeFromRecord(map[string]any{"themes": map[string]any{
		"light": []any{map[string]any{"count": canonjson.Float(2.75)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	v := &axe.Themes["light"][0]
	v.Extra["count"] = exact
	evidence := func() string {
		return string(ojson.Marshal(measuredReport(t, axe, nil).Axe.Record()))
	}
	if got := evidence(); got != `{"themes":{"light":[{"count":2.75}]}}` {
		t.Fatalf("decoded count with fallback: %s", got)
	}
	v.Count = nil
	if got := evidence(); got != `{"themes":{"light":[{"count":9007199254740993}]}}` {
		t.Fatalf("fallback after clearing count: %s", got)
	}
	report := measuredReport(t, axe, nil)
	if n, failure := accessibility.NodesTyped(report.Axe); failure != nil || n != exact || report.OpenItems[0].Count != exact {
		t.Fatalf("nodes %d, items %+v, error %v", n, report.OpenItems, failure)
	}
	delete(v.Extra, "count")
	if got := evidence(); got != `{"themes":{"light":[{}]}}` {
		t.Fatalf("cleared count: %s", got)
	}
}

func TestFallbackThemesMatchEvidenceAndRejectInvalidEntries(t *testing.T) {
	axe := &accessibility.AxeResult{
		Themes: map[string][]accessibility.AxeViolation{"light": {}},
		OtherThemes: accessibility.JSONFields{
			"light": []any{false}, "dark": []any{map[string]any{"id": "rule", "count": int64(3)}},
			"print": []any{map[string]any{"count": int64(7)}}, "other": false,
		},
	}
	want := axe.Record()
	report := measuredReport(t, axe, nil)
	nodes, err := accessibility.NodesTyped(axe)
	if err != nil || nodes != 10 || !reflect.DeepEqual(report.Axe.Record(), want) {
		t.Fatalf("nodes %d, err %v, evidence %#v", nodes, err, report.Axe.Record())
	}
	if !reflect.DeepEqual(report.OpenItems, []accessibility.OpenItem{{Source: "axe", ID: "rule", Count: 3, Themes: []string{"dark"}}}) {
		t.Fatalf("open items %+v", report.OpenItems)
	}
	if len(axe.Themes) != 1 || len(axe.OtherThemes) != 4 {
		t.Fatal("report modified the caller's themes")
	}
	axe.OtherThemes["dark"] = []any{}
	clear(axe.Themes)
	axe.OtherThemes["light"] = []any{}
	delete(axe.OtherThemes, "print")
	clean := measuredReport(t, axe, []accessibility.StructuralRow{{Status: "pass"}})
	if clean.Claim == nil {
		t.Fatal("empty light and dark fallback measurements did not qualify for a claim")
	}
	axe.OtherThemes["print"] = []any{false}
	_, reportErr := accessibility.ReportTyped("measured", "", axe, nil)
	_, nodesErr := accessibility.NodesTyped(axe)
	for _, failure := range []error{reportErr, nodesErr} {
		var refusal stagefail.Failure
		if !errors.As(failure, &refusal) || refusal.Lookup || refusal.Message != "expected an object, got bool" {
			t.Fatalf("unexpected fallback refusal: %#v", failure)
		}
	}
}

func TestFallbackThemeWithStructViolation(t *testing.T) {
	entry := struct {
		ID    string `json:"id"`
		Count int    `json:"count"`
	}{ID: "contrast", Count: 4}
	axe := &accessibility.AxeResult{OtherThemes: accessibility.JSONFields{"light": []any{entry}}}
	nodes, err := accessibility.NodesTyped(axe)
	if err != nil || nodes != 4 {
		t.Fatalf("NodesTyped returned %d, %v; want 4", nodes, err)
	}
	report := measuredReport(t, axe, nil)
	if !reflect.DeepEqual(report.Axe.Record(), axe.Record()) {
		t.Fatalf("report changed the violation evidence: %#v", report.Axe.Record())
	}
	want := []accessibility.OpenItem{{Source: "axe", ID: "contrast", Count: 4, Themes: []string{"light"}}}
	if !reflect.DeepEqual(report.OpenItems, want) {
		t.Fatalf("open items %+v, want %+v", report.OpenItems, want)
	}
}

type threeNodes struct{}

func (threeNodes) MarshalJSON() ([]byte, error) { return []byte("3"), nil }

func TestNodesTypedNormalizesExtraCount(t *testing.T) {
	violation := accessibility.AxeViolation{Extra: accessibility.JSONFields{"count": threeNodes{}}}
	axe := &accessibility.AxeResult{Themes: map[string][]accessibility.AxeViolation{"light": {violation}}}
	report := measuredReport(t, axe, nil)
	nodes, err := accessibility.NodesTyped(axe)
	if err != nil || nodes != 3 || len(report.OpenItems) != 1 || report.OpenItems[0].Count != nodes {
		t.Fatalf("nodes %d, items %+v, err %v; want count 3 in both", nodes, report.OpenItems, err)
	}
	violation.Extra["count"] = struct{ Value chan int }{}
	nodes, err = accessibility.NodesTyped(axe)
	var failure stagefail.Failure
	if nodes != 0 || !errors.As(err, &failure) {
		t.Fatalf("unencodable count returned %d, %v; want a stage failure", nodes, err)
	}
}

func TestExtensionOwnsFieldsOfUnexportedEmbedding(t *testing.T) {
	type embedded struct {
		Values []string `json:"values"`
	}
	type extension struct{ embedded }
	original := extension{embedded{Values: []string{"before"}}}
	raw := map[string]any{"extension": original}
	decoded, err := accessibility.AxeFromRecord(raw)
	if err != nil {
		t.Fatal(err)
	}
	report := measuredReport(t, &accessibility.AxeResult{Extra: accessibility.JSONFields(raw)}, nil)
	original.Values[0] = "after"
	for _, axe := range []*accessibility.AxeResult{decoded, report.Axe} {
		record := axe.Record()
		encoded, failure := json.Marshal(record)
		if failure != nil || string(encoded) != `{"extension":{"values":["before"]}}` {
			t.Fatalf("extension after mutation: %s, %v", encoded, failure)
		}
		if got := string(ojson.Marshal(record)); got != string(encoded) {
			t.Fatalf("report writer produced %s", got)
		}
	}
}
