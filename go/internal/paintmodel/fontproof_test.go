package paintmodel

import (
	"encoding/base64"
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func fontProofRecord(bindings map[string]any) map[string]any {
	return map[string]any{"schema_version": TableFontsVersion, "pdf_sha256": proofDigest, "bindings": bindings}
}

func fontBindingRecord() (map[string]any, map[string]any) {
	cmap := base64.StdEncoding.EncodeToString([]byte("1 beginbfchar\n<41> <0041>\nendbfchar"))
	face := map[string]any{"reference": "obj:1 0 R", "postscript_name": "ABCDEF+CMR10", "cmap": cmap, "encoding": nil}
	binding := map[string]any{"pdf_font": "cmr10", "native_font": "CMR10", "source": nil, "faces": []any{face}, "slots": []any{"65"}}
	return binding, face
}

func sourceFontRecord() map[string]any {
	vector := map[string]any{}
	for code := range 256 {
		vector[strconv.Itoa(code)] = ".notdef"
	}
	vector["65"] = "A"
	return map[string]any{
		"font_name": "CMR10", "postscript_name": "CMR10",
		"tfm_path": "font.tfm", "full_source_path": "font.pfb", "tfm_sha256": proofDigest, "full_source_sha256": otherDigest,
		"dependencies":    map[string]any{"font.tfm": proofDigest, "font.pfb": otherDigest},
		"source_encoding": vector, "virtual_packets": map[string]any{}, "slot_map": map[string]any{"65": int64(65)},
	}
}

func requiredGlyph() NativeGlyphInput {
	return NativeGlyphInput{Font: "CMR10", HasSlot: true, Slot: 65}
}

func TestReadFonts(t *testing.T) {
	binding, face := fontBindingRecord()
	found := map[string]any{"cmr10": binding}
	record := fontProofRecord(found)
	glyphs := []NativeGlyphInput{requiredGlyph()}
	want := map[string]string{"65": "A"}
	for _, sourced := range []bool{false, true} {
		if sourced {
			binding["source"] = sourceFontRecord()
			face["encoding"] = map[string]any{"/Differences": []any{int64(65), "/A"}}
		}
		proof, err := ReadFonts(record, glyphs)
		if err != nil {
			t.Fatal(err)
		}
		if proof.PDFSHA256 != proofDigest || proof.Names["cmr10"] != "cmr10" || !maps.Equal(proof.Encodings["cmr10"], want) {
			t.Fatalf("wrong proof: %+v", proof)
		}
	}
}

func TestFontProofRefusals(t *testing.T) {
	for _, test := range []struct {
		message string
		change  func(map[string]any, map[string]any)
	}{
		{"Unsupported table font proof", func(record, _ map[string]any) { record["schema_version"] = "unsupported" }},
		{"Invalid evidence digest", func(record, _ map[string]any) { record["pdf_sha256"] = "bad" }},
		{"Table font binding coverage differs", func(record, _ map[string]any) { record["bindings"] = map[string]any{} }},
		{"Native slot binding identity differs", func(_, binding map[string]any) { binding["slots"] = []any{"66"} }},
	} {
		t.Run(test.message, func(t *testing.T) {
			binding, _ := fontBindingRecord()
			record := fontProofRecord(map[string]any{"cmr10": binding})
			test.change(record, binding)
			assertUnchanged(t, record, func() error {
				proof, err := ReadFonts(record, []NativeGlyphInput{requiredGlyph()})
				if proof.PDFSHA256 != "" || proof.Encodings != nil || proof.Names != nil {
					t.Fatal("refusal exposed a partial proof")
				}
				return err
			}, test.message)
		})
	}
}

func TestFontBindingRefusals(t *testing.T) {
	for _, test := range []struct {
		message string
		change  func(binding, face map[string]any)
	}{
		{`key not found: "pdf_font"`, func(b, _ map[string]any) { delete(b, "pdf_font") }},
		{"Invalid PDF font face identity", func(b, _ map[string]any) { b["pdf_font"] = "CMR10" }},
		{"Missing PDF font faces", func(b, _ map[string]any) { b["faces"] = []any{} }},
		{"PDF font face binding differs", func(_, f map[string]any) { f["reference"] = "invalid" }},
		{"Duplicate PDF font face", func(b, f map[string]any) { b["faces"] = []any{f, f} }},
		{"Invalid source font binding", func(b, _ map[string]any) { b["source"] = "bad" }},
		{"Native/PDF alias has no source binding", func(b, _ map[string]any) { b["native_font"] = "cmr12" }},
		{"Malformed PDF font binding: invalid base64", func(_, f map[string]any) { f["cmap"] = "?" }},
		{"Missing or ambiguous PDF Unicode for CMR10:66", func(b, _ map[string]any) { b["slots"] = []any{"66"} }},
	} {
		t.Run(test.message, func(t *testing.T) {
			binding, face := fontBindingRecord()
			test.change(binding, face)
			assertUnchanged(t, binding, func() error { return ValidateFontBinding(binding) }, test.message)
		})
	}
}

func TestSourceFontRefusals(t *testing.T) {
	for _, test := range []struct {
		message string
		change  func(binding, source, face map[string]any)
	}{
		{"Source/PDF font names differ", func(_, s, _ map[string]any) { s["postscript_name"] = "bad" }},
		{"Invalid evidence digest", func(_, s, _ map[string]any) { s["tfm_sha256"] = "bad" }},
		{"Invalid source font dependencies", func(_, s, _ map[string]any) { s["dependencies"] = true }},
		{"Source font dependency binding differs", func(_, s, _ map[string]any) { s["tfm_sha256"] = otherDigest }},
		{`key not found: "other.tfm"`, func(_, s, _ map[string]any) { s["tfm_path"] = "other.tfm" }},
		{"Invalid source font encoding vector", func(_, s, _ map[string]any) { s["source_encoding"] = map[string]any{} }},
		{"Invalid source font encoding vector", func(_, s, _ map[string]any) { s["source_encoding"].(map[string]any)["65"] = "/" }},
		{`invalid value for Integer(): "bad"`, func(b, _, _ map[string]any) { b["slots"] = []any{"bad"} }},
		{"Invalid virtual font packet inventory", func(_, s, _ map[string]any) { s["virtual_packets"] = "" }},
		{"Invalid virtual font packets", func(_, s, _ map[string]any) { s["virtual_packets"] = map[string]any{"65": true} }},
		{"Virtual font packet identity differs", func(_, s, _ map[string]any) { s["virtual_packets"] = map[string]any{"65": "bad"} }},
		{"Native virtual slot mapping differs", func(_, s, _ map[string]any) { s["slot_map"] = map[string]any{"65": int64(66)} }},
		{"Native virtual slot mapping differs", func(b, _, _ map[string]any) { b["slots"] = []any{"65", "65"} }},
		{"Named slot binding requires explicit PDF encoding differences", func(_, _, f map[string]any) { f["encoding"] = nil }},
		{"Unmapped source font glyph name", func(_, s, _ map[string]any) { s["source_encoding"].(map[string]any)["65"] = ".notdef" }},
	} {
		t.Run(test.message, func(t *testing.T) {
			binding, face := fontBindingRecord()
			source := sourceFontRecord()
			binding["source"] = source
			face["encoding"] = map[string]any{"/Differences": []any{int64(65), "/A"}}
			test.change(binding, source, face)
			assertUnchanged(t, binding, func() error { return ValidateFontBinding(binding) }, test.message)
		})
	}
}

func TestSlotMapLookupPrecedesVirtualPacketCoverage(t *testing.T) {
	binding, face := fontBindingRecord()
	face["encoding"] = map[string]any{"/Differences": []any{int64(65), "/A"}}
	source := sourceFontRecord()
	binding["source"] = source
	source["virtual_packets"] = map[string]any{"66": "(CHARACTER D 66 (MAP (SETCHAR D 66)))"}
	delete(source, "slot_map")
	want := stagefail.Failure{Message: `key not found: "slot_map"`, Lookup: true}
	if err := ValidateFontBinding(binding); !errors.Is(err, want) {
		t.Errorf("missing slot_map: got %#v, want %#v", err, want)
	}
	source["slot_map"] = map[string]any{"66": int64(66)}
	want = stagefail.Failure{Message: "Native virtual slot mapping differs"}
	if err := ValidateFontBinding(binding); !errors.Is(err, want) {
		t.Errorf("packet coverage: got %#v, want %#v", err, want)
	}
}

func TestEncodingVectorRefusals(t *testing.T) {
	for _, test := range []struct {
		message string
		entries []any
	}{
		{"Invalid PDF encoding byte", []any{int64(-1)}},
		{"Invalid PDF encoding byte", []any{int64(256)}},
		{"Invalid PDF encoding glyph", []any{"/A"}},
		{"Invalid PDF encoding glyph", []any{int64(65), "A"}},
		{"Repeated PDF encoding byte", []any{int64(65), "/A", int64(65), "/B"}},
	} {
		_, err := decodeEncodingVector(map[string]any{"/Differences": test.entries})
		assertRefusal(t, err, test.message)
	}
	for _, test := range []struct {
		source map[string]string
		vector map[string]string
		key    string
	}{
		{map[string]string{}, map[string]string{}, "65"},
		{map[string]string{"65": "66"}, map[string]string{}, "66"},
	} {
		_, _, err := slotCandidates("65", true, test.source, test.vector, nil, nil)
		assertRefusal(t, err, "key not found: "+strconv.Quote(test.key))
	}
}

func TestCMapRefusals(t *testing.T) {
	for _, test := range []struct{ input, message string }{
		{"\xff", "PDF CMap is too large or not ASCII"},
		{strings.Repeat("a", 1_048_577), "PDF CMap is too large or not ASCII"},
		{"begincmap\nendcmap", "Missing or unsupported PDF Unicode CMap"},
		{"1 beginbfchar\n<100> <0041>\nendbfchar", "Unsupported PDF Type1 slot range"},
		{"1 beginbfchar\n<41> <41>\nendbfchar", "Invalid PDF Unicode target"},
		{"2 beginbfchar\n<41> <0041>\n<41> <0042>\nendbfchar", "Conflicting PDF Unicode slot"},
		{"1 beginbfchar\n<41> <D800>\nendbfchar", "Invalid PDF Unicode slot: invalid surrogate in UTF-16BE"},
		{"1 beginbfrange\n<41> <42> <FFFF>\nendbfrange", `Invalid PDF Unicode slot: incomplete "\x00" on UTF-16BE`},
	} {
		_, err := parseCMap([]byte(test.input))
		assertRefusal(t, err, test.message)
	}
	_, err := hexInteger("no")
	assertRefusal(t, err, `Invalid PDF Unicode slot: invalid value for Integer(): "no"`)
}

func TestNativeGlyphRefusals(t *testing.T) {
	for _, test := range []struct {
		glyph     NativeGlyphInput
		encodings map[string]map[string]string
		message   string
	}{
		{NativeGlyphInput{Font: "CMR10", HasSlot: true, Slot: 256}, nil, "Invalid native eight-bit font slot"},
		{requiredGlyph(), nil, "Missing PDF font encoding: cmr10"},
		{requiredGlyph(), map[string]map[string]string{"cmr10": {"66": "A"}}, "Missing PDF font slot: cmr10:65"},
		{NativeGlyphInput{Font: "CMR10", Text: "[unmapped]"}, nil, "Unmapped native table glyph"},
	} {
		glyph, err := ProjectGlyph(test.glyph, FontProof{Encodings: test.encodings})
		assertRefusal(t, err, test.message)
		if glyph != (ExpectedGlyph{}) {
			t.Fatal("refusal exposed a partial glyph")
		}
	}
}

func TestFontRequirementRefusals(t *testing.T) {
	for _, test := range []struct {
		glyphs  []NativeGlyphInput
		message string
	}{
		{[]NativeGlyphInput{{HasSlot: true}}, "Invalid native font name"},
		{[]NativeGlyphInput{{HasSlot: true, Slot: -1, Font: "CMR10"}}, "Invalid native font slots"},
		{[]NativeGlyphInput{requiredGlyph(), {HasSlot: true, Slot: 66, Font: "cmr10"}}, "Conflicting normalized native font names"},
	} {
		proof, err := FontRequirements(test.glyphs)
		assertRefusal(t, err, test.message)
		if proof != nil {
			t.Fatal("refusal exposed partial font requirements")
		}
	}
}
