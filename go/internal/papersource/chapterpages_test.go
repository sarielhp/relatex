package papersource

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestChapterPagesAreThoseOfThePartAndChapterHeadings(t *testing.T) {
	readingView := ReadingView{Blocks: []ReadingBlockView{
		{ID: "b1", Pages: []int64{1}}, {ID: "b2", Pages: []int64{4, 5}},
		{ID: "b3", Pages: []int64{9}}, {ID: "b4", Pages: []int64{}}, {ID: "b5", Pages: []int64{12}},
	}}
	heading := func(key, counter string) *paperdoc.Node {
		c := counter
		return &paperdoc.Node{Type: "heading", Semantics: &paperdoc.Semantics{Counter: &c},
			Provenance: paperdoc.Provenance{InspectionKey: key}}
	}
	document := &paperdoc.Document{
		MainBlockOrder: []string{"n1", "n2", "n3", "n4", "n5"},
		Nodes: map[string]*paperdoc.Node{
			"n1": {Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b1"}},
			"n2": heading("b2", "part"), "n3": heading("b3", "section"),
			"n4": heading("b4", "chapter"), "n5": heading("b5", "chapter"),
		},
	}
	source := &Source{blockPages: firstPages(readingView)}
	got := encodeChapterPages(source.ChapterPages(paperdoc.FromMap(document.Map())))
	want := map[string]any{"schema_version": ChapterPagesVersion, "headings": []any{
		map[string]any{"node": "n2", "counter": "part", "page": int64(4)}, map[string]any{"node": "n5", "counter": "chapter", "page": int64(12)}}}
	if !canonjson.Equal(got, want) {
		t.Fatalf("chapter pages %v, want %v", got, want)
	}
}
