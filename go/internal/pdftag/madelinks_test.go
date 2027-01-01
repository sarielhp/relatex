package pdftag

import (
	"maps"
	"slices"
	"testing"
)

// TestTheLinksADocumentKnows: a reference and a citation of two pieces become Links over their glyphs, one annotation for each
// line; a target that is not in the document makes none, and neither does a PDF with a link of its own.
func TestTheLinksADocumentKnows(t *testing.T) {
	content := []contentItem{{Type: "text", Text: "See "}, {Type: "reference", Text: "4 b", Target: "h"}, {Type: "text", Text: " or "},
		{Type: "text", Text: "[A", CitationLink: 7}, {Type: "text", Text: "B]", CitationLink: 7}, {Type: "reference", Text: "9", Target: "none"}}
	build := func(annots pdfArray) *tagger {
		doc := &document{Nodes: map[string]node{"p": {ID: "p", Type: "paragraph", Content: content}, "h": {ID: "h", Type: "paragraph"},
			"e": {ID: "e", Type: "paragraph"}}, BlockOrder: []string{"p"}}
		doc.Citations.Links = []citationLink{{ID: 7, Entry: 1}, {ID: 8, Entry: 5}}
		doc.Citations.Entries = []citedEntry{{1, "k", []string{"e"}}}
		b := newBuilder(doc)
		for _, id := range []string{"p", "h", "e"} {
			b.build(id)
		}
		file := &pdfFile{objects: map[string]qpdfObject{"trailer": {value: pdfDict{"/Root": pdfStringValue("3 0 R")}}}, patch: map[string]qpdfObject{}, maxID: 10}
		file.set("1 0 R", pdfDict{"/Type": pdfStringValue("/Page"), "/Annots": annots})
		file.set("2 0 R", pdfDict{"/Type": pdfStringValue("/Pages"), "/Kids": pdfArray{pdfStringValue("1 0 R")}})
		file.set("3 0 R", pdfDict{"/Pages": pdfStringValue("2 0 R")})
		tagger := &tagger{doc: doc, builder: b, file: file, binding: &binding{leafOf: map[glyphRef]string{}}, painted: map[int][]paintedGlyph{},
			linkElements: map[string]*selem{}, linkCount: map[string]int{}, linkHosts: map[string]*selem{}}
		for index, letter := range []string{"S", "e", "e", "4", "b", "o", "r", "[", "A", "B", "]", "9"} {
			at := [2]float64{float64(10 * index), 100}
			if index > 8 {
				at = [2]float64{float64(10 * (index - 9)), 112}
			}
			tagger.painted[1] = append(tagger.painted[1], paintedGlyph{text: letter, baseline: at, advance: 9})
			tagger.binding.leafOf[glyphRef{1, index}] = "p"
		}
		tagger.makeLinks()
		return tagger
	}
	made := build(nil)
	var over [][]int
	for _, link := range made.made {
		over = append(over, link.glyphs)
	}
	slices.SortFunc(over, func(a, b []int) int { return a[0] - b[0] })
	if want := [][]int{{3, 4}, {7, 8}, {9, 10}}; !slices.EqualFunc(over, want, slices.Equal) || made.report.LinksMade != 2 {
		t.Errorf("links over %v (%d), want %v", over, made.report.LinksMade, want)
	}
	if of := made.binding.leafOf; of[glyphRef{1, 7}] != of[glyphRef{1, 10}] || of[glyphRef{1, 3}] == "p" || of[glyphRef{1, 11}] != "p" {
		t.Errorf("the glyphs are bound to %v", of)
	}
	if annots := made.file.array(made.file.pages()[0].dict["/Annots"]); len(annots) != 3 ||
		made.linkElements[string(annots[0].(pdfStringValue))].name != "4 b" {
		t.Errorf("the page has %v, first %v", annots, made.linkElements[string(annots[0].(pdfStringValue))])
	}
	own := pdfArray{pdfDict{"/Subtype": pdfStringValue("/Link"), "/A": pdfDict{"/S": pdfStringValue("/GoTo")}}}
	if left := build(own); len(left.made) != 0 {
		t.Errorf("a PDF with a link of its own got %d more", len(left.made))
	}
	away := pdfArray{pdfDict{"/Subtype": pdfStringValue("/Link"), "/A": pdfDict{"/S": pdfStringValue("/URI")}}}
	if left := build(away); len(left.made) != 3 {
		t.Errorf("a PDF with a link out of it got %d", len(left.made))
	}
}

// TestTheEntryOfACitation: an entry is found by its id, which is not its place in the list when an entry before it printed nothing.
func TestTheEntryOfACitation(t *testing.T) {
	doc := &document{}
	doc.Citations.Entries = []citedEntry{{2, "smith", []string{"s", "s2"}}, {3, "jones", []string{"j"}}, {5, "empty", nil}}
	doc.Citations.Links = []citationLink{{1, 2}, {2, 3}, {3, 1}, {4, 5}}
	if got, want := doc.entryNodes(), map[int]string{1: "s", 2: "j"}; !maps.Equal(got, want) {
		t.Errorf("the links lead to %v, want %v", got, want)
	}
}

// TestAMadeLinkHoldsItsHyphens: the hyphen between two lines or pages of a link is the link's; what others own is not.
func TestAMadeLinkHoldsItsHyphens(t *testing.T) {
	leaves := map[glyphRef]string{{1, 0}: "p", {1, 1}: "p", {1, 2}: "note", {1, 3}: "p", {1, 4}: "p", {2, 0}: "p", {2, 1}: "p"}
	glyphs := func(letters string) (out []paintedGlyph) {
		for _, letter := range letters {
			out = append(out, paintedGlyph{text: string(letter)})
		}
		return out
	}
	tagger := &tagger{painted: map[int][]paintedGlyph{1: glyphs("S-*a-"), 2: glyphs("nd")}}
	own := func(ref glyphRef) bool { return leaves[ref] == "p" }
	want := []glyphRef{{1, 0}, {1, 1}, {1, 3}, {1, 4}, {2, 0}}
	if got := tagger.unbroken([]glyphRef{{1, 0}, {1, 3}, {2, 0}}, own); !slices.Equal(got, want) {
		t.Errorf("the link has %v, want %v", got, want)
	}
	tagger.painted[1][4].text = "."
	if got := tagger.unbroken([]glyphRef{{1, 3}, {2, 0}}, own); len(got) != 2 {
		t.Errorf("a full stop before the next page is taken: %v", got)
	}
}

// TestBoxOfALinkCoversNoNeighbour: a link's box has a margin on a side where no other letter stands in it, and none there else.
func TestBoxOfALinkCoversNoNeighbour(t *testing.T) {
	link := bounds{100, 200, 110, 208}
	comma, below, far := bounds{110, 199, 112, 210}, bounds{95, 208.5, 105, 218}, bounds{120, 200, 130, 208}
	for name, test := range map[string]struct {
		neighbours []bounds
		want       bounds
	}{
		"alone":                        {[]bounds{far}, bounds{99, 199, 111, 209}},
		"a comma beside it":            {[]bounds{comma}, bounds{99, 199, 110, 209}},
		"letters of the line under it": {[]bounds{below, far}, bounds{99, 199, 111, 208}},
		"both":                         {[]bounds{comma, below}, bounds{99, 199, 110, 208}},
	} {
		if got := link.widened(test.neighbours); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

func TestNeighboursAreTheOtherPrintedGlyphs(t *testing.T) {
	tagged := &tagger{painted: map[int][]paintedGlyph{1: {
		{text: "6", baseline: [2]float64{100, 200}, advance: 5}, {text: ",", baseline: [2]float64{105, 200}, advance: 3},
		{text: " ", baseline: [2]float64{108, 200}, advance: 3}, {text: "x", unknown: true}}}}
	got := tagged.neighbours(madeLink{page: 1, glyphs: []int{0}}, map[int]float64{1: 10})
	if len(got) != 1 || got[0] != (bounds{105, 190.5, 108, 202.5}) {
		t.Errorf("neighbours %v", got)
	}
}
