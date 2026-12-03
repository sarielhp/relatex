package fontmodel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func readObject(t *testing.T, input string) map[string]any {
	t.Helper()
	value, err := canonjson.Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return value.(map[string]any)
}

func requireRecordJSON(t *testing.T, record any, want string) {
	t.Helper()
	got, err := canonjson.Marshal(record)
	if err != nil || string(got) != want {
		t.Fatalf("record got %s, %v, want %s", got, err, want)
	}
}

func TestLookupFontPreservesWireFieldsAndCopiesNestedValues(t *testing.T) {
	const wire = `{"css_family":"","families":[],"file":{"bytes":1,"format":"opentype","name":"f","sha256":"s","source":"p"},"font_name":"A","postscript_name":null,"scales":["0.5",1.0]}`
	input := readObject(t, wire)
	document := map[string]any{"fonts": map[string]any{"items": []any{input}}}
	style := map[string]any{"font_name": "A"}

	item, err := LookupFont(document, style)
	if err != nil {
		t.Fatal(err)
	}
	requireRecordJSON(t, item, wire)
	input["file"].(map[string]any)["bytes"] = int64(8)
	input["scales"].([]any)[0] = "changed"
	requireRecordJSON(t, item, wire)
	if _, ok := item["file"].(map[string]any)["bytes"].(int64); !ok {
		t.Fatalf("font bytes changed type: %T", item["file"].(map[string]any)["bytes"])
	}
	if _, ok := item["scales"].([]any)[1].(canonjson.Float); !ok {
		t.Fatalf("float annotation changed type: %T", item["scales"].([]any)[1])
	}
}

func TestLookupFontClonesTypedContainers(t *testing.T) {
	type names []string
	type families map[int]names
	input := []families{{1: {"first"}, 2: nil, 3: {}}, nil, {}}
	record := map[string]any{"font_name": "A", "extra": input}
	document := map[string]any{"fonts": map[string]any{"items": []any{record}}}
	font, err := LookupFont(document, record)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := font["extra"].([]families)
	if !ok || got[0][2] != nil || got[0][3] == nil || got[1] != nil || got[2] == nil {
		t.Fatalf("typed containers changed shape: %#v", font["extra"])
	}
	input[0][1][0] = "changed"
	delete(input[0], 2)
	input[0] = nil
	if _, hasNilSlice := got[0][2]; got[0][1][0] != "first" || !hasNilSlice {
		t.Fatalf("lookup aliases input: %#v", got)
	}
}

func TestCloneValueClonesContainersInArrays(t *testing.T) {
	input := map[string][1][]map[string]string{"fonts": {{{"name": "original"}}}}
	got := CloneValue(input).(map[string][1][]map[string]string)
	input["fonts"][0][0]["name"] = "changed"
	input["fonts"][0][0] = nil
	if name := got["fonts"][0][0]["name"]; name != "original" {
		t.Fatalf("clone aliases input: got name %q, want original", name)
	}
}

func TestFontContractCacheReturnsAnIndependentRecord(t *testing.T) {
	const wire = `{"array":[{"value":1}],"empty":[],"nil":null}`
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "contract.json"), []byte(wire), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := Load("test", directory, "contract.json")
	if err != nil {
		t.Fatal(err)
	}
	first["array"].([]any)[0].(map[string]any)["value"] = int64(2)
	second, err := Load("test", directory, "contract.json")
	if err != nil {
		t.Fatal(err)
	}
	requireRecordJSON(t, second, wire)

	_, err = Load("test", directory, "missing.json")
	var fatal schema.ContractError
	if !errors.As(err, &fatal) || !strings.HasPrefix(err.Error(), "test: open ") {
		t.Fatalf("missing contract = %#v", err)
	}
}

func TestFontBoundaryRefusalOrder(t *testing.T) {
	document := readObject(t, `{"fonts":{"items":[{"font_name":"A"},{}]}}`)
	font, err := LookupFont(document, map[string]any{"font_name": "A"})
	if err != nil || font["font_name"] != "A" {
		t.Fatalf("lookup stopped before the first match: %v, %#v", err, font)
	}
	font, err = LookupFont(document, map[string]any{"font_name": "B"})
	if font != nil || !errors.Is(err, (stagefail.Failure{Message: `key not found: "font_name"`, Lookup: true})) {
		t.Fatalf("lookup past malformed item: %v, %#v", err, font)
	}
	document = readObject(t, `{"fonts":{"items":[{"file":{"name":"changed","source":"missing"}},{"file":{}}]}}`)
	if err = WriteFiles(document, t.TempDir()); !errors.Is(err, (stagefail.Failure{Message: `key not found: "name"`, Lookup: true})) {
		t.Fatalf("write failed before all links were read: %#v", err)
	}
	if err = Validate(map[string]any{"fonts": false}, filepath.Join("..", "..", "..")); err != nil {
		t.Fatalf("false fonts should be skipped: %v", err)
	}
}

func TestFontValidationRefusalsRetainStageClassification(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	document := readObject(t, `{
		"fonts":{"status":"document-fonts-1","qualified":false,
			"pdf_sha256":"0000000000000000000000000000000000000000000000000000000000000000",
			"items":[{"font_name":"A","origin":"tex","families":[],"generic":"serif"},
				{"font_name":"A","origin":"tex","families":[],"generic":"serif"}]},
		"block_order":["a"],"nodes":{"a":{"content":[{"style":{}},false]}}
	}`)
	if err := Validate(document, root); !errors.Is(err, (stagefail.Failure{Message: "expected an object, got bool"})) {
		t.Fatalf("span shape refusal: %#v", err)
	}
	node := document["nodes"].(map[string]any)["a"].(map[string]any)
	node["content"] = []any{map[string]any{"style": map[string]any{}}}
	if err := Validate(document, root); !errors.Is(err, (stagefail.Failure{Message: `key not found: "font_name"`, Lookup: true})) {
		t.Fatalf("style lookup refusal: %#v", err)
	}
	node["content"] = []any{}
	if err := Validate(document, root); !errors.Is(err, (stagefail.Failure{Message: "Duplicate source font binding"})) {
		t.Fatalf("duplicate refusal: %#v", err)
	}
	document["fonts"] = true
	if err := Validate(document, root); !errors.Is(err, (stagefail.Failure{Message: "Schema type mismatch at $"})) {
		t.Fatalf("schema refusal: %#v", err)
	}
}

func TestValidateItemsRefusesDuplicatesBeforeLinkSafetyAndCoverage(t *testing.T) {
	items := []FontItem{
		{FontName: "A", CSSFamily: "ltd-abcdef0123456789", File: &LinkedFont{SHA256: "abcdef0123456789", Name: "unsafe"}},
		{FontName: "A"},
	}
	used := []string{"B"}
	if err := ValidateItems(items, used); !errors.Is(err, fontError("Duplicate source font binding")) {
		t.Fatalf("duplicate refusal = %#v", err)
	}
	if err := ValidateItems(items[:1], used); !errors.Is(err, fontError("Unsafe linked font file name")) {
		t.Fatalf("name refusal = %#v", err)
	}
	items[0].File.Name = "abcdef0123456789-face.otf"
	if err := ValidateItems(items[:1], used); !errors.Is(err, fontError("Missing source font for styled text")) {
		t.Fatalf("coverage refusal = %#v", err)
	}
}

func TestFamilyForStyleKeepsCSSOrderAndLookupRefusals(t *testing.T) {
	record := readObject(t, `{"font_name":"A","css_family":"","families":["first",1,"last"],"generic":"serif"}`)
	document := map[string]any{"fonts": map[string]any{"items": []any{record}}}
	style := map[string]any{"font_name": "A"}
	family, err := FamilyForStyle(document, style)
	if err != nil || family == nil || len(family.Names) != 3 || family.Names[0] != "" ||
		family.Names[1] != "first" || family.Names[2] != "last" || family.Generic != "serif" {
		t.Fatalf("CSS family = %#v, %v", family, err)
	}
	record["families"].([]any)[0] = "changed"
	if family.Names[1] != "first" {
		t.Fatal("font family depends on the input array")
	}
	delete(record, "families")
	delete(record, "generic")
	if _, err = FamilyForStyle(document, style); !errors.Is(err, (stagefail.Failure{Message: `key not found: "families"`, Lookup: true})) {
		t.Fatalf("family array refusal: %#v", err)
	}
	record["families"] = []any{}
	if _, err = FamilyForStyle(document, style); !errors.Is(err, (stagefail.Failure{Message: `key not found: "generic"`, Lookup: true})) {
		t.Fatalf("generic family refusal: %#v", err)
	}
}
