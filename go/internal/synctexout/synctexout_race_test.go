package synctexout

import (
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/sourcemap"
)

// raceSynctex is the smallest complete SyncTeX stream: a version, one Input record, content, a
// count and a postamble.
const raceSynctex = "SyncTeX Version:1\nInput:1:main.tex\nContent:\nCount:1\nPostamble:\n"

// raceMalformedSynctex are the empty, truncated and hostile streams the concurrent encoders
// refuse: a wrong version, missing sections, bad and overflowing tags and anchors, and NUL.
var raceMalformedSynctex = map[string]string{
	"empty":           "",
	"version only":    "SyncTeX Version:1\n",
	"incomplete":      "SyncTeX Version:1\nInput:1:a.tex\nContent:\n",
	"bad input tag":   "SyncTeX Version:1\nInput:notanumber:a.tex\nContent:\nCount:1\nPostamble:\n",
	"conflicting tag": "SyncTeX Version:1\nInput:1:a.tex\nInput:1:b.tex\nContent:\nCount:1\nPostamble:\n",
	"bad anchor":      "SyncTeX Version:1\nContent:\n!7\nCount:1\nPostamble:\n",
	"overflow anchor": "SyncTeX Version:1\nContent:\n!9223372036854775808\nCount:1\nPostamble:\n",
	"nul input":       "SyncTeX Version:1\nInput:1:a\x00b\nContent:\nCount:1\nPostamble:\n",
}

// TestNewSynctexFileMalformedAndEmpty: malformed, empty and extreme-anchor streams are refused
// with a failure, while the minimal valid stream keeps its one source record.
func TestNewSynctexFileMalformedAndEmpty(t *testing.T) {
	for name, data := range raceMalformedSynctex {
		if message := corpusAttempt(func() { NewSynctexFile([]byte(data)) }); message == "" {
			t.Errorf("%s: accepted a malformed stream", name)
		}
	}
	file := NewSynctexFile([]byte(raceSynctex))
	if len(file.inputs) != 1 || file.inputs[1] != "main.tex" {
		t.Fatalf("inputs = %v", file.inputs)
	}
}

// TestWordRecordsExtremeAndMissingFields: a box is four finite ordered numbers; extreme finite
// coordinates pass through, and a missing baseline or source catalog is a failure, not a panic.
func TestWordRecordsExtremeAndMissingFields(t *testing.T) {
	for _, test := range []struct {
		name   string
		bounds []float64
	}{
		{"empty", nil},
		{"short", []float64{1, 2, 3}},
		{"infinite", []float64{math.Inf(1), 0, 1, 1}},
		{"nan", []float64{math.NaN(), 0, 1, 1}},
		{"reversed x", []float64{3, 0, 1, 1}},
		{"reversed y", []float64{0, 3, 1, 1}},
	} {
		if message, _ := failure(func() { orderedBox(test.bounds) }); message == "" {
			t.Errorf("%s: accepted %v", test.name, test.bounds)
		}
	}
	if x0, y0, x1, y1 := orderedBox([]float64{-1e300, -1e300, 1e300, 1e300}); x0 != -1e300 || y0 != -1e300 || x1 != 1e300 || y1 != 1e300 {
		t.Errorf("extreme box = %v %v %v %v", x0, y0, x1, y1)
	}
	if message, lookup := failure(func() { clamp(nil, 0, 1) }); message != `key not found: "baseline"` || !lookup {
		t.Errorf("missing baseline: %q %v", message, lookup)
	}
	if message, _ := failure(func() { clamp([]float64{}, 0, 1) }); message != "comparison failed" {
		t.Errorf("empty baseline: %q", message)
	}
	if got := clamp([]float64{math.Inf(1)}, 0, 1); got != 1 {
		t.Errorf("infinite baseline clamped to %v", got)
	}
	if coordinate(0) != 0 || coordinate(1) != 65782 {
		t.Errorf("coordinate = %d, %d", coordinate(0), coordinate(1))
	}
}

// raceWordMap is one word on a page with extreme page and box numbers, encoded by every goroutine.
func raceWordMap() *sourcemap.Map {
	return &sourcemap.Map{
		PDFSHA256: testDigest, HasPages: true,
		Pages:       []sourcemap.Page{{Number: math.MaxInt64, Width: 1e300, Height: -1e300}},
		SourceFiles: map[string]string{"main.tex": testDigest},
		Words: []sourcemap.Word{{
			ID: "w", Page: math.MaxInt64, Text: "w",
			Boxes:    [][]float64{{-1e300, -1e300, 1e300, 1e300}},
			Baseline: []float64{0, -1e300},
			Origins:  []sourcemap.Origin{{File: "main.tex", Line: math.MaxInt64, Precision: "line"}},
		}},
	}
}

// TestWordEncodingExtremeRecords encodes extreme page and word coordinates without a panic and
// keeps the page number.
func TestWordEncodingExtremeRecords(t *testing.T) {
	text := string(joinLines(newWordSynctex(nil, raceWordMap()).generate()))
	if !strings.Contains(text, "{9223372036854775807\n") {
		t.Fatalf("extreme page record missing:\n%s", text)
	}
	if !strings.Contains(text, "(1,9223372036854775807:") {
		t.Fatalf("extreme source link missing:\n%s", text)
	}
}

// TestWordRecordsMissingBaselineAndCatalog: a word without a baseline asks for it, and a word
// whose only source is unknown leaves no catalog to name.
func TestWordRecordsMissingBaselineAndCatalog(t *testing.T) {
	baseless := &sourcemap.Map{PDFSHA256: testDigest, HasPages: true,
		Pages:       []sourcemap.Page{{Number: 1}},
		SourceFiles: map[string]string{"main.tex": testDigest},
		Words: []sourcemap.Word{{ID: "w", Page: 1, Text: "w", Boxes: [][]float64{{0, 0, 1, 1}},
			Origins: []sourcemap.Origin{{File: "main.tex", Line: 1, Precision: "line"}}}}}
	if message, lookup := failure(func() { newWordSynctex(nil, baseless).generate() }); message != `key not found: "baseline"` || !lookup {
		t.Errorf("missing baseline: %q %v", message, lookup)
	}
	unknown := &sourcemap.Map{PDFSHA256: testDigest, HasPages: true,
		Pages:       []sourcemap.Page{{Number: 1}},
		SourceFiles: map[string]string{"main.tex": testDigest},
		Words: []sourcemap.Word{{ID: "w", Page: 1, Text: "w", Boxes: [][]float64{{0, 0, 1, 1}},
			Baseline: []float64{0, 0}, Origins: []sourcemap.Origin{{File: "other.tex", Line: 1, Precision: "line"}}}}}
	if message, _ := failure(func() { newWordSynctex(nil, unknown).generate() }); message != "Word SyncTeX has no source file catalog" {
		t.Errorf("unknown source: %q", message)
	}
}

// TestConcurrentSynctexEncoding parses, retargets, normalizes and word-encodes from many
// goroutines over shared read-only streams and maps; every goroutine must see the same result.
func TestConcurrentSynctexEncoding(t *testing.T) {
	wordMap := &sourcemap.Map{PDFSHA256: testDigest, HasPages: true,
		Pages:       []sourcemap.Page{{Number: 1, Width: 612, Height: 792}},
		SourceFiles: map[string]string{"main.tex": testDigest},
		Words: []sourcemap.Word{{ID: "w1", Page: 1, Text: "Word",
			Boxes:    [][]float64{{10, 20, 30, 32}},
			Baseline: []float64{10, 30},
			Origins:  []sourcemap.Origin{{File: "main.tex", Line: 3, Precision: "line"}}}}}
	wordBaseline := hexSum(joinLines(newWordSynctex(nil, wordMap).generate()))
	pdfA := []byte("%PDF-1.7\n/ID [<AABB> <CCDD>]\ntrailer\n")
	pdfB := []byte("%PDF-1.7\n/ID [<1111> <2222>]\ntrailer\n")
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 20 {
				file := NewSynctexFile([]byte(raceSynctex))
				if string(joinLines(file)) != raceSynctex || len(file.inputs) != 1 {
					t.Error("parsing changed")
					return
				}
				portable := file.Retarget(func(int64, string) string { return "sources/main.tex" })
				if !strings.Contains(string(joinLines(portable)), "Input:1:sources/main.tex\n") {
					t.Error("retargeting changed")
					return
				}
				if !Same(pdfA, pdfB) || len(Normalized(pdfA)) != len(pdfA) {
					t.Error("normalization changed")
					return
				}
				if got := hexSum(joinLines(newWordSynctex(nil, wordMap).generate())); got != wordBaseline {
					t.Error("word encoding changed")
					return
				}
				if message := corpusAttempt(func() { NewSynctexFile([]byte(raceMalformedSynctex["bad anchor"])) }); message == "" {
					t.Error("a malformed stream was accepted")
					return
				}
			}
		})
	}
	wait.Wait()
}
