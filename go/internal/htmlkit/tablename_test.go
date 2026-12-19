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
