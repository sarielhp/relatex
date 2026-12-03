package reading

import "testing"

// A superscript citation set in math (cite.sty [superscript], naturep, spie) prints its brackets,
// commas and dashes in the call but outside the link of its numbers: the formula is one citation
// print, linked by its first number (arXiv 2105.07284, 2307.14907, 2012.06007). A node of another call,
// or one with a link of its own, still prints in the formula unlinked.
func TestSameCitationPrint(t *testing.T) {
	first := Citation{Citation: int64(1), HasCitation: true, CitationLink: int64(1), HasCitationLink: true}
	cases := []struct {
		name string
		node Citation
		want bool
	}{
		{"same link", Citation{Citation: int64(1), HasCitation: true, CitationLink: int64(1), HasCitationLink: true}, true},
		{"no link of its own", Citation{Citation: int64(1), HasCitation: true}, true},
		{"another link", Citation{Citation: int64(1), HasCitation: true, CitationLink: int64(2), HasCitationLink: true}, false},
		{"another call", Citation{Citation: int64(2), HasCitation: true}, false},
		{"outside every call", Citation{}, false},
		{"a bibliography entry", Citation{Citation: int64(1), HasCitation: true, BibliographyEntry: int64(4), HasBibEntry: true}, false},
	}
	for _, c := range cases {
		if got := sameCitationPrint(first, c.node); got != c.want {
			t.Errorf("%s: sameCitationPrint = %v, want %v", c.name, got, c.want)
		}
	}
	if sameCitationPrint(Citation{Citation: int64(1), HasCitation: true}, first) {
		t.Errorf("a formula opened by an unlinked node of a call must keep the unlinked diagnostic")
	}
}
