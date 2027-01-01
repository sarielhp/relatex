package pdftag

import (
	"fmt"
	"slices"
	"testing"
)

// A Link that holds marked content is ordered by its own MCRs, not by element.first: that is a
// layout paint index, while an MCR's first is a content ordinal, and the layout skips or adds
// paints (a figure's text, form XObjects, fill and stroke) so the two numberings differ.
func TestLinkHoldingTextSortsByItsMarkedContent(t *testing.T) {
	p := &selem{role: "P", leaf: "p", mcrs: []mcr{{page: 1, mcid: 0, first: 0}, {page: 1, mcid: 20, first: 20}}}
	link := &selem{role: "Link", leaf: "p#a0", objr: &objectReference{}, first: glyphRef{1, 3},
		mcrs: []mcr{{page: 1, mcid: 10, first: 10}}}
	p.kids = []*selem{link}
	if page, first := position(link); page != 1 || first != 10 {
		t.Fatalf("the Link begins at %d:%d, want its MCR at 1:10, not element.first (a paint index) 1:%d",
			page, first, link.first.index)
	}
	order(p)
	w := &treeWriter{pages: []page{{ref: "1 0 R"}}, parents: map[int][]string{},
		refs: map[*selem]string{p: "1 0 R", link: "2 0 R"}}
	want := []string{"MCR0", "Link", "MCR20"}
	if got := kidOrder(w.kids(p)); !slices.Equal(got, want) {
		t.Fatalf("the P's /K order %v, want %v", got, want)
	}
}

// A Link without marked content (an OBJR alone, a Beamer navigation symbol) has no content
// ordinal, so it still sorts by element.first.
func TestLinkWithoutMarkedContentSortsByItsPaintIndex(t *testing.T) {
	p := &selem{role: "P", leaf: "p", mcrs: []mcr{{page: 1, mcid: 0, first: 0}, {page: 1, mcid: 5, first: 5}}}
	link := &selem{role: "Link", leaf: "p#a0", objr: &objectReference{}, first: glyphRef{1, 3}}
	p.kids = []*selem{link}
	if page, first := position(link); page != 1 || first != 3 {
		t.Fatalf("the OBJR-only Link begins at %d:%d, want 1:3", page, first)
	}
	order(p)
	w := &treeWriter{pages: []page{{ref: "1 0 R"}}, parents: map[int][]string{},
		refs: map[*selem]string{p: "1 0 R", link: "2 0 R"}}
	want := []string{"MCR0", "Link", "MCR5"}
	if got := kidOrder(w.kids(p)); !slices.Equal(got, want) {
		t.Fatalf("the P's /K order %v, want %v", got, want)
	}
}

// kidOrder names the written /K entries: an MCR by its MCID, a kid element as Link.
func kidOrder(values pdfArray) []string {
	var order []string
	for _, value := range values {
		switch entry := value.(type) {
		case pdfStringValue:
			order = append(order, "Link")
		case pdfDict:
			order = append(order, "MCR"+fmt.Sprint(entry["/MCID"]))
		}
	}
	return order
}

// A structure destination reads the show operators' content ordinals and maps them to the layout's paint indices before
// taking the glyphs' baselines; an ordinal the layout lacks places nothing.
func TestPlacesReadContentOrdinals(t *testing.T) {
	p := &selem{role: "P", leaf: "p"}
	glyphs := []paintedGlyph{
		{baseline: [2]float64{10, 42}}, // paint index 0, where content ordinal 2 maps
		{baseline: [2]float64{10, 99}}, // paint index 1, another leaf's
		{baseline: [2]float64{10, 55}}, // paint index 2, the ordinal itself
	}
	w := &treeWriter{t: &tagger{painted: map[int][]paintedGlyph{1: glyphs},
		prepared: []*prepared{{number: 1, items: []item{{kind: kindShow, count: 3, points: 10}},
			mapper: &glyphMapper{mapping: []int{1, -1, 0}}}},
		binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "q", {1, 2}: "p"}},
		builder: &builder{leaves: map[string]*selem{"p": p}}}}
	spots := w.places(&selem{role: "Document", kids: []*selem{p}}).spots[1]
	if len(spots) != 1 || spots[0] != (spot{element: p, box: bounds{10, 36, 10, 42}}) {
		t.Fatalf("the P is placed at %v, want its glyph at paint index 0 (baseline 42)", spots)
	}
}
