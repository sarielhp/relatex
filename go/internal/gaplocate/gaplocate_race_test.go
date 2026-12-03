package gaplocate

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

// raceDocument is one float with a caption, two nested tables and a label in the float.
func raceDocument() *Document {
	return &Document{
		Nodes: map[string]*Node{
			"doc":          {Type: "document", Children: []string{"float"}},
			"float":        {Type: "table_float", Children: []string{"caption", "body"}},
			"caption":      {Type: "float_caption", Children: []string{"caption-text"}},
			"caption-text": {Type: "paragraph", Content: []Span{{Type: "text", Text: "Table 3.2: Results of the trial"}}},
			"body": {Type: "paragraph", Content: []Span{
				{Type: "table_grid", ID: "outer", Cells: [][]Span{{{Type: "table_grid", ID: "inner"}}}},
			}},
		},
		Labels: map[string]string{"tab:one": "body"},
	}
}

func raceWords() []Word {
	return []Word{
		{Text: "Results", File: "paper.tex", Line: 42},
		{Text: "of", File: "paper.tex", Line: 42},
		{Text: "the", File: "paper.tex", Line: 42},
		{Text: "trial", File: "paper.tex", Line: 42},
	}
}

// TestConcurrentLocate reads one shared document from many locators at once: each goroutine builds
// its own Locator (its word index is lazy) and places the tables, caption and words.
func TestConcurrentLocate(t *testing.T) {
	document, words := raceDocument(), raceWords()
	if place := NewTyped(document, words).Table("outer"); place.Index != 1 || place.Of != 2 || place.File != "paper.tex" {
		t.Fatalf("outer table place %+v", place)
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 25 {
				locator := NewTyped(document, words)
				outer, inner := locator.Table("outer"), locator.Table("inner")
				if outer.Float != "table_float" || outer.Index != 1 || outer.Of != 2 || outer.File != "paper.tex" || outer.Line != 42 {
					t.Errorf("outer = %+v", outer)
					return
				}
				if inner.Index != 2 || inner.Of != 2 || inner.File != "paper.tex" {
					t.Errorf("inner = %+v", inner)
					return
				}
				caption := locator.Caption("caption")
				if caption.Number != "3.2" || caption.File != "paper.tex" || !strings.Contains(caption.Caption, "Results") {
					t.Errorf("caption = %+v", caption)
					return
				}
				if file, line := locator.Lookup("Results of the trial"); file != "paper.tex" || line != 42 {
					t.Errorf("lookup = %q, %d", file, line)
					return
				}
				keys := locator.FloatKeys("float")
				if !slices.Contains(keys, "tab:one") || !slices.Contains(keys, "3.2") {
					t.Errorf("keys = %v", keys)
					return
				}
				if locator.GridValue("outer") != nil || locator.FloatOf("body") != "float" {
					t.Errorf("grid value or float of body is wrong")
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestLocateMalformedInputs: nil documents, wrong JSON types and a child cycle place nothing and
// do not hang or panic.
func TestLocateMalformedInputs(t *testing.T) {
	empty := NewTyped(nil, nil)
	if place := empty.Table("missing"); place != (Place{}) {
		t.Errorf("Table = %+v, want a zero place", place)
	}
	if place := empty.Caption("missing"); place != (Place{}) {
		t.Errorf("Caption = %+v, want a zero place", place)
	}
	if file, line := empty.Lookup("two words"); file != "" || line != 0 {
		t.Errorf("Lookup = %q, %d, want nothing", file, line)
	}
	if empty.FloatOf("x") != "" || len(empty.FloatTables("x")) != 0 || len(empty.FloatKeys("x")) != 0 || empty.Grid("x") != nil {
		t.Error("an empty locator found a float, its tables, keys or grid")
	}
	malformed := New(map[string]any{"nodes": "not a map", "labels": int64(3)},
		map[string]any{"words": true})
	if place := malformed.Table("x"); place != (Place{}) {
		t.Errorf("malformed document Table = %+v", place)
	}
	cyclic := NewTyped(&Document{Nodes: map[string]*Node{
		"a": nil,
		"b": {Type: "paragraph", Children: []string{"c"}},
		"c": {Type: "paragraph", Children: []string{"b"}},
	}}, []Word{{Text: "aa"}})
	if cyclic.FloatOf("c") != "" {
		t.Error("a child cycle found a float")
	}
	if file, line := cyclic.Lookup("aa aa"); file != "" || line != 0 {
		t.Errorf("Lookup over a word without a source = %q, %d", file, line)
	}
}
