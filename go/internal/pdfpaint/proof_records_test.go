package pdfpaint_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func proofRecord(t *testing.T, proof *pdfpaint.TableProof) map[string]any {
	t.Helper()
	record, err := proof.Map()
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func checkJSON(t *testing.T, record any, want string) {
	t.Helper()
	data, err := canonjson.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("got %s\nwant %s", data, want)
	}
	value, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := canonjson.Marshal(value)
	if err != nil || string(roundTrip) != string(data) {
		t.Fatalf("round trip: %s, %v", roundTrip, err)
	}
}

func TestTextProofFields(t *testing.T) {
	p := pdfpaint.TextPaintProof{Pages: 2, Glyphs: 3, Color: "black", Status: "verified", PDFSHA256: "p", HelperSHA256: "h", TraceSHA256: "t",
		SchemaVersion: "v", GroupProfile: "group", Canvas: "#ffffff", Inks: []string{"#123456"},
		Backdrops: []paintmodel.Backdrop{{Fill: "#ffffff", Ink: "#123456", Text: "a"}}}
	want := `{"backdrops":[{"fill":"#ffffff","ink":"#123456","text":"a"}],"canvas":"#ffffff","color":"black","glyphs":3,"group_profile":"group","helper_sha256":"h","inks":["#123456"],"pages":2,"pdf_sha256":"p","schema_version":"v","status":"verified","trace_sha256":"t"}`
	first := p.Map()
	checkJSON(t, first, want)
	first["inks"].([]any)[0] = "other"
	first["backdrops"].([]any)[0].(map[string]any)["text"] = "other"
	checkJSON(t, p.Map(), want)
	p.SchemaVersion, p.Canvas, p.Inks, p.Backdrops = "", "", nil, []paintmodel.Backdrop{}
	checkJSON(t, p.Map(), `{"color":"black","glyphs":3,"helper_sha256":"h","pages":2,"pdf_sha256":"p","status":"verified","trace_sha256":"t"}`)
}

func TestClassicProofFieldsAndEmptyTables(t *testing.T) {
	if record := proofRecord(t, nil); record != nil {
		t.Fatalf("nil proof: %#v", record)
	}
	p := pdfpaint.TableProof{PDFSHA256: "p", HelperSHA256: "h", Classic: []pdfpaint.ClassicTableProof{{ID: "x", Page: 4, Rules: 3, Glyphs: 2, Color: "black", GridSHA256: "g", TraceSHA256: "t"}}}
	checkJSON(t, proofRecord(t, &p), `{"helper_sha256":"h","pdf_sha256":"p","qualified":false,"status":"native_paint_verified","tables":[{"color":"black","glyphs":2,"grid_sha256":"g","id":"x","page":4,"rules":3,"trace_sha256":"t"}]}`)
	p.Classic = nil
	if tables := proofRecord(t, &p)["tables"]; !reflect.DeepEqual(tables, []any{}) {
		t.Fatalf("empty tables: %#v", tables)
	}
}

func TestMixedProofFields(t *testing.T) {
	rich := pdfpaint.FragmentMatch{Glyphs: 1, Rules: 1, OriginBP: [2]float64{6, 7}, PositionModel: "model", MaximumErrorBP: 0.25,
		GlyphBindings: []pdfpaint.GlyphBinding{{Native: 3, PDF: paintmodel.ObservedGlyph{ID: "g1", Text: "A", Baseline: [2]float64{1, 2}, Width: 3, Font: "f", Size: 4, Safe: true}}},
		RuleBindings:  []pdfpaint.RuleBinding{{Native: 2, PDF: pdfpaint.ObservedRule{ID: "r2", Rect: [4]float64{1, 2, 3, 4}}}}}
	p := pdfpaint.TableProof{Rich: []pdfpaint.RichTableProof{
		{ID: "a", Color: "ink", GridSHA256: "g", Fragments: []pdfpaint.PageFragment{
			{Page: 1, TraceSHA256: "x", Classic: pdfpaint.ClassicMatch{Glyphs: 2}},
			{Page: 2, TraceSHA256: "y", Rich: &rich}}},
		{ID: "b"},
	}, FontBindings: &pdfpaint.FontEvidence{Bindings: map[string]pdfpaint.FontBinding{}}}
	want := `{"font_bindings":{"bindings":{},"pdf_sha256":"","schema_version":"pdf-table-fonts-1"},"font_encodings":{},"helper_sha256":"","pdf_sha256":"","qualified":false,"schema_version":"table-paint-4","status":"native_paint_verified","tables":[` +
		`{"color":"ink","fragments":[{"glyphs":2,"maximum_error_bp":0.0,"page":1,"rules":0,"trace_sha256":"x"},` +
		`{"glyph_bindings":[{"native":3,"pdf":{"baseline":[1.0,2.0],"font":"f","id":"g1","safe":true,"size":4.0,"text":"A","width":3.0}}],"glyphs":1,"maximum_error_bp":0.25,"maximum_residual_bp":0.0,"origin_bp":[6.0,7.0],"page":2,"position_model":"model","rule_bindings":[{"native":2,"pdf":{"id":"r2","rect":[1.0,2.0,3.0,4.0],"safe":false}}],"rules":1,"trace_sha256":"y"}],` +
		`"grid_sha256":"g","id":"a"},{"color":"","fragments":[],"grid_sha256":"","id":"b"}]}`
	first := proofRecord(t, &p)
	checkJSON(t, first, want)
	tables := first["tables"].([]any)
	fragments := tables[0].(map[string]any)["fragments"].([]any)
	m := fragments[1].(map[string]any)
	m["origin_bp"].([]any)[0] = -1
	m["glyph_bindings"].([]any)[0].(map[string]any)["pdf"].(map[string]any)["baseline"].([]any)[1] = -1
	checkJSON(t, proofRecord(t, &p), want)
}

func TestAliasedFontSourceRecord(t *testing.T) {
	cmap := base64.StdEncoding.EncodeToString([]byte("1 beginbfchar\n<41> <0041>\nendbfchar"))
	source := &pdfpaint.FontSource{FontName: "alias", PostScriptName: "font", Format: new("type1-builtin"),
		TFMPath: "a.tfm", TFMSHA256: "t", FullSourcePath: "a.pfb", FullSourceSHA256: "s",
		Dependencies: map[string]string{"a.tfm": "t", "a.pfb": "s"}, VirtualPackets: map[string]string{}, SlotMap: map[string]int64{"9": 7}, SourceEncoding: map[string]string{"7": "A"}}
	binding := pdfpaint.FontBinding{NativeFont: "alias", PDFFont: "font", Source: source, Slots: []string{"9"},
		Faces: []pdfpaint.FontFace{{Reference: "obj:1 0 R", PostScriptName: "font", CMap: cmap, Encoding: json.RawMessage(`{"/Differences":[65,"/A"]}`)}}}
	p := pdfpaint.TableProof{Rich: []pdfpaint.RichTableProof{}, FontBindings: &pdfpaint.FontEvidence{PDFSHA256: "p", Bindings: map[string]pdfpaint.FontBinding{"alias": binding}}}
	record := proofRecord(t, &p)
	fontRecord := func(r map[string]any) map[string]any {
		return r["font_bindings"].(map[string]any)["bindings"].(map[string]any)["alias"].(map[string]any)
	}
	got := fontRecord(record)
	checkJSON(t, got, `{"faces":[{"cmap":"`+cmap+`","encoding":{"/Differences":[65,"/A"]},"postscript_name":"font","reference":"obj:1 0 R"}],"native_font":"alias","pdf_font":"font","slots":["9"],"source":{"dependencies":{"a.pfb":"s","a.tfm":"t"},"font_name":"alias","format":"type1-builtin","full_source_path":"a.pfb","full_source_sha256":"s","postscript_name":"font","slot_map":{"9":7},"source_encoding":{"7":"A"},"tfm_path":"a.tfm","tfm_sha256":"t","virtual_packets":{}}}`)
	checkJSON(t, record["font_encodings"], `{"alias":{"9":"A"}}`)
	got["source"].(map[string]any)["slot_map"].(map[string]any)["9"] = int64(42)
	got["faces"].([]any)[0].(map[string]any)["encoding"].(map[string]any)["/Differences"].([]any)[0] = nil
	got["slots"].([]any)[0] = nil
	source.Format = nil
	next := fontRecord(proofRecord(t, &p))
	if _, present := next["source"].(map[string]any)["format"]; present {
		t.Fatal("spurious format")
	}
	if source.SlotMap["9"] != 7 || binding.Slots[0] != "9" {
		t.Fatal("serialized binding aliases source fields")
	}
	delete(source.SourceEncoding, "7")
	want := stagefail.Failure{Message: `key not found: "7"`}
	if got, err := p.Map(); got != nil || !errors.Is(err, want) {
		t.Fatalf("physical slot: %#v, %#v", got, err)
	}
}

func TestDirectFaceKeepsUninterpretedEncoding(t *testing.T) {
	cmap := base64.StdEncoding.EncodeToString([]byte("1 beginbfchar\n<41> <0041>\nendbfchar"))
	face := pdfpaint.FontFace{Reference: "obj:2 0 R", PostScriptName: "font", CMap: cmap, Encoding: json.RawMessage(`[null,{},[],1,1.0,9223372036854775808]`)}
	binding := pdfpaint.FontBinding{NativeFont: "font", PDFFont: "font", Slots: []string{"65"}, Faces: []pdfpaint.FontFace{face}}
	p := pdfpaint.TableProof{Rich: []pdfpaint.RichTableProof{}, FontBindings: &pdfpaint.FontEvidence{Bindings: map[string]pdfpaint.FontBinding{"font": binding}}}
	r := proofRecord(t, &p)["font_bindings"].(map[string]any)["bindings"].(map[string]any)["font"].(map[string]any)
	values := r["faces"].([]any)[0].(map[string]any)["encoding"]
	want := []any{nil, map[string]any{}, []any{}, int64(1), canonjson.Float(1), canonjson.Integer("9223372036854775808")}
	if r["source"] != nil || !reflect.DeepEqual(values, want) {
		t.Fatalf("source or encoding changed: %#v", r)
	}
	binding.Faces[0].CMap = "!"
	if got, err := p.Map(); got != nil || !errors.Is(err, (stagefail.Failure{Message: "Malformed PDF font binding: invalid base64"})) {
		t.Fatalf("CMap refusal: %#v, %#v", got, err)
	}
}

func TestBindingNilAndEmptyCollections(t *testing.T) {
	for _, empty := range []bool{false, true} {
		binding := pdfpaint.FontBinding{}
		if empty {
			binding.Faces = []pdfpaint.FontFace{}
			binding.Slots = []string{}
		}
		fonts := &pdfpaint.FontEvidence{Bindings: map[string]pdfpaint.FontBinding{"f": binding}}
		proof := &pdfpaint.TableProof{FontBindings: fonts, Rich: []pdfpaint.RichTableProof{{}}}
		record := proofRecord(t, proof)
		b := record["font_bindings"].(map[string]any)["bindings"].(map[string]any)["f"].(map[string]any)
		for _, field := range []string{"faces", "slots"} {
			list, ok := b[field].([]any)
			if !ok || (list != nil) != empty || len(list) != 0 {
				t.Fatalf("%s (empty=%t): %#v", field, empty, b[field])
			}
		}
		table := record["tables"].([]any)[0].(map[string]any)
		if !reflect.DeepEqual(table["fragments"], []any{}) {
			t.Fatalf("empty fragments: %#v", table)
		}
	}
}

func TestFontBindingsMissingNullAndEmpty(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  error
	}{
		{`{}`, stagefail.Failure{Message: `key not found: "bindings"`, Lookup: true}},
		{`{"bindings":null}`, stagefail.Failure{Message: "expected an object, got <nil>"}},
		{`{"bindings":{}}`, nil},
	} {
		var proof pdfpaint.TableProof
		data := []byte(`{"Rich":[],"FontBindings":` + tc.input + `}`)
		for range 2 {
			if err := json.Unmarshal(data, &proof); err != nil {
				t.Fatal(err)
			}
			if _, err := proof.Map(); !errors.Is(err, tc.want) {
				t.Fatalf("%s: got %#v, want %#v", data, err, tc.want)
			}
			var err error
			data, err = json.Marshal(proof)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestLegacyRichProofJSON(t *testing.T) {
	const fragments = `[{"page":1,"trace_sha256":"c","glyphs":2,"rules":3,"maximum_error_bp":0.25},
		{"page":2,"trace_sha256":"r","glyphs":1,"rules":1,"maximum_error_bp":0.125,"origin_bp":[6,7],
		"position_model":"m","maximum_residual_bp":0.0625,
		"glyph_bindings":[{"native":3,"pdf":{"id":"g","text":"A","baseline":[1,2],"width":3,"font":"F","size":4,"safe":true}}],
		"rule_bindings":[{"native":2,"pdf":{"id":"r","rect":[1,2,3,4],"safe":true}}]}]`
	cmap := base64.StdEncoding.EncodeToString([]byte("1 beginbfchar\n<41> <0041>\nendbfchar"))
	fonts := `{"schema_version":"pdf-table-fonts-1","pdf_sha256":"digest","bindings":{"alias":{
		"native_font":"alias","pdf_font":"font","slots":["9"],"faces":[{"reference":"obj:1 0 R",
		"postscript_name":"font","cmap":"` + cmap + `","encoding":{"/Differences":[65,"/A"]}}],
		"source":{"font_name":"alias","postscript_name":"font","format":"","tfm_path":"a.tfm","tfm_sha256":"t",
		"full_source_path":"a.pfb","full_source_sha256":"s","dependencies":{"a.tfm":"t"},"source_encoding":{"7":"A"},
		"virtual_packets":{},"slot_map":{"9":7}}}}}`
	data := []byte(`{"Rich":[{"Fragments":` + fragments + `}],"FontBindings":` + fonts + `}`)
	check := func(got any, wire string) {
		t.Helper()
		bytes, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var actual, want any
		if err := json.Unmarshal(bytes, &actual); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(wire), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatalf("got %s\nwant %s", bytes, wire)
		}
	}
	var proof pdfpaint.TableProof
	if err := json.Unmarshal(data, &proof); err != nil {
		t.Fatal(err)
	}
	check(proof.Rich[0].Fragments, fragments)
	check(proof.FontBindings, fonts)
	record := proofRecord(t, &proof)
	check(record["tables"].([]any)[0].(map[string]any)["fragments"], fragments)
	check(record["font_bindings"], fonts)
	check(record["font_encodings"], `{"alias":{"9":"A"}}`)
}

func TestLegacyFontProofKeepsUnsupportedVersion(t *testing.T) {
	for _, version := range []string{"pdf-table-fonts-2", ""} {
		data := []byte(`{"Rich":[],"FontBindings":{"schema_version":"` + version + `","pdf_sha256":"` + strings.Repeat("a", 64) + `","bindings":{}}}`)
		for range 2 {
			var proof pdfpaint.TableProof
			if err := json.Unmarshal(data, &proof); err != nil {
				t.Fatal(err)
			}
			fonts := proofRecord(t, &proof)["font_bindings"].(map[string]any)
			if got := fonts["schema_version"]; got != version {
				t.Fatalf("decoded version = %q, want %q", got, version)
			}
			if _, err := paintmodel.ReadFonts(fonts, nil); !errors.Is(err, (stagefail.Failure{Message: "Unsupported table font proof"})) {
				t.Fatalf("version %q: got %v", version, err)
			}
			var err error
			data, err = json.Marshal(proof)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestLegacyFontProofRejectsNullBinding(t *testing.T) {
	var proof pdfpaint.TableProof
	if err := json.Unmarshal([]byte(`{"Rich":[],"FontBindings":{"schema_version":"pdf-table-fonts-1","bindings":{"f":null}}}`), &proof); err == nil {
		t.Fatal("accepted null font binding")
	}
}

func TestLegacyRichFragmentRejectsMalformedCoordinates(t *testing.T) {
	for _, field := range []struct {
		name, fragment, short, long string
	}{
		{"origin", `{"origin_bp":COORDS}`, "[10]", "[10,0,1]"},
		{"baseline", `{"origin_bp":[0,0],"glyph_bindings":[{"pdf":{"baseline":[1,2]}},{"pdf":{"baseline":COORDS}}]}`, "[10]", "[10,0,1]"},
		{"rect", `{"origin_bp":[0,0],"rule_bindings":[{"pdf":{"rect":[1,2,3,4]}},{"pdf":{"rect":COORDS}}]}`, "[10,0,1]", "[10,0,1,2,3]"},
		{"baseline without origin", `{"glyph_bindings":[{"pdf":{"baseline":COORDS}}]}`, "[10]", "[10,0,1]"},
		{"rect without origin", `{"rule_bindings":[{"pdf":{"rect":COORDS}}]}`, "[10,0,1]", "[10,0,1,2,3]"},
	} {
		for _, coords := range []string{field.short, field.long, "[]", "null"} {
			fragment := strings.Replace(field.fragment, "COORDS", coords, 1)
			var proof pdfpaint.TableProof
			if err := json.Unmarshal([]byte(`{"Rich":[{"Fragments":[`+fragment+`]}]}`), &proof); err == nil {
				t.Errorf("accepted %s coordinates %s", field.name, coords)
			}
		}
	}
}
