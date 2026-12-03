package paperdoc

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestBuildOwnsItsInputs(t *testing.T) {
	input := exampleBuildInput(t)
	input.Identity.ID = new("paper")
	kind, title, color := "heading", "Author's heading", "#123456"
	details := []any{map[string]any{"number": int64(3)}}
	input.Semantics = map[string]*Semantics{"1": {Kind: &kind, Title: &title, Extra: map[string]any{"details": details}}}
	input.Assets = &AssetsIn{Raw: map[string]any{"status": "unverified"}}
	block := input.Reading.blocks[0]
	block.content[0].color = &color
	input.Citations = &CitationInput{Status: "verified", Calls: []CitationCall{{ID: 19}}}
	doc, err := BuildTyped(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(input.Citations.Calls) != 1 {
		t.Fatal("building pruned the caller's calls")
	}
	before, err := canonjson.Marshal(doc.Map())
	if err != nil {
		t.Fatal(err)
	}
	*input.Identity.ID = "other"
	kind, title, color = "other", "changed", "#654321"
	*block.content[0].text = "changed"
	details[0].(map[string]any)["number"] = "changed"
	input.Assets.Raw["status"] = "changed"
	after, err := canonjson.Marshal(doc.Map())
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("caller mutation changed the built document: %v", err)
	}
}

func TestStoredDocumentOwnsWireFields(t *testing.T) {
	value := []any{canonjson.Float(1), nil, []any{}}
	nested := map[string]any{"values": value}
	raw := map[string]any{
		"identity": map[string]any{"extension": nested}, "assets": nested,
		"metadata": map[string]any{"status": nil, "source_page_total": "", "other": nested},
		"nodes": map[string]any{"n": map[string]any{"type": "math", "tex": nested, "formula_tex": nested,
			"content": []any{map[string]any{"type": "image", "placement": nested, "extra": nested}}}},
		"extension": nested,
	}
	doc := FromMap(raw)
	before, err := canonjson.Marshal(doc.Map())
	if err != nil {
		t.Fatal(err)
	}
	value[0] = int64(1)
	nested["values"] = "changed"
	got := doc.Metadata.record()
	status, present := got["status"]
	if !present || status != nil || got["source_page_total"] != "" {
		t.Fatalf("metadata fields = %#v", got)
	}
	after, err := canonjson.Marshal(doc.Map())
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("stored document aliases input: %v", err)
	}
}

func TestStoredDocumentOwnsTypedCollections(t *testing.T) {
	type labels map[string][]string
	input := []labels{{"names": {"first"}, "empty": {}, "nil": nil}, nil}
	doc := FromMap(map[string]any{"extension": input})
	input[0]["names"][0] = "changed"
	delete(input[0], "empty")
	input[1] = labels{}

	want := []labels{{"names": {"first"}, "empty": {}, "nil": nil}, nil}
	if got := doc.Map()["extension"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("stored extension = %#v, want %#v", got, want)
	}
}

func TestIndexAndMetadataFromExportedFields(t *testing.T) {
	entry := bookindex.IndexEntry{Locators: []bookindex.PlacedLocator{
		{Kind: "see", Target: "also"}, {Kind: "page", Text: "1", Page: "1", Placed: true, Block: "b"},
	}}
	graph := &bookindex.Graph{SchemaVersion: bookindex.Version, Indexes: []bookindex.IndexRecord{{Entries: []bookindex.IndexEntry{entry}}}}
	doc := &Document{Index: graph, Metadata: &Metadata{Status: new("partial"), SourcePageTotal: new("")}}
	original := doc.Map()
	got := FromMap(original)
	if got.Extra != nil || !reflect.DeepEqual(original, got.Map()) || got.Index.Indexes[0].Entries[0].Locators[1].Start != 0 {
		t.Fatalf("exported index or metadata failed round trip: %#v", got)
	}
	got.Index.Indexes[0].Entries[0].Locators[0].Target = "new"
	if reflect.DeepEqual(got.Map()["index"], original["index"]) {
		t.Fatal("encoded stale index")
	}
	for _, record := range []struct {
		json  string
		check func(*Document) bool
	}{
		{`{"anchors":[],"indexes":[],"schema_version":"index-1"}`, func(d *Document) bool { return d.Index != nil && d.Extra == nil }},
		{`{"anchors":null,"indexes":[],"schema_version":"index-1"}`, func(d *Document) bool { return d.Index == nil && d.Extra["index"] != nil }},
		{`{"anchors":[],"indexes":[{"entries":[{"level":0,"locators":[],"term":"","unknown":1.0}],"source":"","status":""}],"schema_version":"index-1"}`, func(d *Document) bool { return d.Index == nil && d.Extra["index"] != nil }},
	} {
		value, err := canonjson.Decode(strings.NewReader(record.json))
		if err != nil {
			t.Fatal(err)
		}
		d := FromMap(map[string]any{"index": value})
		data, err := canonjson.Marshal(d.Map()["index"])
		if err != nil || string(data) != record.json || !record.check(d) {
			t.Errorf("index = %s, want %s (%v)", data, record.json, err)
		}
	}
}

func TestTypedRefusalOrderAndClass(t *testing.T) {
	input := exampleBuildInput(t)
	input.Identity.ID = new("paper")
	doc, err := BuildTyped(input)
	if err != nil {
		t.Fatal(err)
	}
	raw := doc.Map()
	raw["index"] = map[string]any{"schema_version": bookindex.Version, "anchors": []any{false}, "indexes": []any{}}
	stored := FromMap(raw)
	stored.Profile = "wrong"
	if got := ValidateTyped(stored); !errors.Is(got, (PaperError{Message: "Paper version and profile differ"})) {
		t.Fatalf("profile before index: %#v", got)
	}
	stored.Profile = doc.Profile
	if got := ValidateTyped(stored); !errors.Is(got, (PaperError{Message: "Index anchor is malformed"})) {
		t.Fatalf("anchor before index entries: %#v", got)
	}
	if got := Check(stored, input.Root); !errors.Is(got, (stagefail.Failure{Message: "Schema type mismatch at $.index.anchors[0]"})) {
		t.Fatalf("stored record refusal: %#v", got)
	}
	stored.SchemaVersion = ""
	if got := ValidateTyped(stored); !errors.Is(got, (PaperError{Message: `key not found: ""`, Lookup: true})) {
		t.Fatalf("lookup classification: %#v", got)
	}
	if got := Check(nil); !errors.Is(got, (stagefail.Failure{Message: "expected a document, got nil"})) {
		t.Fatalf("nil document: %#v", got)
	}
	_, err = BuildFromInspection(nil, input)
	if !errors.Is(err, (stagefail.Failure{Message: `Incomplete paper reading: key not found: "reading"`})) {
		t.Fatalf("construction lookup: %#v", err)
	}
	contract := schema.ContractError{Err: fs.ErrNotExist}
	input.ProjectExternalLinks = func(*Document, func(string, any) string) (*extlinks.Graph, error) { return nil, contract }
	if _, err = BuildTyped(input); !errors.Is(err, contract) || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("contract classification: %#v", err)
	}
}

func TestReadingDefersInvalidStyleAndKeepsRuleDimensions(t *testing.T) {
	input := exampleBuildInput(t)
	block := input.Reading.blocks[0]
	block.content = []*spanIn{decodeSpan(map[string]any{"type": "rule", "width_sp": canonjson.Float(1), "height_sp": int64(1), "depth_sp": int64(0), "style": nil, "collector_only": true})}
	rule := block.content[0].rule.Map()
	if _, kept := rule["collector_only"]; kept || rule["width_sp"] != canonjson.Float(1) || rule["depth_sp"] != int64(0) {
		t.Fatalf("encoded rule = %#v", rule)
	}
	input.Reading.structure.verified = false
	if _, err := BuildTyped(input); !errors.Is(err, (PaperError{Message: "Unverified paper structure"})) {
		t.Fatalf("structure before span: %#v", err)
	}
	input.Reading.structure.verified = true
	if _, err := BuildTyped(input); !errors.Is(err, (PaperError{Message: "Invalid observed text font"})) {
		t.Fatalf("style before dimensions: %#v", err)
	}
	block.content[0].hasStyle = false
	if _, err := BuildTyped(input); !errors.Is(err, (PaperError{Message: "Invalid painted rule"})) {
		t.Fatalf("rule dimensions: %#v", err)
	}
}

func TestRichGridBuildOwnsItsCells(t *testing.T) {
	input := exampleBuildInput(t)
	reading := tablefixture.Grid([][]tablefixture.Cell{{{Text: "first"}}}, nil)
	span := decodeSpan(map[string]any{"type": "table_grid", "id": "table-1", "grid": reading})
	input.Reading.blocks[0].content = []*spanIn{span}
	shape := span.grid.cells[0].shape
	beforeID := textOf(shape.ID)
	doc, err := BuildTyped(input)
	if err != nil {
		t.Fatal(err)
	}
	grid := doc.Nodes[doc.BlockOrder[0]].Content[0].Grid
	if textOf(shape.ID) != beforeID || textOf(grid.Cells[0].ID) == beforeID {
		t.Fatal("cell ID was not independently assigned")
	}
	*span.grid.shape.RowCount = 2
	*shape.Row = 7
	*span.grid.cells[0].content[0].text = "other"
	if *grid.RowCount != 1 || *grid.Cells[0].Row != 0 || textOf(grid.Cells[0].Content[0].Text) != "first" {
		t.Fatalf("grid aliases input: %#v", grid)
	}
}

func inspectionWithSpan(span map[string]any) map[string]any {
	block := map[string]any{"id": "b1", "type": "paragraph", "entity": int64(1), "content": []any{span}}
	group := map[string]any{"id": int64(0), "role": "document", "content": []any{map[string]any{"block": "b1"}}}
	reading := map[string]any{"blocks": []any{block}, "status": "verified", "structure": map[string]any{"status": "verified", "nodes": []any{group}},
		"notes": map[string]any{"status": "verified", "notes": []any{}}, "targets": []any{}, "math_rows": []any{}, "diagnostics": []any{}}
	return map[string]any{"reading": reading, "typed_records": []any{}, "math": []any{}, "external_link_collection": "hyperref-execution-1",
		"math_retention": map[string]any{"status": "verified", "occurrences": []any{}, "diagnostics": []any{}}}
}

func TestPlacedImageWithNullWidthReturnsRuntimeError(t *testing.T) {
	input := exampleBuildInput(t)
	digest := strings.Repeat("a", 64)
	input.Assets = &AssetsIn{Status: "source_verified", Items: map[string]map[string]any{digest: {"schema_version": mediaVersion, "sha256": digest}}}
	zero, one := int64(0), int64(1)
	box := []any{zero, zero, one, one}
	placement := map[string]any{"schema_version": "media-placement-1", "id": "p1", "page": int64(1), "pagebox": "cropbox",
		"source_box_bp": box, "viewport_bp": box, "clip": false, "matrix": []any{one, zero, zero, one, zero, zero},
		"width_sp": int64(1), "height_sp": int64(1), "depth_sp": int64(0), "operations": []any{}}
	image := map[string]any{"type": "image", "id": "i1", "sha256": digest, "placement": placement,
		"width_sp": nil, "height_sp": int64(1), "depth_sp": int64(0)}
	_, err := BuildFromInspection(inspectionWithSpan(image), input)
	if _, ok := errors.AsType[runtime.Error](err); !ok {
		t.Fatalf("BuildFromInspection = %T (%v), want runtime.Error", err, err)
	}
}

func TestProjectedLinksPreserveTableContractFailure(t *testing.T) {
	input := exampleBuildInput(t)
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "cell"}}}, nil)
	inspection := inspectionWithSpan(map[string]any{"type": "table_grid", "id": "t1", "grid": grid})
	partialRoot := t.TempDir()
	profilesDir := filepath.Join(partialRoot, "profiles")
	if err := os.Mkdir(profilesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	langProfile, err := os.ReadFile(filepath.Join(input.Root, "profiles", "language-detection.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(profilesDir, "language-detection.json"), langProfile, 0o600); err != nil {
		t.Fatal(err)
	}
	input.Root = partialRoot
	_, err = BuildFromInspection(inspection, input)
	pathErr, isPath := errors.AsType[*fs.PathError](err)
	want := filepath.Join(input.Root, "schemas", "rich-table.schema.json")
	if _, ok := errors.AsType[schema.ContractError](err); !ok || !isPath || pathErr.Path != want || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("BuildFromInspection = %#v, want missing table contract %s", err, want)
	}
}

func TestMalformedContractReturnsTheSameRefusalOnRetry(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "schemas")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "paper-document.schema.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := stagefail.Failure{Message: "expected an object, got []interface {}"}
	for range 2 {
		if err := Check(&Document{}, root); !errors.Is(err, want) {
			t.Fatalf("Check = %#v, want %#v", err, want)
		}
	}
}
