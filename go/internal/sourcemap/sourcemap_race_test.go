package sourcemap

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

// raceFragments and raceOrigins are one valid continuation record read by every goroutine.
func raceFragments() []Fragment {
	return []Fragment{{
		ID: "w1", Page: 1, Text: "hy-",
		Boxes:    [][4]any{{1.0, 2.0, 3.0, 4.0}},
		Baseline: [2]any{1.0, 2.0},
	}}
}

func raceOrigins() []SourceOrigin {
	return []SourceOrigin{{
		Origin:       Origin{File: "a.tex", Line: 1, Precision: "exact"},
		SourceSHA256: strings.Repeat("b", 64),
	}}
}

// TestDecodeAndValidateMalformed: malformed maps are refused with an error, and a missing origin
// chain is an empty group record rather than a panic.
func TestDecodeAndValidateMalformed(t *testing.T) {
	for _, m := range []map[string]any{
		nil,
		{},
		{"pdf_sha256": 7},
		{"pdf_sha256": "", "pages": "one"},
		{"pdf_sha256": "", "source_files": []any{}},
		{"pdf_sha256": "", "words": map[string]any{"id": "w"}},
	} {
		if decoded, err := Decode(m); err == nil || decoded != nil {
			t.Errorf("Decode(%v) = %+v, %v", m, decoded, err)
		}
	}
	if err := Validate(map[string]any{}); err == nil {
		t.Error("an empty map validated")
	}
	if err := ValidateDigestString(strings.Repeat("a", 64)); err != nil {
		t.Errorf("a digest was refused: %v", err)
	}
	for _, digest := range []string{"", strings.Repeat("A", 64), strings.Repeat("a", 63), strings.Repeat("g", 64)} {
		if err := ValidateDigestString(digest); err == nil {
			t.Errorf("digest %q validated", digest)
		}
	}
	if _, err := Record(nil, nil); err == nil {
		t.Error("an empty chain recorded a group")
	}
	if group, err := Record(raceFragments(), nil); err != nil || group.ID == "" || group.SourcePrecision != "" {
		t.Errorf("a record without origins = %+v, %v", group, err)
	}
	for name, want := range map[string]bool{"a.tex": false, "/a.tex": true, "../a.tex": true, "a/../b": true,
		"dir//a": true, "dir/": false, ".": true, "a/b.tex": false} {
		if got := UnsafeName(name); got != want {
			t.Errorf("UnsafeName(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestReadersConcurrently: decoding, validating, recording and literal lookup share only read-only
// inputs, so every goroutine sees the same answers.
func TestReadersConcurrently(t *testing.T) {
	m := map[string]any{
		"pdf_sha256":   strings.Repeat("a", 64),
		"pages":        []any{map[string]any{"number": int64(1), "width": 612.0, "height": 792.0}},
		"source_files": map[string]any{},
		"words":        []any{},
	}
	decoded, err := Decode(m)
	if err != nil || !decoded.HasPages || len(decoded.Pages) != 1 || decoded.Pages[0].Number != 1 {
		t.Fatalf("Decode = %+v, %v", decoded, err)
	}
	group, err := Record(raceFragments(), raceOrigins())
	if err != nil || group.SourcePrecision != "exact" {
		t.Fatalf("Record = %+v, %v", group, err)
	}

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				if got, err := Decode(m); err != nil || got.PDFSHA256 != decoded.PDFSHA256 || len(got.Pages) != 1 {
					errs <- errors.New("Decode changed")
					return
				}
				if got, err := Record(raceFragments(), raceOrigins()); err != nil || got.ID != group.ID ||
					got.SourcePrecision != group.SourcePrecision {
					errs <- errors.New("Record changed")
					return
				}
				if err := Validate(map[string]any{}); err == nil {
					errs <- errors.New("a malformed map validated")
					return
				}
				index := NewTextIndex("a line\nanother line\n")
				if span := index.Locate("another", 2); span == nil {
					errs <- errors.New("literal lookup failed")
					return
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
