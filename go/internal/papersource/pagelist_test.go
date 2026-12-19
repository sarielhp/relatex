package papersource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestPageListMarksTheBlockEachPageBeginsIn(t *testing.T) {
	readingView := ReadingView{Blocks: []ReadingBlockView{
		{ID: "b1", Pages: []int64{1}}, {ID: "b2", Pages: []int64{2, 3, 4}},
		{ID: "b3", Pages: []int64{4}}, {ID: "b4", Pages: []int64{6}},
		{ID: "float", Pages: []int64{2}}, {ID: "b5", Pages: []int64{}},
	}}
	nodes := map[string]*paperdoc.Node{}
	order := []string{}
	for _, key := range []string{"b1", "b2", "b3", "float", "b4", "b5"} {
		nodes["n-"+key] = &paperdoc.Node{Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: key}}
		order = append(order, "n-"+key)
	}
	document := &paperdoc.Document{MainBlockOrder: order, Nodes: nodes}
	records := []map[string]any{}
	for page, printed := range []string{"i", "1", "2", "3", "4", " 5 "} {
		records = append(records, map[string]any{"kind": "page", "type": "number", "page": int64(page + 1), "printed": printed})
	}
	source := &Source{pageSets: blockPageSets(readingView), pageLabels: printedLabels(testReadingStream(t, records).PrintedPages())}
	got := encodePageList(source.PageList(paperdoc.FromMap(document.Map()), nil))
	// Page 5 holds no block: its mark goes to the block after it. The float set on page 2 but
	// read after page 4 does not move page 2 back.
	want := map[string]any{"schema_version": PageListVersion, "labels": "printed", "pages": []any{
		map[string]any{"page": int64(1), "label": "i", "node": "n-b1"}, map[string]any{"page": int64(2), "label": "1", "node": "n-b2"},
		map[string]any{"page": int64(3), "label": "2", "node": "n-b2"}, map[string]any{"page": int64(4), "label": "3", "node": "n-b2"},
		map[string]any{"page": int64(5), "label": "4", "node": "n-b4"}, map[string]any{"page": int64(6), "label": "5", "node": "n-b4"}}}
	if !canonjson.Equal(got, want) {
		t.Fatalf("page list %v, want %v", got, want)
	}
	// Pages after the last block (a page of floats at the end) begin at the end of the text: every
	// page of the PDF is listed (decision 130).
	source.pageCountProof = &PageCountProof{Pages: 8, Raw: map[string]any{"pages": int64(8)}}
	got = encodePageList(source.PageList(paperdoc.FromMap(document.Map()), nil))
	pages := got["pages"].([]any)
	if len(pages) != 8 || !canonjson.Equal(pages[6], map[string]any{"page": int64(7), "label": "7", "node": ""}) ||
		!canonjson.Equal(pages[5], map[string]any{"page": int64(6), "label": "5", "node": "n-b4"}) {
		t.Errorf("trailing pages %v", pages)
	}
	source.pageCountProof = nil
	// A page recorded twice proves no printed number: the physical ones label the pages.
	records = append(records, map[string]any{"kind": "page", "type": "number", "page": int64(1), "printed": "x"})
	source.pageLabels = printedLabels(testReadingStream(t, records).PrintedPages())
	got = encodePageList(source.PageList(paperdoc.FromMap(document.Map()), nil))
	if got["labels"] != "physical" || got["pages"].([]any)[0].(map[string]any)["label"] != "1" {
		t.Errorf("physical labels %v", got)
	}
}

// A page whose printed number differs from the one \label writes is labelled with the printed number, and a heading
// whose printed number differs from the one its text is read to open with is numbered by it: each disagreement is a
// diagnostic of its own (decision 196: never resolved silently).
func TestPrintedNumberDisagreementIsADiagnostic(t *testing.T) {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"printed-0.1"}}
	records := []map[string]any{header,
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(1), "printed": map[string]any{"text": "1"}},
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(2), "printed": map[string]any{"text": "2"}},
		{"kind": "page", "type": "number", "page": int64(1), "printed": "1"},
		{"kind": "page", "type": "number", "page": int64(2), "printed": `\textbf {2}`},
		{"kind": "diagnostic", "code": "printed_fact", "role": "heading_number", "entity": int64(7), "printed": map[string]any{"text": "2"}},
		{"kind": "theorem", "type": "context", "entity": int64(9), "title": "Lemma"},
		{"kind": "diagnostic", "code": "printed_fact", "role": "theorem_head", "entity": int64(9), "printed": map[string]any{"text": "Lemma 12.1.1."}},
		{"kind": "diagnostic", "code": "printed_fact", "role": "caption_head", "entity": int64(11), "printed": map[string]any{"text": "Figure 2"}},
	}
	text := func(entity int64, value string) *reading.Block {
		return &reading.Block{Entity: entity, Content: []*reading.Span{{Type: "text", Text: value, HasText: true}}}
	}
	blocks := []*reading.Block{text(7, "3 Results"), text(9, "Lemma 12.1.1.For all x"), text(11, "Figure 3: Plot")}
	profile := map[string]any{"codes": map[string]any{"collector.printed_shadow": map[string]any{"level": "whatever"},
		"collector.printed_page_number": map[string]any{"level": "warning"}, "collector.printed_heading_number": map[string]any{"level": "warning"},
		"collector.printed_theorem_head": map[string]any{"level": "warning"}, "collector.printed_caption_head": map[string]any{"level": "warning"}}}
	collected := diagnostics.New(profile, nil, false)
	input := testReadingStream(t, records)
	source := &Source{diagnostics: collected, pageLabels: printedLabels(input.PrintedPages())}
	shadows, err := collectPrintedShadows(input, (&reading.Report{Blocks: blocks}).Record())
	if err != nil {
		t.Fatal(err)
	}
	source.addPrintedShadow(shadows)
	found := []string{}
	for _, entry := range collected.Entries() {
		if code := entry.(map[string]any)["code"].(string); strings.HasSuffix(code, "_number") || strings.HasSuffix(code, "_head") {
			found = append(found, code+" "+entry.(map[string]any)["message"].(string))
		}
	}
	if len(found) != 4 || !strings.Contains(found[0], `caption_head caption 11: printed "Figure 2", derived "Figure 3"`) ||
		!strings.Contains(found[1], `theorem_head theorem 9: printed "Lemma 12.1.1.", derived "Lemma 12.1.1.For"`) ||
		!strings.Contains(found[2], `heading_number heading 7: printed "2", derived "3"`) ||
		!strings.Contains(found[3], `page_number page 2: printed "2", derived "\\textbf {2}"`) {
		t.Errorf("disagreement diagnostics %q", found)
	}
	if source.pageLabels[2] != "2" {
		t.Errorf("page 2 is labelled %q", source.pageLabels[2])
	}
}

func TestPaperdocPageNumbersMatchesPrintedLabels(t *testing.T) {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"printed-0.1"}}
	records := []map[string]any{header,
		{"kind": "page", "type": "number", "page": int64(1), "printed": "i"},
		{"kind": "page", "type": "number", "page": int64(2), "printed": "1"},
		{"kind": "page", "type": "number", "page": int64(3), "printed": `\textbf{2}`},
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(3), "printed": map[string]any{"text": "2"}},
	}
	input := testReadingStream(t, records)
	want := printedLabels(input.PrintedPages())
	inspection := map[string]any{
		"reading": map[string]any{
			"status": "verified", "blocks": []any{},
			"structure": map[string]any{"status": "verified", "nodes": []any{
				map[string]any{"id": int64(0), "role": "document", "content": []any{}},
			}},
			"targets":     []any{},
			"math_rows":   []any{},
			"notes":       map[string]any{"status": "verified", "notes": []any{}, "diagnostics": []any{}},
			"diagnostics": []any{},
		},
		"math":          []any{},
		"semantics":     map[string]any{},
		"diagnostics":   filterRecordKind(records, "diagnostic"),
		"typed_records": filterTypedRecords(records),
		"math_retention": map[string]any{
			"status": "verified", "occurrences": []any{}, "diagnostics": []any{},
		},
	}
	diags, err := newStageDiagnostics("../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := paperdoc.BuildFromInspection(inspection, paperdoc.BuildInput{
		Root:        "../../..",
		Identity:    paperdoc.Identity{ID: new("test"), InputSHA256: strings.Repeat("a", 64)},
		Assets:      &mediamodel.Inventory{Status: "unverified"},
		Diagnostics: diags,
	})
	if err != nil {
		t.Fatalf("BuildFromInspection failed: %v", err)
	}
	if len(doc.PageNumbers) != len(want) {
		t.Fatalf("doc.PageNumbers = %v, want %v", doc.PageNumbers, want)
	}
	for page, label := range want {
		if doc.PageNumbers[page] != label {
			t.Errorf("doc.PageNumbers[%d] = %q, want %q", page, doc.PageNumbers[page], label)
		}
	}
}

func testReadingStream(t *testing.T, records []map[string]any) *reading.StreamInput {
	t.Helper()
	input, err := reading.DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	return input
}
