package bundle

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/zgzip"
)

func bundleDocument(t *testing.T) object {
	t.Helper()
	id := "n-" + strings.Repeat("1", 64)
	return object{"schema_version": "paper-0.1", "profile": "paper-reading-diagnostic-v1",
		"identity": object{"id": "fixture", "input_sha256": strings.Repeat("2", 64)},
		"metadata": object{"status": "unavailable"}, "root": id,
		"nodes": object{id: object{"id": id, "type": "document", "children": []any{},
			"provenance": object{"inspection_key": "root", "source_hint": "unavailable"}}},
		"labels": object{}, "assets": object{"status": "unverified"},
		"status": "diagnostic", "qualified": false, "block_order": []any{}, "main_block_order": []any{},
		"note_order": []any{}, "unverified_requirements": paperdoc.Gaps}
}

// wireEnvelope describes the published JSON shape independently of the adapter.
func wireEnvelope(t *testing.T, version string, payload object) []byte {
	t.Helper()
	hashes := object{}
	for key, value := range payload {
		digest, err := canonjson.Digest(value)
		if err != nil {
			t.Fatal(err)
		}
		hashes[key] = digest
	}
	return canonical(t, object{"schema_version": version, "payload": payload, "sha256": hashes})
}

func writeFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBundleEnvelopeBytesAndVersions(t *testing.T) {
	document := bundleDocument(t)
	input := decodeFixture(t, `{"capabilities":{"extension":[0,0.0,-0.0,null,[],{},{"large":9223372036854775808,"text":"<&/"}]},"losses":[{"extension":{"x":null}}],"source_map":null}`)
	input["document"] = document
	payload := Payload(input)
	if !bytes.Equal(CanonicalEnvelope(payload), wireEnvelope(t, Version, payload)) {
		t.Fatal("canonical envelope or hashes differ")
	}
	for _, version := range []string{"bundle-1.0", "bundle-1.1", Version} {
		t.Run(version, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "document.json")
			writeFixture(t, path, wireEnvelope(t, version, payload))
			if got := Read("../../..", path); !bytes.Equal(canonical(t, got), canonical(t, payload)) {
				t.Fatal("reading changed payload bytes")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "document.json.gz")
	report := Write("../../..", path, input)
	want := append(wireEnvelope(t, Version, payload), '\n')
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	exact, err := zgzip.Compress(want)
	if err != nil || !bytes.Equal(stored, exact) {
		t.Fatalf("stored gzip differs: %v", err)
	}
	if report["sha256"] != hexSum(stored) || report["bytes"] != int64(len(stored)) || report["expanded_bytes"] != int64(len(want)) {
		t.Errorf("incorrect receipt: %v", report)
	}
	if got := Read("../../..", path); !bytes.Equal(canonical(t, got), canonical(t, payload)) {
		t.Fatal("gzip round trip changed payload bytes")
	}
}

func TestBareDocumentAndPayloadDefaults(t *testing.T) {
	document := bundleDocument(t)
	path := filepath.Join(t.TempDir(), "document.json")
	writeFixture(t, path, canonical(t, document))
	got := Read("../../..", path)
	want := object{"document": document, "layout": nil, "source_map": nil, "losses": []any{}, "capabilities": object{}}
	if !bytes.Equal(canonical(t, got), canonical(t, want)) {
		t.Fatal("bare document defaults differ")
	}
	explicit := Payload(object{"document": document, "losses": nil, "capabilities": nil})
	if explicit["losses"] != nil || explicit["capabilities"] != nil || len(explicit) != len(want) {
		t.Fatalf("explicit null was replaced by a default: %v", explicit)
	}
}

func TestLegacyLossesRoundTrip(t *testing.T) {
	payload := object{"document": bundleDocument(t), "layout": nil, "source_map": nil,
		"losses": []any{"legacy"}, "capabilities": object{}}
	directory := t.TempDir()
	first := filepath.Join(directory, "legacy.json")
	writeFixture(t, first, append(wireEnvelope(t, Version, payload), '\n'))
	second := filepath.Join(directory, "rewritten.json")
	WriteBook("../../..", second, Read("../../..", first), nil)
	sameFileBytes(t, first, second)
}

func TestBundleRejectsInvalidEnvelope(t *testing.T) {
	document := bundleDocument(t)
	path := filepath.Join(t.TempDir(), "document.json")
	writeFixture(t, path, wireEnvelope(t, Version, Payload(object{"document": []any{}})))
	expectBundleFailure(t, "expected an object", func() { Read("../../..", path) })
	expectBundleFailure(t, "expected an object", func() { WriteBook("../../..", path, object{"document": []any{}}, nil) })
	writeFixture(t, path, []byte(`{"payload":{}`))
	expectBundleFailure(t, "Invalid document bundle: decode json:", func() { Read("../../..", path) })
	corrupt := bytes.Replace(CanonicalEnvelope(Payload(object{"document": document})), []byte(`"layout":null`), []byte(`"layout":{}`), 1)
	writeFixture(t, path, corrupt)
	expectBundleFailure(t, "Bundle content hash differs: layout", func() { Read("../../..", path) })
}

func TestValidateSkipsNonObjectOptionalFields(t *testing.T) {
	document := bundleDocument(t)
	want := canonical(t, Validate("../../..", object{"document": document}))
	for _, key := range []string{"layout", "source_map"} {
		t.Run(key, func(t *testing.T) {
			payload := object{"document": document, key: []any{"legacy"}}
			if got := canonical(t, Validate("../../..", payload)); !bytes.Equal(got, want) {
				t.Fatalf("validation receipt = %s, want %s", got, want)
			}
		})
	}
}

func TestLayoutProjectionValidatesTypesAtUse(t *testing.T) {
	digest := strings.Repeat("a", 64)
	tests := []struct{ fields, want string }{
		{`"pages":null`, "expected an array, got <nil>"},
		{`"pages":[{"number":1.0,"width":0,"height":1}]`, "expected an integer"},
		{`"pages":[{"number":1,"width":"0","height":1}]`, "can't convert string into Float"},
		{`"pages":[{"number":1,"height":1}]`, `key not found: "width"`},
		{`"pages":[[]]`, "expected an object"},
	}
	for _, test := range tests {
		t.Run(test.fields, func(t *testing.T) {
			record := decodeFixture(t, `{"pdf_sha256":"`+digest+`",`+test.fields+`}`)
			if got := DecodePageGeometry(record, false); got.PDFSHA256 != digest || got.HasPages || got.Pages != nil {
				t.Fatalf("digest-only projection: %+v", got)
			}
			expectBundleFailure(t, test.want, func() { DecodePageGeometry(record, true) })
		})
	}
	reference := decodeFixture(t, `{"storage":"layout-parts-1","parts":[{"first_page":1,"last_page":"1"}],"page_count":1}`)
	expectBundleFailure(t, "expected an integer, got string", func() { AttachLayout(reference, t.TempDir()) })
}

func TestPayloadAndLayoutViewsOwnNestedJSON(t *testing.T) {
	input := decodeFixture(t, `{"document":{},"layout":{"pages":[{"number":1,"extension":{"items":[{"key":"original"}]}}]},"source_map":{"words":[]},"losses":[{"fields":[]}],"capabilities":{"additional":{"value":0}}}`)
	want := canonical(t, input)
	view := Payload(input)
	view["document"].(object)["new"] = true
	view["source_map"].(object)["words"] = []any{true}
	asMap(asList(view["losses"])[0])["fields"] = nil
	fetchMap(fetchMap(view, "capabilities"), "additional")["value"] = int64(99)
	layout := fetchMap(input, "layout")
	for _, clone := range []object{fetchMap(view, "layout"), AttachLayout(layout, "."), WithoutDirectory(layout), WholeLayout(layout)} {
		mutatePageExtension(asMap(fetchList(clone, "pages")[0]))
	}
	EachLayoutPages(layout, func(_ int, pages []any) {
		mutatePageExtension(asMap(pages[0]))
		pages[0] = nil
	})
	if !bytes.Equal(canonical(t, input), want) {
		t.Fatal("editing a view changed its source")
	}
}

func TestPayloadOwnsTypedExtensionContainers(t *testing.T) {
	list := []string{"original"}
	labels := map[string]string{"key": "original"}
	view := Payload(object{"document": object{}, "capabilities": object{"list": list, "labels": labels}})
	capabilities := fetchMap(view, "capabilities")
	capabilities["list"].([]string)[0] = "changed"
	capabilities["labels"].(map[string]string)["key"] = "changed"
	if list[0] != "original" {
		t.Error("editing the view changed the source slice")
	}
	if labels["key"] != "original" {
		t.Error("editing the view changed the source map")
	}
}

func TestReconstructPreservesNullSourcePDFDigest(t *testing.T) {
	if command.Resolve("mutool") == "" {
		t.Skip("mutool not installed")
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`)
	page := object{"number": int64(1), "svg": base64.StdEncoding.EncodeToString(svg), "svg_sha256": hexSum(svg)}
	layout := object{"schema_version": "layout-1.2", "pdf_sha256": nil, "pages": []any{page}}
	directory := t.TempDir()
	receipt := Reconstruct(layout, directory)
	if digest, present := receipt["source_pdf_sha256"]; !present || digest != nil {
		t.Fatalf("source_pdf_sha256 = %v (present: %t), want null", digest, present)
	}
	if _, err := os.Stat(filepath.Join(directory, "reconstructed.pdf")); err != nil {
		t.Fatal(err)
	}
}

func TestStoredLayoutViewsOwnPartMetadataAndSVGGeometry(t *testing.T) {
	directory := t.TempDir()
	layout, reference := storedBook(t, directory)
	reference["extension"] = decodeFixture(t, `{"items":[0,null,{},[]]}`)
	attached := AttachLayout(reference, directory)
	want := canonical(t, attached)
	view := WithoutDirectory(attached)
	asMap(fetchList(view, "parts")[0])["file"] = "changed"
	fetchList(fetchMap(view, "extension"), "items")[0] = true
	whole := WholeLayout(attached)
	fetchList(fetchMap(whole, "extension"), "items")[1] = false
	binding := fetchMap(asMap(firstGlyphs(whole)[0]), "outline_binding")
	fetchList(binding, "matrix")[0] = int64(-123)
	if !bytes.Equal(canonical(t, attached), want) {
		t.Fatal("editing a view changed the stored reference")
	}
	if restored := WholeLayout(attached); !bytes.Equal(canonical(t, restored["pages"]), canonical(t, layout["pages"])) {
		t.Fatal("editing restored geometry changed a subsequent read")
	}
	if len(fetchList(fetchMap(reference, "extension"), "items")) != 4 || reference[directoryKey] != nil {
		t.Fatal("attaching a layout changed its input")
	}
}

func TestPreparedPageOwnsItsInput(t *testing.T) {
	writer := NewLayoutWriter(t.TempDir(), 1, nil)
	layout := bookLayout(t, 1)
	page := asMap(fetchList(layout, "pages")[0])
	page["extension"] = decodeFixture(t, `{"items":[{"key":"original"}],"optional":null,"zero":0}`)
	want := canonical(t, page)
	prepared := writer.Prepare(page)
	mutatePageExtension(page)
	writer.Add(prepared)
	attached := AttachLayout(writer.Finish(layout), writer.directory)
	EachLayoutPages(attached, func(_ int, pages []any) {
		if !bytes.Equal(canonical(t, pages[0]), want) {
			t.Fatal("editing the input changed a prepared page")
		}
	})
}

func mutatePageExtension(page object) {
	extension := fetchMap(page, "extension")
	asMap(fetchList(extension, "items")[0])["key"] = "changed"
}

func decodeFixture(t *testing.T, json string) object {
	t.Helper()
	value, err := canonjson.Decode(strings.NewReader(json))
	if err != nil {
		t.Fatal(err)
	}
	return asMap(value)
}

func expectBundleFailure(t *testing.T, want string, run func()) {
	t.Helper()
	failure := catchFailure(run)
	if failure == nil || !strings.HasPrefix(failure.Message, want) {
		t.Fatalf("failure = %v, want %q", failure, want)
	}
}

func TestStoredBundleWritesBackTheSameEnvelopeAndPartFiles(t *testing.T) {
	document := bundleDocument(t)
	layout := bookLayout(t, 2)
	layout["extension"] = decodeFixture(t, `{"zero":0,"empty":[],"null":null,"nested":{"float":1.0}}`)
	payload := Payload(object{"document": document, "layout": layout})
	first := filepath.Join(t.TempDir(), "document.json.gz")
	WriteBook("../../..", first, payload, []int64{2})
	read := Read("../../..", first)
	attached := fetchMap(read, "layout")
	if got := WholeLayout(attached); !bytes.Equal(canonical(t, got), canonical(t, layout)) {
		t.Fatal("restoring the whole layout changed its bytes")
	}
	second := filepath.Join(t.TempDir(), "document.json.gz")
	Write("../../..", second, read)
	sameFileBytes(t, first, second)
	for _, value := range fetchList(attached, "parts") {
		name := filepath.FromSlash(fetchString(asMap(value), "file"))
		sameFileBytes(t, filepath.Join(filepath.Dir(first), name), filepath.Join(filepath.Dir(second), name))
	}
}

func sameFileBytes(t *testing.T, first, second string) {
	t.Helper()
	want, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("round trip changed %s", filepath.Base(first))
	}
}
