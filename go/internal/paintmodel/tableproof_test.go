package paintmodel

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

var proofDigest = strings.Repeat("a", 64)
var otherDigest = strings.Repeat("b", 64)

type tableFixture struct {
	document, proof, entry, grid, span, total  map[string]any
	fragment, native, glyph, glyphPDF, rulePDF map[string]any
}

func newTableFixture(t *testing.T, version string) tableFixture {
	t.Helper()
	f := tableFixture{
		grid: map[string]any{}, total: map[string]any{"type": "document_page_total", "count": int64(1), "pdf_sha256": proofDigest},
		entry: map[string]any{"id": "table", "color": Color},
		proof: map[string]any{"status": "native_paint_verified", "qualified": false, "pdf_sha256": proofDigest, "helper_sha256": proofDigest},
	}
	f.span = map[string]any{"type": "table_grid", "grid": f.grid, "id": "table"}
	f.document = map[string]any{
		"table_paint": f.proof, "block_order": []any{"node"},
		"nodes": map[string]any{"node": map[string]any{"content": []any{f.span}}, "total": f.total},
	}
	f.proof["tables"] = []any{f.entry}
	if version == "" {
		f.entry["page"], f.entry["glyphs"], f.entry["rules"] = int64(1), int64(1), int64(1)
		f.entry["trace_sha256"] = proofDigest
	} else {
		addNativeFragment(&f, version)
	}
	f.bindDigest(t)
	return f
}

func (f tableFixture) bindDigest(t *testing.T) {
	t.Helper()
	sha, err := DigestOf(f.grid)
	if err != nil {
		t.Fatal(err)
	}
	f.entry["grid_sha256"] = sha
}

func addNativeFragment(f *tableFixture, version string) {
	f.proof["schema_version"] = version
	f.glyph = map[string]any{"font": "cmr10", "text": "A", "baseline_sp": []any{int64(0), int64(0)}, "width_sp": int64(0), "size_sp": int64(0)}
	rule := map[string]any{"rect_sp": []any{int64(0), int64(0), int64(0), int64(0)}}
	f.native = map[string]any{"page": int64(1), "glyphs": []any{f.glyph}, "rules": []any{rule}}
	f.grid["schema_version"], f.grid["native_fragments"] = tablemodel.Version, []any{f.native}

	f.fragment = map[string]any{
		"page": int64(1), "trace_sha256": proofDigest, "glyphs": int64(1), "rules": int64(1),
		"maximum_error_bp": 0.0, "origin_bp": []any{0.0, 0.0},
	}
	f.entry["fragments"] = []any{f.fragment}
	if version == geometryProof {
		return
	}
	f.proof["font_encodings"] = map[string]any{}
	f.glyphPDF = map[string]any{"id": "g1", "text": "A", "font": "cmr10", "safe": true, "width": 0.0, "size": 0.0, "baseline": []any{0.0, 0.0}}
	f.rulePDF = map[string]any{"id": "r1", "safe": true, "rect": []any{0.0, 0.0, 0.0, 0.0}}
	f.fragment["position_model"], f.fragment["maximum_residual_bp"] = PositionModel, 0.0
	f.fragment["glyph_bindings"] = []any{map[string]any{"native": int64(0), "pdf": f.glyphPDF}}
	f.fragment["rule_bindings"] = []any{map[string]any{"native": int64(0), "pdf": f.rulePDF}}
	if version == RichVersion {
		f.proof["font_bindings"] = fontProofRecord(map[string]any{})
	}
}

var testContractRoot = filepath.Join("..", "..", "..")

func assertUnchanged(t *testing.T, input any, check func() error, message string) {
	t.Helper()
	before, err := canonjson.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	assertRefusal(t, check(), message)
	after, err := canonjson.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("refusal changed the input record")
	}
}

func TestTablePaintProofVersions(t *testing.T) {
	for _, version := range []string{"", geometryProof, precisionProof, RichVersion} {
		f := newTableFixture(t, version)
		if err := ValidateTables(testContractRoot, f.document); err != nil {
			t.Errorf("version %q: %v", version, err)
		}
	}
}

func TestClassicTablePaintRefusals(t *testing.T) {
	for _, test := range []struct {
		message string
		change  func(tableFixture)
	}{
		{"expected an object, got string", func(f tableFixture) { f.document["table_paint"] = "bad" }},
		{"Schema missing field at $: status", func(f tableFixture) { delete(f.proof, "status") }},
		{`key not found: "block_order"`, func(f tableFixture) { delete(f.document, "block_order") }},
		{"expected an array, got bool", func(f tableFixture) { f.document["block_order"] = true }},
		{`key not found: "id"`, func(f tableFixture) { delete(f.span, "id") }},
		{"Table paint coverage differs", func(f tableFixture) { f.span["id"] = "other" }},
		{"Table paint coverage differs", func(f tableFixture) { f.document["block_order"] = []any{"node", "node"} }},
		{`key not found: "grid"`, func(f tableFixture) { delete(f.span, "grid") }},
		{"Table paint belongs to another grid", func(f tableFixture) { f.grid["extra"] = true }},
		{`key not found: "count"`, func(f tableFixture) { delete(f.total, "count") }},
		{"comparison of int64 with string failed", func(f tableFixture) { f.total["count"] = "1" }},
		{`key not found: "pdf_sha256"`, func(f tableFixture) { delete(f.total, "pdf_sha256") }},
		{"Table paint PDF identity differs from page totals", func(f tableFixture) { f.total["pdf_sha256"] = otherDigest }},
		{"Table paint PDF identity differs from page totals", func(f tableFixture) { f.total["count"] = int64(0) }},
	} {
		t.Run(test.message, func(t *testing.T) {
			f := newTableFixture(t, "")
			test.change(f)
			assertUnchanged(t, f.document, func() error { return ValidateTables(testContractRoot, f.document) }, test.message)
		})
	}
}

func TestRichTablePaintRefusals(t *testing.T) {
	for _, test := range []struct {
		message string
		change  func(tableFixture)
	}{
		{"Invalid PDF font encoding face", func(f tableFixture) { f.proof["font_encodings"] = map[string]any{"CMR10": map[string]any{"65": "A"}} }},
		{"Invalid PDF font slot encoding", func(f tableFixture) { f.proof["font_encodings"] = map[string]any{"cmr10": map[string]any{"65": true}} }},
		{"Rich paint font/PDF binding differs", func(f tableFixture) { f.proof["font_encodings"] = map[string]any{"cmr10": map[string]any{"65": "A"}} }},
		{"Rich paint table inventory differs", func(f tableFixture) { f.entry["id"] = "other" }},
		{"Rich paint belongs to another grid", func(f tableFixture) { f.entry["grid_sha256"] = otherDigest }},
		{"Rich paint colour differs from the table's recorded ink", func(f tableFixture) { f.entry["color"] = "rgb(255, 0, 0)" }},
		{"Rich paint has empty or duplicate fragments", func(f tableFixture) { f.entry["fragments"] = []any{} }},
		{"Rich paint has empty or duplicate fragments", func(f tableFixture) { f.entry["fragments"] = []any{f.fragment, f.fragment} }},
		{"Rich paint page coverage differs", func(f tableFixture) { f.fragment["page"] = int64(2) }},
		{"Rich paint node coverage differs", func(f tableFixture) { f.fragment["glyphs"] = int64(2) }},
		{"Rich paint node coverage differs", func(f tableFixture) { f.fragment["rules"] = int64(2) }},
		{"Invalid geometry vector", func(f tableFixture) { f.fragment["origin_bp"] = []any{0.0} }},
		{"Nonfinite geometry coordinate", func(f tableFixture) { f.fragment["origin_bp"] = []any{0.0, "bad"} }},
		{"Native/PDF binding coverage differs", func(f tableFixture) { f.fragment["glyph_bindings"] = []any{} }},
		{"Native/PDF binding coverage differs", func(f tableFixture) {
			f.fragment["glyph_bindings"] = []any{map[string]any{"native": int64(1), "pdf": f.glyphPDF}}
		}},
		{"Duplicate or malformed table paint binding", func(f tableFixture) { f.glyphPDF["id"] = "r1" }},
		{"Native/PDF text precision binding differs", func(f tableFixture) { f.glyphPDF["text"] = "B" }},
		{"Native/PDF table rule binding differs", func(f tableFixture) { f.rulePDF["rect"] = []any{0.0, 0.0, 2.0, 0.0} }},
		{"Nonfinite geometry coordinate", func(f tableFixture) { f.glyphPDF["width"] = "bad" }},
		{"Table paint precision summary differs from bindings", func(f tableFixture) { f.fragment["maximum_error_bp"] = 0.001 }},
		{"Rich paint PDF binding differs", func(f tableFixture) { f.total["pdf_sha256"] = otherDigest }},
	} {
		t.Run(test.message, func(t *testing.T) {
			f := newTableFixture(t, RichVersion)
			test.change(f)
			assertUnchanged(t, f.document, func() error { return ValidateTables(testContractRoot, f.document) }, test.message)
		})
	}
}

func TestRichFontHeaderPrecedesGlyphFontLookup(t *testing.T) {
	f := newTableFixture(t, RichVersion)
	f.glyph["slot"] = int64(65)
	delete(f.glyph, "font")
	f.bindDigest(t)
	for _, test := range []struct {
		proof map[string]any
		want  stagefail.Failure
	}{
		{map[string]any{}, stagefail.Failure{Message: "Unsupported table font proof"}},
		{fontProofRecord(map[string]any{}), stagefail.Failure{Message: `key not found: "font"`, Lookup: true}},
	} {
		f.proof["font_bindings"] = test.proof
		if err := ValidateTables(testContractRoot, f.document); !errors.Is(err, test.want) {
			t.Errorf("font proof %#v: got %#v, want %#v", test.proof, err, test.want)
		}
	}
}

func TestGeometryProofRefusals(t *testing.T) {
	f := newTableFixture(t, geometryProof)
	f.fragment["maximum_error_bp"] = 0.006
	assertRefusal(t, ValidateTables(testContractRoot, f.document), "Rich paint geometry exceeds tolerance")
	delete(f.fragment, "origin_bp")
	assertRefusal(t, ValidateTables(testContractRoot, f.document), `key not found: "origin_bp"`)
	f.fragment["origin_bp"], f.fragment["maximum_error_bp"] = []any{0.0, 0.0}, 0.0
	if err := ValidateTables(testContractRoot, f.document); err != nil {
		t.Fatalf("corrected proof refused: %v", err)
	}
}

func TestRichPageBindingRefusals(t *testing.T) {
	f := newTableFixture(t, precisionProof)
	secondFragment := map[string]any{}
	maps.Copy(secondFragment, f.fragment)
	second := map[string]any{"id": "second", "grid_sha256": f.entry["grid_sha256"], "color": Color, "fragments": []any{secondFragment}}
	nodes := f.document["nodes"].(map[string]any)
	node := nodes["node"].(map[string]any)
	node["content"] = []any{f.span, map[string]any{"type": "table_grid", "id": "second", "grid": f.grid}}
	f.proof["tables"] = []any{f.entry, second}
	secondFragment["trace_sha256"] = otherDigest
	assertRefusal(t, ValidateTables(testContractRoot, f.document), "Table paint traces differ on one page")
	secondFragment["trace_sha256"] = proofDigest
	assertRefusal(t, ValidateTables(testContractRoot, f.document), "Tables borrow the same PDF paint")
}

func TestTableProofContractErrorsAreReturned(t *testing.T) {
	f := newTableFixture(t, "")
	missingRoot := t.TempDir()
	if err := ValidateTables(missingRoot, f.document); !errors.Is(err, os.ErrNotExist) || !strings.HasPrefix(err.Error(), "pdfpaint: read contract: ") {
		t.Fatalf("read: %T %v", err, err)
	}
	dir := filepath.Join(missingRoot, "schemas")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "table-paint.schema.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTables(missingRoot, f.document); err == nil || !strings.HasPrefix(err.Error(), "pdfpaint: parse contract: ") {
		t.Fatalf("parse: %T %v", err, err)
	}
}

func TestNativeRecordRefusals(t *testing.T) {
	for _, test := range []struct {
		key, message string
		value        any
	}{
		{"font", "expected a string, got bool", true},
		{"width_sp", "expected a number, got string", "bad"},
		{"size_sp", "expected a number, got string", "bad"},
		{"baseline_sp", "Invalid geometry vector", []any{int64(0)}},
	} {
		f := newTableFixture(t, precisionProof)
		f.glyph[test.key] = test.value
		f.bindDigest(t)
		assertRefusal(t, ValidateTables(testContractRoot, f.document), test.message)
	}
	f := newTableFixture(t, precisionProof)
	f.fragment["position_model"] = "bad"
	var read recordReader
	fragment := readPaintFragment(&read, f.fragment)
	if read.err != nil {
		t.Fatal(read.err)
	}
	assertRefusal(t, fragment.checkNative(f.native, precisionProof, FontProof{}), "Unknown table text emission model")
}

func TestPaintDecoderRefusals(t *testing.T) {
	_, err := readPaintEncodings(true)
	assertRefusal(t, err, "Invalid PDF font encoding inventory")
	_, err = DigestOf(struct{}{})
	assertRefusal(t, err, "canonical json: unsupported value of type struct {}")
}
