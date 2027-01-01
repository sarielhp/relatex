package pdftag

import (
	"maps"
	"slices"
	"testing"
)

// An image QED mark (decision 176, amendment 1) is a Figure named "End of proof", not an artifact.
func TestImageQEDMarkIsAFigureNamedEndOfProof(t *testing.T) {
	b := newBuilder(&document{})
	item := markImage(contentItem{Type: "symbol", Image: &contentItem{Type: "image", ID: "duck", Source: "duck.pdf", Alt: "End of proof"}})
	figure := b.figure("p", 0, item)
	if figure == nil || figure.alt != "End of proof" || len(b.undescribe) != 0 {
		t.Fatalf("figure %+v, undescribed %v", figure, b.undescribe)
	}
	if text := markImage(contentItem{Type: "symbol"}); text.Type != "symbol" {
		t.Fatalf("a text mark is no image: %+v", text)
	}
}

// A letter that is a QED mark belongs to its paragraph's text until its glyph is bound to its own leaf (papers/0101: "■").
func TestTextQEDMarkIsAFigureOfItsOwn(t *testing.T) {
	items := []contentItem{{Type: "text", Text: "Done. "}, {Type: "symbol", Text: "■"}}
	b := newBuilder(&document{Nodes: map[string]node{"p": {ID: "p", Type: "paragraph", Content: items}}, BlockOrder: []string{"p"}})
	paragraph := b.build("p")[0]
	figure := paragraph.kids[len(paragraph.kids)-1]
	if figure.role != "Figure" || figure.alt != "End of proof" || figure.leaf == "p" {
		t.Fatalf("the sign is %+v", figure)
	}
	tagger := &tagger{builder: b, binding: &binding{leafOf: map[glyphRef]string{}}, painted: map[int][]paintedGlyph{1: nil},
		leafText: leafExpectations(b.pieces())}
	for index, letter := range []string{"D", "o", "n", "e", ".", "■"} {
		tagger.painted[1] = append(tagger.painted[1], paintedGlyph{text: letter})
		tagger.binding.leafOf[glyphRef{1, index}] = "p"
	}
	if got := leafExpectations(b.pieces())["p"].text; got != "Done.■" {
		t.Errorf("before the glyphs are bound the paragraph is %q", got)
	}
	tagger.bindProofSigns()
	if got := tagger.leafText["p"].text; got != "Done." || tagger.leafText[figure.leaf].text != "■" {
		t.Errorf("the paragraph is %q, the sign %q", got, tagger.leafText[figure.leaf].text)
	}
	if of := tagger.binding.leafOf; of[glyphRef{1, 5}] != figure.leaf || of[glyphRef{1, 4}] != "p" {
		t.Errorf("the glyphs are bound to %v", of)
	}
	// LASY's box is a "2" for the PDF: the one glyph after the text is the sign. Where the text before it is another, or more
	// follows, the sign is not found and stays in its text.
	for end, found := range map[string]bool{".2": true, "!2": false, "2x": false} {
		b.signs[figure.leaf].apart = false
		tagger.leafText = leafExpectations(b.pieces())
		tagger.painted[1][4].text, tagger.painted[1][5].text = end[:1], end[1:]
		tagger.binding.leafOf[glyphRef{1, 5}] = "p"
		tagger.bindProofSigns()
		want := map[bool]string{true: "Done.", false: "Done.■"}[found]
		if got := tagger.leafText["p"].text; got != want || (tagger.binding.leafOf[glyphRef{1, 5}] == figure.leaf) != found {
			t.Errorf("with %q at its end the paragraph is %q", end, got)
		}
	}
}

// The four rules of amsthm's box are the sign after the text painted before them; a fraction's rule, a table's and a box before
// more of the text are not.
func TestADrawnQEDMarkIsTheBoxAfterItsText(t *testing.T) {
	doc := &document{Nodes: map[string]node{
		"p": {ID: "p", Type: "paragraph", Content: []contentItem{{Type: "text", Text: "ab"}, {Type: "symbol"}}},
		"q": {ID: "q", Type: "paragraph", Content: []contentItem{{Type: "text", Text: "c"}}},
		"r": {ID: "r", Type: "paragraph", Content: []contentItem{{Type: "text", Text: " "}, {Type: "symbol"}, {Type: "text", Text: "d"}}},
	}, BlockOrder: []string{"p", "q", "r"}}
	b := newBuilder(doc)
	for _, id := range doc.BlockOrder {
		b.build(id)
	}
	b.pieces()
	rule := func(painted int, box bounds) item {
		return item{kind: kindPaint, painted: painted, box: box, boxed: true}
	}
	box := func(painted int) []item {
		return []item{rule(painted, bounds{100, 50, 100.4, 57}), rule(painted, bounds{100, 50, 106, 50.4}),
			rule(painted, bounds{100, 56.6, 106, 57}), rule(painted, bounds{105.6, 50, 106, 57})}
	}
	items := append(box(1), rule(2, bounds{80, 50, 90, 50.4}), rule(2, bounds{50, 40, 400, 40.4}))
	items = append(append(items, box(2)...), box(3)...)
	tagger := &tagger{builder: b, binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "p", {1, 1}: "p", {1, 2}: "q"}}}
	page := &prepared{number: 1, glyphs: 3, items: items, mapper: &glyphMapper{mapping: []int{0, 1, 2}}}
	got := tagger.proofBoxes(page, nil)
	want := map[int]string{6: signLeaf("p"), 7: signLeaf("p"), 8: signLeaf("p"), 9: signLeaf("p"),
		10: signLeaf("r"), 11: signLeaf("r"), 12: signLeaf("r"), 13: signLeaf("r")}
	if !maps.Equal(got, want) {
		t.Errorf("the boxes are %v, want %v", got, want)
	}
	// One within a picture is part of it.
	if got := tagger.proofBoxes(page, []picture{{leaf: "x", box: bounds{90, 40, 110, 60}}}); len(got) != 0 {
		t.Errorf("in a picture the boxes are %v", got)
	}
	// The box after a text that ends a page may begin the next one.
	tagger.prepared = []*prepared{{number: 1, glyphs: 2, mapper: &glyphMapper{mapping: []int{0, 1}}}}
	next := &prepared{number: 2, glyphs: 0, items: box(0), mapper: &glyphMapper{}}
	if got := tagger.proofBoxes(next, nil); got[0] != signLeaf("p") || len(got) != 4 {
		t.Errorf("on the next page the boxes are %v", got)
	}
}

// A display's number is a piece of its own, and its glyphs may be the formula's: the sign stands after the whole display.
func TestADrawnQEDMarkAfterANumberedDisplay(t *testing.T) {
	pieces := []piece{{leaf: "p", text: "so", first: true}, {leaf: "f", kind: pieceMath, first: true}, {leaf: "d", text: "(37)"},
		{leaf: "s", text: " ", first: true}}
	if got := leavesBefore(pieces); !slices.Equal(got, []string{"d", "f"}) {
		t.Errorf("the block before the sign has the leaves %v", got)
	}
}
