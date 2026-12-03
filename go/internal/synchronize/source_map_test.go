package synchronize

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func exportedResult() Result {
	const text = "hyphen\n"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	origin := Origin{File: "a.tex", Line: 1, SourceSHA256: digest, Precision: "exact",
		HasChars: true, HasBytes: true, Characters: [2]int64{0, 2}, ByteOffsets: [2]int64{0, 2}}
	last := origin
	last.Characters, last.ByteOffsets = [2]int64{2, 6}, [2]int64{2, 6}
	logical := origin
	logical.Characters, logical.ByteOffsets = [2]int64{0, 6}, [2]int64{0, 6}
	shape := [][4]float64{{1, 2, 3, 4}}
	return Result{SchemaVersion: Schema, Coordinates: DefaultCoordinates,
		PDFSHA256: digest, SynctexSHA256: digest, GlyphMapSHA256: digest,
		Pages:        []PageSize{{Number: 1, Width: 100, Height: 200}, {Number: 2, Width: 100, Height: 200}},
		SourceFiles:  map[string]string{"a.tex": digest},
		Sources:      map[string]CatalogEntry{"a.tex": {ID: "s", File: "a.tex", SHA256: digest, Bytes: int64(len(text)), HasText: true, Text: text}},
		LogicalWords: []LogicalWord{{WordIDs: []string{"a", "b"}, Origin: logical}},
		Words: []*WordRecord{
			{ID: "a", Page: 1, Text: "hy-", NormalizedText: "hy-", Boxes: shape, SourcePrecision: "exact", Origins: []Origin{origin},
				Continues: "b", TransformUnknown: true},
			{ID: "b", Page: 2, Text: "phen", NormalizedText: "phen", Boxes: shape, SourcePrecision: "exact", Origins: []Origin{last},
				Letters: []Letter{{Text: "phen", Boxes: shape}}},
		},
	}
}

func TestExportedSourceMapRoundTrip(t *testing.T) {
	res := exportedResult()
	wire, err := res.Map()
	if err != nil {
		t.Fatal(err)
	}
	data, err := canonjson.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	const wantDigest = "f6a4fb559130eb52eae4558deb5fe63c17531789b649e55701d22a5ce1045d25"
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != wantDigest {
		t.Errorf("canonical source map digest got %s, want %s\n%s", got, wantDigest, data)
	}
	raw, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	decodedWire := raw.(map[string]any)
	if validateErr := sourcemap.Validate(decodedWire); validateErr != nil {
		t.Fatal(validateErr)
	}
	model, err := sourcemap.Decode(decodedWire)
	if err != nil {
		t.Fatal(err)
	}
	if model.PDFSHA256 != res.PDFSHA256 || !model.HasPages || len(model.Pages) != 2 ||
		model.Pages[1].Height != 200 || len(model.Words) != 2 || model.Words[0].Origins[0].Characters[0] != 0 ||
		model.Words[1].Letters[0].Text != "phen" || model.Words[1].Letters[0].Origins == nil {
		t.Fatalf("unexpected reader projection %#v", model)
	}
	index, err := sourcemap.Index(decodedWire)
	if err != nil {
		t.Fatal(err)
	}
	if !canonjson.Equal(index, wire["index"]) {
		t.Fatalf("writer index %v, reader index %v", wire["index"], index)
	}
}

func TestEmptySourceMapAndMissingFragment(t *testing.T) {
	res := Result{SchemaVersion: Schema}
	wire, err := res.Map()
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{
		"pages": "[]", "words": "[]", "logical_words": "[]",
		"source_files": "{}", "sources": "{}", "index": "{}",
		"coordinates": `{"origin":"top-left","source":"TeX shipout glyph map (decision 066)","unit":"bp"}`,
	} {
		data, marshalErr := canonjson.Marshal(wire[field])
		if marshalErr != nil || string(data) != want {
			t.Errorf("%s encoded as %s, %v", field, data, marshalErr)
		}
	}
	res.LogicalWords = []LogicalWord{{WordIDs: []string{"missing"}}}
	_, err = res.Map()
	if want := (stagefail.Failure{Message: `key not found: "id"`, Lookup: true}); !errors.Is(err, want) {
		t.Fatalf("got %#v, want %#v", err, want)
	}
}

func TestSourceMapExportFatalErrorsKeepTheirClassification(t *testing.T) {
	for _, test := range []struct {
		name, message string
		result        Result
	}{
		{"nil word", "runtime error: invalid memory address or nil pointer dereference", Result{Words: []*WordRecord{nil}}},
		{"empty chain", "runtime error: index out of range [0] with length 0", Result{LogicalWords: []LogicalWord{{}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.result.Map()
			var failure stagefail.Failure
			if err == nil || err.Error() != test.message || errors.As(err, &failure) {
				t.Fatalf("got %T (%v), want fatal error %q", err, err, test.message)
			}
		})
	}
}
