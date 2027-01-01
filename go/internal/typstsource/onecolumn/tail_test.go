package onecolumn

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// tailCtx is a paper of three sections with a paragraph each, printed on the pages given, whose columns change to one
// (or to two) on page 3; the last section holds a float too, printed on page 2.
func tailCtx(first, second, third []int, twoColumn bool) *core.Ctx {
	page := int64(3)
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"s1", "s2", "s3"}},
		"f":    {ID: "f", Type: "table_float"}, "d": {ID: "d", Type: "display_math"},
	}
	parents := map[string]string{"f": "s3", "c": "f", "d": "p3"}
	for _, number := range []string{"1", "2", "3"} {
		nodes["s"+number] = &paperdoc.Node{ID: "s" + number, Type: "section", Children: []string{"p" + number}}
		nodes["p"+number] = &paperdoc.Node{ID: "p" + number, Type: "paragraph"}
		parents["s"+number], parents["p"+number] = "root", "s"+number
	}
	nodes["c"] = &paperdoc.Node{ID: "c", Type: "caption"}
	geometry := &paperdoc.PageGeometry{Deltas: []paperdoc.PageGeometryDelta{{Page: &page, TwoColumn: &twoColumn}}}
	document := &paperdoc.Document{Root: "root", Nodes: nodes, PageGeometry: geometry}
	ctx := core.New(core.DocFacts{Document: document, Nodes: nodes}, nil)
	ctx.Parents = core.NewParents(parents)
	ctx.Page = twoColumns()
	ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"p1": first, "p2": second, "p3": third, "c": {2}})
	return ctx
}

func TestFindTail(t *testing.T) {
	for _, trial := range []struct {
		name                 string
		first, second, third []int
		twoColumn            bool
		want                 string
	}{
		{"the last section", []int{1}, []int{1, 2}, []int{3, 4}, false, "s3"},
		{"two sections", []int{1, 2}, []int{3}, []int{3, 4}, false, "s2"},
		{"a section on both sides of the change", []int{1}, []int{2, 3}, []int{4}, false, ""},
		{"floats alone after the change", []int{1}, []int{2}, nil, false, ""},
		{"a change to two columns", []int{1}, []int{1, 2}, []int{3, 4}, true, ""},
	} {
		tail := FindTail(tailCtx(trial.first, trial.second, trial.third, trial.twoColumn))
		if tail.First != trial.want || (trial.want != "" && tail.Page != 3) {
			t.Errorf("%s: tail = %+v, want %q", trial.name, tail, trial.want)
		}
	}
	ctx := tailCtx([]int{1}, []int{2}, []int{3}, false)
	ctx.Page.Columns = 1
	if tail := FindTail(ctx); tail.First != "" {
		t.Errorf("a paper of one column has the tail %+v", tail)
	}
}

// A last part of tables alone is no tail: each such table has a page of one column of its own. Text after the table makes it one.
func TestTablesAloneAreNoTail(t *testing.T) {
	ctx := tailCtx([]int{1}, []int{2}, []int{3}, false)
	table := &paperdoc.Node{ID: "t", Type: "paragraph", Content: []*paperdoc.Span{{Type: "table_grid"}}}
	ctx.Doc.Nodes["t"] = table
	ctx.Doc.Nodes["root"].Children = []string{"s1", "s2", "t"}
	ctx.Parents = core.NewParents(map[string]string{"s1": "root", "s2": "root", "t": "root", "p1": "s1", "p2": "s2"})
	ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"p1": {1}, "p2": {2}, "t": {3, 4}})
	if tail := FindTail(ctx); tail.First != "" {
		t.Errorf("a table alone is the tail %+v", tail)
	}
	table.Content = append(table.Content, &paperdoc.Span{Type: "text"})
	if tail := FindTail(ctx); tail.First != "t" {
		t.Errorf("a table with text has the tail %+v", tail)
	}
}

// A display of the part in one column asks for no single column of the whole paper.
func TestDisplaysOfTheTailDoNotCount(t *testing.T) {
	ctx := tailCtx([]int{1}, []int{1, 2}, []int{3, 4}, false)
	formula := "m"
	ctx.Doc.Nodes["d"].Content = []*paperdoc.Span{{Type: "math", Node: &formula}}
	ctx.Page.Printed = ctx.Page.Printed.WithGlyphs(map[string][]pagesetup.Glyph{"m": line(3, 60, 540)})
	if _, narrowed := Choose(ctx); !narrowed {
		t.Error("the display does not count without the tail")
	}
	ctx.Page.Tail = FindTail(ctx)
	if _, narrowed := Choose(ctx); narrowed {
		t.Error("the display counts in the tail")
	}
	if page := ctx.Page.InOneColumn(); page.Columns != 1 || page.Left != 50 || page.Right != 50 || page.Tail.First != "" {
		t.Errorf("the tail's page = %+v", page)
	}
}
