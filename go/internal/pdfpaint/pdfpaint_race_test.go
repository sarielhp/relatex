package pdfpaint

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
)

// raceFragments are the page-fragment records the concurrent decoders read: a classic match, a
// rich match, an empty object, and the malformed, truncated and bogus-coordinate forms.
var raceFragments = []struct {
	name string
	data string
	ok   bool
}{
	{"classic", `{"page":1,"trace_sha256":"t","glyphs":2}`, true},
	{"rich", `{"page":2,"trace_sha256":"r","origin_bp":[6,7],"glyphs":1}`, true},
	{"empty object", `{}`, true},
	{"extreme origin", `{"origin_bp":[1e300,-1e300]}`, true},
	{"empty", ``, false},
	{"truncated", `{"origin_bp":[6`, false},
	{"array", `[]`, false},
	{"short origin", `{"origin_bp":[6]}`, false},
	{"long origin", `{"origin_bp":[6,7,8]}`, false},
	{"non-numeric origin", `{"origin_bp":["a",7]}`, false},
	{"null origin", `{"origin_bp":null}`, false},
	{"short baseline", `{"origin_bp":[6,7],"glyph_bindings":[{"pdf":{"baseline":[1]}}]}`, false},
	{"bogus page", `{"page":"one"}`, false},
	{"overflowing page", `{"page":9223372036854775808}`, false},
}

// decodeRaceFragment decodes one record, turning a panic into an error so a hostile record is
// reported rather than crashing the test binary.
func decodeRaceFragment(data string) (fragment PageFragment, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return fragment, json.Unmarshal([]byte(data), &fragment)
}

// TestPageFragmentMalformedRecords: empty, truncated and bogus-coordinate records are refused
// with an error (never a panic), while the extreme-but-finite origin still decodes.
func TestPageFragmentMalformedRecords(t *testing.T) {
	for _, entry := range raceFragments {
		_, err := decodeRaceFragment(entry.data)
		if entry.ok && err != nil {
			t.Errorf("%s: refused: %v", entry.name, err)
		}
		if !entry.ok && err == nil {
			t.Errorf("%s: accepted", entry.name)
		}
		if err != nil && strings.HasPrefix(err.Error(), "panic:") {
			t.Errorf("%s: panicked: %v", entry.name, err)
		}
	}
}

// TestTableProofMalformedRecords: a truncated proof, wrong rich/font shapes and null bindings are
// refused; a proof whose schema root is present but whose bindings are null is decoded and then
// refused when mapped.
func TestTableProofMalformedRecords(t *testing.T) {
	for _, data := range []string{
		``,
		`{"Rich":`,
		`{"Rich":"no"}`,
		`{"Rich":[{"Fragments":[{"origin_bp":[1]}]}]}`,
		`{"FontBindings":{"bindings":{"f":null}}}`,
		`{"FontBindings":[]}`,
	} {
		var proof TableProof
		if err := json.Unmarshal([]byte(data), &proof); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
	var proof TableProof
	if err := json.Unmarshal([]byte(`{"Rich":[],"FontBindings":{"bindings":null}}`), &proof); err != nil {
		t.Fatalf("missing bindings root: %v", err)
	}
	if _, err := proof.Map(); err == nil {
		t.Error("null bindings mapped")
	}
	if err := json.Unmarshal([]byte(`{"Rich":[],"FontBindings":{}}`), &proof); err != nil {
		t.Fatalf("missing font schema: %v", err)
	}
	if _, err := proof.Map(); err == nil {
		t.Error("missing bindings key mapped")
	}
}

// TestReadTablesMalformedAndMissingRoots: missing top-level reading and document fields are
// returned as errors, not panics.
func TestReadTablesMalformedAndMissingRoots(t *testing.T) {
	for _, test := range []struct {
		name     string
		reading  map[string]any
		document map[string]any
	}{
		{"both nil", nil, nil},
		{"no blocks", map[string]any{}, map[string]any{}},
		{"no nodes", map[string]any{"blocks": []any{}}, map[string]any{}},
		{"no block order", map[string]any{"blocks": []any{}}, map[string]any{"nodes": map[string]any{}}},
	} {
		if got, err := ReadTables("", test.reading, test.document); got != nil || err == nil {
			t.Errorf("%s: %#v, %v", test.name, got, err)
		}
	}
}

// TestReadTablesBogusPageNumbers: every integer page is carried through (including the extremes),
// and a page of another type is refused.
func TestReadTablesBogusPageNumbers(t *testing.T) {
	for _, page := range []int64{0, -1, math.MaxInt64, math.MinInt64} {
		reading, document, source := classicInput(map[string]any{})
		source["pages"] = []any{page}
		entries, err := ReadTables("", reading, document)
		if err != nil || len(entries) != 1 || entries[0].Page != page {
			t.Errorf("page %d: %#v, %v", page, entries, err)
		}
	}
	for _, page := range []any{float64(5.5), "5", true, nil} {
		reading, document, source := classicInput(map[string]any{})
		source["pages"] = []any{page}
		if _, err := ReadTables("", reading, document); err == nil {
			t.Errorf("accepted page %v", page)
		}
	}
}

// TestClassicGridWithoutSchemaRoot: a classic entry decoded against a root that holds no schemas
// is refused when its grid is verified, and the refusal is an error rather than a panic.
func TestClassicGridWithoutSchemaRoot(t *testing.T) {
	reading, document, _ := classicInput(map[string]any{})
	entries, err := ReadTables(t.TempDir(), reading, document)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries: %#v, %v", entries, err)
	}
	if _, err := entries[0].verifyClassic(nil); err == nil {
		t.Error("a missing schema root was accepted")
	}
}

// TestConcurrentParsingAndValidation shares read-only records among goroutines decoding fragments
// and table proofs and decoding tables from a document.
func TestConcurrentParsingAndValidation(t *testing.T) {
	root := t.TempDir()
	reading, document, _ := classicInput(map[string]any{})
	proofJSON := []byte(`{"PDFSHA256":"p","HelperSHA256":"h","Classic":[{"ID":"x","Page":4,"Rules":3,"Glyphs":2}]}`)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 20 {
				fragment, err := decodeRaceFragment(`{"page":3,"trace_sha256":"x","origin_bp":[6,7],"glyphs":1}`)
				if err != nil || fragment.Page != 3 || fragment.Rich == nil || fragment.Rich.OriginBP != [2]float64{6, 7} {
					t.Errorf("fragment = %#v, %v", fragment, err)
					return
				}
				if _, shortErr := decodeRaceFragment(`{"origin_bp":[6]}`); shortErr == nil {
					t.Error("a short origin was accepted")
					return
				}
				entries, err := ReadTables(root, reading, document)
				if err != nil || len(entries) != 1 || entries[0].ID != "t" {
					t.Errorf("entries = %#v, %v", entries, err)
					return
				}
				var proof TableProof
				if decodeErr := json.Unmarshal(proofJSON, &proof); decodeErr != nil {
					t.Errorf("proof: %v", decodeErr)
					return
				}
				if _, err := proof.Map(); err != nil {
					t.Errorf("proof map: %v", err)
					return
				}
			}
		})
	}
	wait.Wait()
}
