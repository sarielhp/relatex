package pagesetup

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The numbers of a book count from the heading that opens page 1, wherever Typst sets it: LaTeX's front matter had 13 pages and
// Typst's has ten (books/0003).
func TestNumbersCountFromTheMainMatter(t *testing.T) {
	part := "part"
	document := &paperdoc.Document{MainBlockOrder: []string{"preface", "part", "text"}, Nodes: map[string]*paperdoc.Node{
		"preface": {Type: "paragraph"}, "part": {Type: "heading", Semantics: &paperdoc.Semantics{Counter: &part}}, "text": {Type: "paragraph"}}}
	const counted = "(query(<ltd-main>).map(m => 1 - m.location().page()) + (-13,)).first()"
	for name, test := range map[string]struct {
		pages  map[string][]int
		offset int
		want   string
	}{
		"a heading opens page 1":   {map[string][]int{"preface": {12, 13}, "part": {14}, "text": {15}}, -13, counted},
		"a paragraph opens page 1": {map[string][]int{"preface": {12, 13}, "text": {14}, "part": {15}}, -13, "(-13)"},
		"no page before":           {map[string][]int{"part": {1}}, 0, "(0)"},
		"a volume from page 215":   {map[string][]int{"part": {1}}, 214, "(214)"},
	} {
		setup := PageSetup{FolioOffset: test.offset, footerExpr: "here().page() + " + fixedShift(test.offset) + "; if n > 0"}
		if name == "a paragraph opens page 1" {
			document.MainBlockOrder = []string{"preface", "text", "part"}
		} else {
			document.MainBlockOrder = []string{"preface", "part", "text"}
		}
		countFromMain(&setup, document, NewPrintedPages(test.pages))
		if got := setup.FolioShift(); got != test.want {
			t.Errorf("%s: shift %s, want %s", name, got, test.want)
		}
		if want := "here().page() + " + test.want + "; if n > 0"; setup.footerExpr != want {
			t.Errorf("%s: footer %s, want %s", name, setup.footerExpr, want)
		}
	}
}
