package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func bibNode(id string, entry int64, text string) *paperdoc.Node {
	e := entry
	return &paperdoc.Node{
		ID:      id,
		Type:    "paragraph",
		Content: []*paperdoc.Span{{Type: "text", Text: &text, BibliographyEntry: &e}},
	}
}

func TestListHangMilliEm(t *testing.T) {
	lines := map[string][]hangLine{
		// Two normal hanging entries (~1.09em with slight optical protrusion on line 3).
		"e1": {
			{page: 1, left: 72, right: 520, y: 100, em: 10},
			{page: 1, left: 82.9, right: 520, y: 112, em: 10},
			{page: 1, left: 82.3, right: 300, y: 124, em: 10},
		},
		"e2": {
			{page: 1, left: 72, right: 520, y: 140, em: 10},
			{page: 1, left: 82.9, right: 410, y: 152, em: 10},
		},
		// One-line entry: should inherit the list's hang.
		"e3": {
			{page: 1, left: 72, right: 260, y: 168, em: 10},
		},
		// Entry broken over two pages: must not confuse the list.
		"e4": {
			{page: 1, left: 72, right: 520, y: 700, em: 10},
			{page: 2, left: 82.9, right: 350, y: 80, em: 10},
		},
		// Entry broken over two columns on the same page: must not confuse the list.
		"e5": {
			{page: 2, left: 72, right: 290, y: 700, em: 10},
			{page: 2, left: 320, right: 520, y: 80, em: 10},
		},
	}
	if got := listHangMilliEm([]string{"e1", "e2", "e3", "e4", "e5"}, lines, nil); got != 1075 {
		t.Fatalf("listHangMilliEm = %d, want 1075", got)
	}
}

func TestListHangMilliEmFlushAndIndented(t *testing.T) {
	cols := []reading.Extent{{Left: 72, Right: 520}}
	flush := map[string][]hangLine{
		"a": {{page: 1, left: 72, right: 520, y: 100, em: 10}, {page: 1, left: 72, right: 400, y: 112, em: 10}},
		"b": {{page: 1, left: 72, right: 520, y: 130, em: 10}, {page: 1, left: 72, right: 400, y: 142, em: 10}},
	}
	if got := listHangMilliEm([]string{"a", "b"}, flush, cols); got != 0 {
		t.Fatalf("flush list got %d, want 0", got)
	}
	indented := map[string][]hangLine{
		"a": {{page: 1, left: 86, right: 520, y: 100, em: 10}, {page: 1, left: 72, right: 400, y: 112, em: 10}},
		"b": {{page: 1, left: 86, right: 520, y: 130, em: 10}, {page: 1, left: 72, right: 400, y: 142, em: 10}},
	}
	if got := listHangMilliEm([]string{"a", "b"}, indented, cols); got != 0 {
		t.Fatalf("first-line indented list got %d, want 0", got)
	}
}

func TestListHangMilliEmCapAndColumnBreak(t *testing.T) {
	cols := []reading.Extent{{Left: 72, Right: 290}, {Left: 310, Right: 520}}
	wide := map[string][]hangLine{
		"a": {{page: 1, left: 72, right: 520, y: 100, em: 10}, {page: 1, left: 104, right: 400, y: 112, em: 10}},
		"b": {{page: 1, left: 72, right: 520, y: 130, em: 10}, {page: 1, left: 104, right: 400, y: 142, em: 10}},
	}
	if got := listHangMilliEm([]string{"a", "b"}, wide, nil); got != hangMaxMilliEm {
		t.Fatalf("wide hang got %d, want cap %d", got, hangMaxMilliEm)
	}
	// Column 2 starting lower than column 1 ended: must be ignored, not vote against hanging.
	lowerCol2 := map[string][]hangLine{
		"a": {{page: 1, left: 72, right: 290, y: 100, em: 10}, {page: 1, left: 82, right: 290, y: 112, em: 10}},
		"b": {{page: 1, left: 72, right: 290, y: 200, em: 10}, {page: 1, left: 310, right: 520, y: 250, em: 10}},
	}
	if got := listHangMilliEm([]string{"a", "b"}, lowerCol2, cols); got != 1000 {
		t.Fatalf("lower col2 break got %d, want 1000", got)
	}
}

func TestUnlabelledBibRunsSkipsLabelled(t *testing.T) {
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"sec1": {ID: "sec1", Type: "section", Children: []string{"h1", "a1", "a2", "a3"}},
		"h1":   {ID: "h1", Type: "heading"},
		"a1":   bibNode("a1", 1, "Author A. 2018. Title."),
		"a2":   bibNode("a2", 2, "Author B. 2019. Title."),
		"a3":   bibNode("a3", 3, "Author C. 2020. Title."),
		"sec2": {ID: "sec2", Type: "section", Children: []string{"b1", "b2"}},
		"b1":   bibNode("b1", 1, "[1] Author A. 2018. Title."),
		"b2":   bibNode("b2", 2, "[2] Author B. 2019. Title."),
		"sec3": {ID: "sec3", Type: "section", Children: []string{"c1", "c2"}},
		"c1":   bibNode("c1", 1, "1. Author A. 2018. Title."),
		"c2":   bibNode("c2", 2, "2. Author B. 2019. Title."),
		"sec4": {ID: "sec4", Type: "section", Children: []string{"d1", "d2"}},
		"d1":   bibNode("d1", 1, "[ABC+20] Author A. 2020. Title."),
		"d2":   bibNode("d2", 2, "[DEF+21] Author B. 2021. Title."),
	}}
	runs := unlabelledBibRuns(doc)
	if len(runs) != 1 || len(runs[0].entries) != 3 {
		t.Fatalf("unlabelledBibRuns = %+v, want 1 run of 3 entries", runs)
	}
}
