package htmlkit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestExplicitTableCaptionNodeAndPlainText(t *testing.T) {
	mathID := "m1"
	textA, textB := "Results for ", "."
	nodes := map[string]*paperdoc.Node{
		"f":   {ID: "f", Type: "table_float", Children: []string{"cap", "p"}},
		"cap": {ID: "cap", Type: "float_caption", Children: []string{"cp"}},
		"cp": {ID: "cp", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: &textA},
			{Type: "math", Node: &mathID},
			{Type: "text", Text: &textB},
		}},
		"m1": {ID: "m1", Type: "math", MathML: new("<math><mi>n</mi></math>")},
		"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "table_grid", ID: new("t1"), Grid: &paperdoc.Grid{
				RowCount: new(int64(2)), ColumnCount: new(int64(2)),
			}},
		}},
	}
	if _, _, named := TableNameNode("../../..", nodes["f"], nodes); named {
		t.Fatal("TableNameNode should decline captions with math")
	}
	table, capID, ok := ExplicitTableCaptionNode("../../..", nodes["f"], nodes)
	if !ok || table != "t1" || capID != "cap" {
		t.Fatalf("got (%q, %q, %v), want (t1, cap, true)", table, capID, ok)
	}
	got := CaptionPlainText(nodes[capID], nodes, func(*paperdoc.Node) string { return "n" })
	if got != "Results for n." {
		t.Fatalf("CaptionPlainText = %q, want %q", got, "Results for n.")
	}
}

func TestCaptionSeparatesParagraphsAndNamesMeaningfulPictures(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"a": {Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: new("See Fig. ")}, {Type: "reference", Text: new("3")},
			{Type: "text", Text: new("a.")},
		}},
		"b": {Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "image", Alt: new("Up arrow"), LongDescription: new("Private details")},
			{Type: "image", Alt: new("Ornament"), Decorative: new(true)},
			{Type: "image"}, {Type: "text", Text: new(" means ")},
			{Type: "math", Node: new("m")},
		}},
	}
	caption := &paperdoc.Node{Type: "float_caption", Children: []string{"a", "b"}}
	got := CaptionPlainText(caption, nodes, func(*paperdoc.Node) string { return "x" })
	if got != "See Fig. 3a. Up arrow means x" {
		t.Errorf("table name %q", got)
	}
}

// Of two captions in one float the table has the one of its own part; it has none where the captions do not say whose they are.
func TestTableHasTheCaptionOfItsPart(t *testing.T) {
	word := "Patients"
	nodes := map[string]*paperdoc.Node{
		"c1": {ID: "c1", Type: "float_caption", Content: []*paperdoc.Span{{Type: "text", Text: &word}}},
		"c2": {ID: "c2", Type: "float_caption", Content: []*paperdoc.Span{{Type: "text", Text: &word}}},
		"w":  {ID: "w", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &word}}},
		"t": {ID: "t", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "table_grid", ID: new("t1"), Grid: &paperdoc.Grid{RowCount: new(int64(2)), ColumnCount: new(int64(2))}},
		}},
		"n": {ID: "n", Type: "table_float", Children: []string{"t"}},
	}
	for name, test := range map[string]struct {
		children []string
		want     string
	}{
		"captions above": {[]string{"c1", "w", "c2", "t"}, "c2"},
		"captions below": {[]string{"w", "c1", "t", "c2"}, "c2"},
		"first part":     {[]string{"c1", "t", "c2", "w"}, "c1"},
		"one caption":    {[]string{"w", "c1", "t"}, "c1"},
		"side by side":   {[]string{"c1", "c2", "t"}, "c2"},
		"both ends":      {[]string{"c1", "t", "w", "c2"}, "c1"},
		"irregular":      {[]string{"c1", "w", "t", "c2"}, ""},
		"nested float":   {[]string{"c1", "n", "c2", "t"}, "c2"},
	} {
		if got := captionOfTable(&paperdoc.Node{Type: "table_float", Children: test.children}, nodes); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
