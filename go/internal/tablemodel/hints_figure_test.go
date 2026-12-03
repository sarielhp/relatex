package tablemodel

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// figureDocument is a figure float with a picture and two tabulars (the second inside the first's
// paragraph), labelled fig:wspd, and a table float with the same caption number.
func figureDocument() map[string]any {
	doc := document()
	nodes := doc["nodes"].(map[string]any)
	nodes["root"].(map[string]any)["children"] = []any{"f1", "f2", "g1"}
	nodes["g1"] = map[string]any{"id": "g1", "type": "figure_float", "children": []any{"g1c", "g1p"}}
	nodes["g1c"] = map[string]any{"id": "g1c", "type": "float_caption", "children": []any{"g1cp"}}
	nodes["g1cp"] = map[string]any{"id": "g1cp", "type": "paragraph", "children": []any{},
		"content": []any{map[string]any{"type": "text", "text": "Figure 2: A red and a green set."}}}
	nodes["g1p"] = map[string]any{"id": "g1p", "type": "paragraph", "children": []any{}, "content": []any{
		map[string]any{"type": "image", "id": "g1i"},
		tablefixture.Span("g1t1", tablefixture.Grid(plainRows(), nil)),
		tablefixture.Span("g1t2", tablefixture.Grid(plainRows(), nil))}}
	doc["labels"].(map[string]any)["fig:wspd"] = map[string]any{"target": "g1p", "number": "2", "status": "verified"}
	return doc
}

func figureGrid(doc map[string]any, position int) map[string]any {
	paragraph := doc["nodes"].(map[string]any)["g1p"].(map[string]any)
	return paragraph["content"].([]any)[position].(map[string]any)["grid"].(map[string]any)
}

// A key with a position (label, or caption number, then #N) reaches that table of a figure float and
// only that one; a plain figure label, a position past the float's tables and a position of a float
// that does not exist name no table. A table float keeps its number: "2" is the Table.
func TestApplyReachesTablesInFigureFloats(t *testing.T) {
	doc := figureDocument()
	unmatched := applyHintFixture(doc, hints(t, "%% relatex tables:\n%%   fig:wspd#1 = \"header_rows=1\"\n%%   fig:wspd#2 = \"header_columns=1\"\n"+
		"%%   fig:wspd#3 = \"header_rows=1\"\n%%   fig:wspd = \"header_rows=1\"\n%%   fig:none#1 = \"header_rows=1\"\n%%   2 = \"header_rows=0\"\n"))
	if !slices.Equal(unmatched, []string{"fig:none#1", "fig:wspd", "fig:wspd#3"}) {
		t.Fatalf("unmatched %v", unmatched)
	}
	first, second := figureGrid(doc, 1), figureGrid(doc, 2)
	if !canonjson.Equal(first[AuthorHeaderRows], []any{int64(0)}) || first[AuthorHeaderColumns] != nil {
		t.Fatalf("first table keys %v %v", first[AuthorHeaderRows], first[AuthorHeaderColumns])
	}
	if second[AuthorHeaderRows] != nil || !canonjson.Equal(second[AuthorHeaderColumns], []any{int64(0)}) {
		t.Fatalf("second table keys %v %v", second[AuthorHeaderRows], second[AuthorHeaderColumns])
	}
	if layout := testLayout(t, first); layout.HeaderSource() != HeaderAuthor {
		t.Fatalf("hinted source %q", layout.HeaderSource())
	}
	// "2" is the table float's own number (Table 2): the figure's number needs a position.
	if !canonjson.Equal(grid(doc, "f1")[AuthorHeaderRows], []any{}) {
		t.Fatalf("table float keys %v", grid(doc, "f1")[AuthorHeaderRows])
	}
}

// The figure's caption number with a position names its table, a key naming a table float takes a
// position too, and the key splits at the last #.
func TestFigureNumberAndPositionKeys(t *testing.T) {
	doc := figureDocument()
	nodes := doc["nodes"].(map[string]any)
	nodes["g1"].(map[string]any)["children"] = []any{"g1c", "g1p"}
	labels := doc["labels"].(map[string]any)
	delete(labels, "tab:results")
	labels["fig:wspd"] = map[string]any{"target": "g1p", "number": "7", "status": "verified"}
	nodes["g1cp"].(map[string]any)["content"] = []any{map[string]any{"type": "text", "text": "Figure 7: A red and a green set."}}
	if unmatched := applyHintFixture(doc, hints(t, "%% relatex tables:\n%%   7#2 = \"header_rows=1\"\n%%   IV#1 = \"header_columns=1\"\n")); len(unmatched) != 0 {
		t.Fatalf("unmatched %v", unmatched)
	}
	if !canonjson.Equal(figureGrid(doc, 2)[AuthorHeaderRows], []any{int64(0)}) || figureGrid(doc, 1)[AuthorHeaderRows] != nil {
		t.Fatalf("figure keys %v %v", figureGrid(doc, 1)[AuthorHeaderRows], figureGrid(doc, 2)[AuthorHeaderRows])
	}
	if !canonjson.Equal(grid(doc, "f2")[AuthorHeaderColumns], []any{int64(0)}) {
		t.Fatalf("table float keys %v", grid(doc, "f2")[AuthorHeaderColumns])
	}
	for key, want := range map[string]int{"a#1": 1, "a": 0, "a#0": 0, "a#x": 0, "a#2#3": 3} {
		if base, at := Position(key); at != want || (want > 0 && base != key[:len(key)-2]) {
			t.Errorf("%q: %q %d", key, base, at)
		}
	}
}
