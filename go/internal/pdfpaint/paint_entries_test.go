package pdfpaint

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func TestRichMapDerivesEncodingsFromFontBindings(t *testing.T) {
	faces := []FontFace{{Reference: "obj:1 0 R", PostScriptName: "ABCDEF+CMR10"}}
	binding := FontBinding{NativeFont: "CMR10", PDFFont: "cmr10", Faces: faces, Slots: []string{"65"}}
	proof := TableProof{Rich: []RichTableProof{}, FontBindings: &FontEvidence{PDFSHA256: strings.Repeat("a", 64), Bindings: map[string]FontBinding{"cmr10": binding}}}
	for _, glyph := range []struct{ hex, text string }{{"0041", "A"}, {"0042", "B"}} {
		faces[0].CMap = base64.StdEncoding.EncodeToString([]byte("1 beginbfchar\n<41> <" + glyph.hex + ">\nendbfchar"))
		want := map[string]any{"cmr10": map[string]any{"65": glyph.text}}
		record, err := proof.Map()
		if err != nil {
			t.Fatal(err)
		}
		if got := record["font_encodings"]; !reflect.DeepEqual(got, want) {
			t.Errorf("font_encodings = %#v, want %#v", got, want)
		}
	}

	proof.FontBindings = nil
	want := stagefail.Failure{Message: `key not found: "bindings"`, Lookup: true}
	if _, got := proof.Map(); !errors.Is(got, want) {
		t.Errorf("missing bindings: got %#v, want %#v", got, want)
	}
}

func TestReadTablesRefusalKeepsPreviousEntries(t *testing.T) {
	reading := map[string]any{"blocks": []any{}, "notes": map[string]any{"notes": []any{}}}
	grid := map[string]any{"schema_version": tablemodel.Version}
	second := map[string]any{"schema_version": tablemodel.Version}
	document := map[string]any{
		"block_order": []any{"node"},
		"nodes": map[string]any{"node": map[string]any{"content": []any{
			map[string]any{"type": "table_grid", "id": "first", "grid": grid},
			map[string]any{"type": "table_grid", "id": "second", "grid": second},
		}}},
	}
	previous, err := ReadTables("../../..", reading, document)
	if err != nil || len(previous) != 2 {
		t.Fatalf("first read: %v, %v", previous, err)
	}

	for _, test := range []struct {
		cells   any
		message string
	}{
		{"bad", "expected an array, got string"},
		{[]any{map[string]any{"content": []any{map[string]any{"text": "x", "color": "#zz0000"}}}}, `Invalid table ink "#zz0000"`},
	} {
		second["cells"] = test.cells
		got, err := ReadTables("../../..", reading, document)
		var failure stagefail.Failure
		ok := errors.As(err, &failure)
		if got != nil || !ok || failure.Message != test.message {
			t.Fatalf("refused read: %v, %T %v", got, err, err)
		}
		if previous[0].ID != "first" || previous[1].ID != "second" {
			t.Fatal("the refused read changed prior entries")
		}
	}
	delete(second, "cells")
	if retried, err := ReadTables("../../..", reading, document); err != nil || !reflect.DeepEqual(previous, retried) {
		t.Fatalf("retry: %v, %v", retried, err)
	}
}

func TestFontFacesResolveReferencesInInventoryOrder(t *testing.T) {
	inventory := objectsOf([]byte(`{
		"obj:9 0 R":{"value":{"/Subtype":"/Type1","/BaseFont":"/ABCDEF+CMR10","/ToUnicode":"3 0 R","/Encoding":"4 0 R"}},
		"obj:1 0 R":{"value":{"/Subtype":"/Type1","/BaseFont":"/CMR10","/ToUnicode":"3 0 R"}},
		"obj:3 0 R":{"stream":{"data":"cmap"}},
		"obj:4 0 R":{"value":{"/Differences":[65,"/A"]}}
	}`))
	faces := collectFaces(inventory, "cmr10", false)
	if len(faces) != 2 || faces[0].Reference != "obj:9 0 R" || faces[1].Reference != "obj:1 0 R" || faces[0].PostScriptName != "ABCDEF+CMR10" || faces[0].CMap != "cmap" {
		t.Fatalf("faces: %#v", faces)
	}
	if string(faces[0].Encoding) != `{"/Differences":[65,"/A"]}` || string(faces[1].Encoding) != "null" {
		t.Fatalf("encodings: %s, %s", faces[0].Encoding, faces[1].Encoding)
	}
	faces[0].Encoding[0] = '!'
	next := collectFaces(inventory, "cmr10", false)
	if string(next[0].Encoding) != `{"/Differences":[65,"/A"]}` {
		t.Fatalf("inventory changed: %s", next[0].Encoding)
	}
}

func TestTableEvidenceFileBytes(t *testing.T) {
	dir := t.TempDir()
	if err := writeTableProof(dir, &TableProof{HelperSHA256: "h", PDFSHA256: "p"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "paint.json")
	want := "{\n  \"helper_sha256\": \"h\",\n  \"pdf_sha256\": \"p\",\n  \"qualified\": false,\n  \"status\": \"native_paint_verified\",\n  \"tables\": [\n\n  ]\n}\n"
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Fatalf("evidence: %q, %v", data, err)
	}
	refusal := stagefail.Failure{Message: `key not found: "bindings"`, Lookup: true}
	if err := writeTableProof(dir, &TableProof{Rich: []RichTableProof{}}); !errors.Is(err, refusal) {
		t.Fatalf("missing bindings: %#v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Fatalf("refusal changed evidence: %q, %v", data, err)
	}
}
