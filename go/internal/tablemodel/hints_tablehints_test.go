package tablemodel

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func plainRows() [][]tablefixture.Cell {
	rows := [][]tablefixture.Cell{}
	for _, text := range []string{"a", "b", "c"} {
		rows = append(rows, []tablefixture.Cell{{Text: text}, {Text: "1"}, {Text: "2"}})
	}
	return rows
}

// document is two table floats, one labelled, each with a caption and a grid of plain text.
func document() map[string]any {
	nodes := map[string]any{"root": map[string]any{"id": "root", "type": "section", "children": []any{"f1", "f2"}}}
	for _, float := range []struct{ id, caption string }{{"f1", "Table 2: Results"}, {"f2", "TABLE IV Costs"}} {
		nodes[float.id] = map[string]any{"id": float.id, "type": "table_float", "children": []any{float.id + "c", float.id + "p"}}
		nodes[float.id+"c"] = map[string]any{"id": float.id + "c", "type": "float_caption", "children": []any{float.id + "cp"}}
		nodes[float.id+"cp"] = map[string]any{"id": float.id + "cp", "type": "paragraph", "children": []any{},
			"content": []any{map[string]any{"type": "text", "text": float.caption}}}
		nodes[float.id+"p"] = map[string]any{"id": float.id + "p", "type": "paragraph", "children": []any{},
			"content": []any{tablefixture.Span(float.id+"t", tablefixture.Grid(plainRows(), nil))}}
	}
	return map[string]any{"root": "root", "nodes": nodes,
		"labels": map[string]any{"tab:results": map[string]any{"target": "f1", "number": "2", "status": "verified"},
			"fig:x": map[string]any{"target": "root", "number": "1", "status": "verified"}}}
}

func grid(document map[string]any, float string) map[string]any {
	paragraph := document["nodes"].(map[string]any)[float+"p"].(map[string]any)
	return paragraph["content"].([]any)[0].(map[string]any)["grid"].(map[string]any)
}

func hints(t *testing.T, comment string) *authorhints.Hints {
	t.Helper()
	parsed, err := authorhints.Parse([]authorhints.Source{{Path: "main.tex", Text: comment}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// A hint keyed by a label or by the number a caption prints reaches the float's grid, clipped to
// the table; a key naming no table is returned and changes nothing.
func TestApplyByLabelAndNumber(t *testing.T) {
	doc := document()
	unmatched := applyHintFixture(doc, hints(t, "%% relatex tables:\n%%   tab:results = \"header_rows=1 header_columns=5\"\n"+
		"%%   IV = \"header_rows=0\"\n%%   fig:x = \"header_rows=1\"\n%%   7 = \"header_rows=1\"\n"))
	if !slices.Equal(unmatched, []string{"7", "fig:x"}) {
		t.Fatalf("unmatched %v", unmatched)
	}
	first, second := grid(doc, "f1"), grid(doc, "f2")
	if !canonjson.Equal(first[AuthorHeaderRows], []any{int64(0)}) ||
		!canonjson.Equal(first[AuthorHeaderColumns], []any{int64(0), int64(1), int64(2)}) {
		t.Fatalf("f1 grid keys %v %v", first[AuthorHeaderRows], first[AuthorHeaderColumns])
	}
	if !canonjson.Equal(second[AuthorHeaderRows], []any{}) || second[AuthorHeaderColumns] != nil {
		t.Fatalf("f2 grid keys %v %v", second[AuthorHeaderRows], second[AuthorHeaderColumns])
	}
	layout := testLayout(t, first)
	if !slices.Equal(layout.HeaderRows(), []int{0}) || layout.HeaderSource() != HeaderAuthor {
		t.Fatalf("hinted rows %v %q", layout.HeaderRows(), layout.HeaderSource())
	}
}

// The number from a caption without a label, and nothing for a caption that prints none.
func TestCaptionNumbers(t *testing.T) {
	for text, want := range map[string]string{"Table 3: x": "3", "Tab. A.1. y": "A.1", "TABLE IV Z": "IV", "Table S2 z": "S2",
		"Tabelle 4.2 x": "4.2", "Results of the run": "", "Table: none": ""} {
		nodes := map[string]any{"f": map[string]any{"type": "table_float", "children": []any{"c"}},
			"c": map[string]any{"type": "float_caption", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": text}}}}
		if got := captionNumberFixture(nodes, "f"); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestNoHints(t *testing.T) {
	doc := document()
	if unmatched := applyHintFixture(doc, nil); unmatched != nil {
		t.Fatal(unmatched)
	}
	if _, ok := grid(doc, "f1")[AuthorHeaderRows]; ok {
		t.Fatal("a grid without a hint has no author key")
	}
}
