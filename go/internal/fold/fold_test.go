package fold

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

type vector struct {
	In          string `json:"in"`
	Out         string `json:"out"`
	Replacement string `json:"replacement"`
}

type entry struct {
	Languages []string `json:"languages"`
	Vectors   []vector `json:"vectors"`
}

// folds maps a vector file entry to the function it tests.
var folds = map[string]func(vector) string{
	"asterisk":               func(v vector) string { return Asterisk(v.In) },
	"minus":                  func(v vector) string { return Minus(v.In) },
	"hyphen_variants":        func(v vector) string { return HyphenVariants(v.In) },
	"plain_tag":              func(v vector) string { return PlainTag(v.In) },
	"printed_text":           func(v vector) string { return PrintedText(v.In) },
	"trim_line_break_hyphen": func(v vector) string { return TrimLineBreakHyphen(v.In) },
	"squeeze_space":          func(v vector) string { return SqueezeSpace(v.In, v.Replacement) },
	"squeeze_ascii_space":    func(v vector) string { return SqueezeASCIISpace(v.In, v.Replacement) },
}

// TestConformanceVectors runs profiles/normalisation-vectors.json, which the Ruby checker runs too
// (test/fold_test.rb).
func TestConformanceVectors(t *testing.T) {
	data, err := os.ReadFile("../../../profiles/normalisation-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Folds map[string]entry `json:"folds"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for name, fold := range file.Folds {
		if !slices.Contains(fold.Languages, "go") {
			continue
		}
		run, ok := folds[name]
		if !ok {
			t.Errorf("fold %q has no Go function", name)
			continue
		}
		for _, v := range fold.Vectors {
			if got := run(v); got != v.Out {
				t.Errorf("%s(%q) = %q, want %q", name, v.In, got, v.Out)
			}
		}
	}
	for name := range folds {
		if _, ok := file.Folds[name]; !ok {
			t.Errorf("Go fold %q has no vectors", name)
		}
	}
}

func TestLineBreakHyphensAgree(t *testing.T) {
	for _, hyphen := range LineBreakHyphens() {
		runes := []rune(hyphen)
		if len(runes) != 1 || !IsLineBreakHyphen(runes[0]) {
			t.Errorf("%q is listed but not a line-break hyphen", hyphen)
		}
	}
}

// A caller changing the returned set must not corrupt the one later calls read.
func TestLineBreakHyphensReturnsACopy(t *testing.T) {
	first := LineBreakHyphens()
	if len(first) == 0 {
		t.Fatal("no line-break hyphens")
	}
	first[0] = "corrupted"
	if second := LineBreakHyphens(); second[0] != "-" {
		t.Fatalf("cached first hyphen = %q, want %q", second[0], "-")
	}
}
