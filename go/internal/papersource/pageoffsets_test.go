package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// ownersForGlyphs is a glyphowner.Owners for one node from per-page glyph texts (one entry per
// glyph, as the glyph map records them).
func ownersForGlyphs(node string, pages ...[]string) *glyphowner.Owners {
	owners := &glyphowner.Owners{SchemaVersion: glyphowner.Version, Leaves: []string{node}}
	for number, glyphs := range pages {
		page := glyphowner.Page{Number: number + 1, Text: glyphs}
		for range glyphs {
			page.Leaf = append(page.Leaf, 1)
			page.X, page.Y = append(page.X, 0), append(page.Y, 0)
		}
		owners.Pages = append(owners.Pages, page)
	}
	return owners
}

func glyphRunes(text string) []string {
	glyphs := []string{}
	for _, r := range text {
		if r != ' ' {
			glyphs = append(glyphs, string(r))
		}
	}
	return glyphs
}

func textNode(id, key, text string) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph",
		Content:    []*paperdoc.Span{{Type: "text", Text: &text}},
		Provenance: paperdoc.Provenance{InspectionKey: key}}
}

// A page that begins inside a paragraph records the rune offset and word of its first glyph.
func TestPageListRecordsTheWordWhereASpanningPageBegins(t *testing.T) {
	text := "Alpha beta gamma delta epsilon."
	node := textNode("n-1", "b1", text)
	document := &paperdoc.Document{MainBlockOrder: []string{"n-1"}, Nodes: map[string]*paperdoc.Node{"n-1": node}}
	owners := ownersForGlyphs("n-1", glyphRunes("Alpha beta gamma "), glyphRunes("delta epsilon."))
	readingView := ReadingView{Blocks: []ReadingBlockView{{ID: "b1", Pages: []int64{1, 2}}}}
	source := &Source{pageSets: blockPageSets(readingView)}
	got := source.PageList(document, owners)
	if len(got.Pages) != 2 {
		t.Fatalf("pages %v", got.Pages)
	}
	// Page 1 begins at the block's start; page 2 inside it, before "delta" (rune 17).
	if got.Pages[0].TextOffset != 0 || got.Pages[1].TextOffset != 17 || got.Pages[1].Word != "delta" {
		t.Errorf("pages %+v", got.Pages)
	}
	// Without owners (a build with no glyph map) no page carries an offset.
	if none := source.PageList(document, nil); none.Pages[1].TextOffset != 0 {
		t.Errorf("without owners: %+v", none.Pages)
	}
	// A ligature glyph (ﬁ as one glyph) and a hyphen TeX inserted at the break align too:
	// page 2 begins mid-word, at the remainder after the inserted hyphen.
	node = textNode("n-1", "b1", "A final example text.")
	document.Nodes["n-1"] = node
	// Page 1's glyphs spell the document's first glyphs (the ligature ﬁ as one glyph) and
	// end with the hyphen TeX inserted where the page break splits "example"; page 2 begins
	// at the word's remainder.
	owners = ownersForGlyphs("n-1",
		[]string{"A", "ﬁ", "n", "a", "l", "e", "x", "a", "m", "-"},
		glyphRunes("ple text."))
	got = source.PageList(document, owners)
	if got.Pages[1].TextOffset != 12 || got.Pages[1].Word != "ple" {
		t.Errorf("ligature and hyphen pages %+v", got.Pages)
	}
}

// ownedChunk is a run of glyphs from one owner leaf (1: the paragraph, 2: its formula child).
type ownedChunk struct {
	leaf int
	text string
}

func ownersForChunks(leaves []string, pages ...[]ownedChunk) *glyphowner.Owners {
	owners := &glyphowner.Owners{SchemaVersion: glyphowner.Version, Leaves: leaves}
	for number, chunks := range pages {
		page := glyphowner.Page{Number: number + 1}
		for _, chunk := range chunks {
			for _, glyph := range glyphRunes(chunk.text) {
				page.Text = append(page.Text, glyph)
				page.Leaf = append(page.Leaf, chunk.leaf)
				page.X, page.Y = append(page.X, 0), append(page.Y, 0)
			}
		}
		owners.Pages = append(owners.Pages, page)
	}
	return owners
}

// A formula that begins a page is not the node's text, but the page begins at it: an offset at
// the first text word after it would put the page's marker after the formula, on the wrong page
// for the formula. The start names the formula (Before) instead, with the following word still
// recorded; a formula the previous page ends with records the word alone.
func TestPageListNamesTheFormulaAPageBeginsAt(t *testing.T) {
	makeNode := func() *paperdoc.Document {
		text := "Alpha beta gamma delta."
		node := &paperdoc.Node{ID: "n-1", Type: "paragraph", Children: []string{"n-math"},
			Content:    []*paperdoc.Span{{Type: "text", Text: &text}},
			Provenance: paperdoc.Provenance{InspectionKey: "b1"}}
		return &paperdoc.Document{MainBlockOrder: []string{"n-1"}, Nodes: map[string]*paperdoc.Node{"n-1": node, "n-math": {ID: "n-math", Type: "math"}}}
	}
	readingView := ReadingView{Blocks: []ReadingBlockView{{ID: "b1", Pages: []int64{1, 2}}}}
	source := &Source{pageSets: blockPageSets(readingView)}
	leaves := []string{"n-1", "n-math"}

	// The formula begins page 2, before its first text word: the start names the formula, and
	// still records where the node's text resumes ("gamma", rune 11).
	owners := ownersForChunks(leaves,
		[]ownedChunk{{leaf: 1, text: "Alpha beta "}},
		[]ownedChunk{{leaf: 2, text: "DM(z)"}, {leaf: 1, text: "gamma delta."}})
	got := source.PageList(makeNode(), owners)
	if len(got.Pages) != 2 || got.Pages[1].Before != "n-math" || got.Pages[1].TextOffset != 11 || got.Pages[1].Word != "gamma" {
		t.Errorf("formula beginning the page must name it: %+v", got.Pages)
	}

	// The formula ends page 1: page 2 begins at "gamma" (rune 11), offset recorded, no Before.
	owners = ownersForChunks(leaves,
		[]ownedChunk{{leaf: 1, text: "Alpha beta "}, {leaf: 2, text: "DM(z)"}},
		[]ownedChunk{{leaf: 1, text: "gamma delta."}})
	got = source.PageList(makeNode(), owners)
	if len(got.Pages) != 2 || got.Pages[1].Before != "" || got.Pages[1].TextOffset != 11 || got.Pages[1].Word != "gamma" {
		t.Errorf("formula ending the previous page must keep the offset alone: %+v", got.Pages)
	}

	// The formula is page 2's only glyph: page 2 begins at it, and page 3 at "gamma".
	threePages := &Source{pageSets: blockPageSets(ReadingView{Blocks: []ReadingBlockView{{ID: "b1", Pages: []int64{1, 2, 3}}}})}
	owners = ownersForChunks(leaves,
		[]ownedChunk{{leaf: 1, text: "Alpha beta "}},
		[]ownedChunk{{leaf: 2, text: "DM(z)"}},
		[]ownedChunk{{leaf: 1, text: "gamma delta."}})
	got = threePages.PageList(makeNode(), owners)
	if len(got.Pages) != 3 || got.Pages[1].Before != "n-math" || got.Pages[1].TextOffset != 11 ||
		got.Pages[2].Before != "" || got.Pages[2].TextOffset != 11 || got.Pages[2].Word != "gamma" {
		t.Errorf("formula alone on its page must name it, the next page the word: %+v", got.Pages)
	}
}

// A reference's printed text is part of the paragraph's text for alignment: its glyphs are
// owned by the paragraph itself (the reference is a span, not a descendant node), so a
// "Figure 1" reference must not stop the node's pages. Page 2 begins before the reference
// at "gamma"; page 3 begins after it at "epsilon" and must still record its offset, in the
// coordinates of the text with the reference's text in it (rune 33: "Alpha beta gamma
// Figure 1, delta epsilon zeta."). Before the fix the alignment stopped at the reference's
// "1" glyph on page 2 and page 3 kept only its block marker, ahead of page 2's inline one.
func TestPageListAlignsPastAReferenceTheParagraphOwns(t *testing.T) {
	before, reference, after := "Alpha beta gamma Figure", " 1", ", delta epsilon zeta."
	node := &paperdoc.Node{ID: "n-1", Type: "paragraph",
		Content: []*paperdoc.Span{
			{Type: "text", Text: &before},
			{Type: "reference", Text: &reference},
			{Type: "text", Text: &after},
		},
		Provenance: paperdoc.Provenance{InspectionKey: "b1"}}
	document := &paperdoc.Document{MainBlockOrder: []string{"n-1"}, Nodes: map[string]*paperdoc.Node{"n-1": node}}
	owners := ownersForGlyphs("n-1",
		glyphRunes("Alpha beta "),
		glyphRunes("gamma Figure 1, delta "),
		glyphRunes("epsilon zeta."))
	readingView := ReadingView{Blocks: []ReadingBlockView{{ID: "b1", Pages: []int64{1, 2, 3}}}}
	source := &Source{pageSets: blockPageSets(readingView)}
	got := source.PageList(document, owners)
	if len(got.Pages) != 3 {
		t.Fatalf("pages %v", got.Pages)
	}
	if got.Pages[1].TextOffset != 11 || got.Pages[1].Word != "gamma" {
		t.Errorf("page before the reference: %+v", got.Pages[1])
	}
	if got.Pages[2].TextOffset != 33 || got.Pages[2].Word != "epsilon" || got.Pages[2].Before != "" {
		t.Errorf("page after the reference must align past it: %+v", got.Pages[2])
	}
}

// A glyph the text does not explain ends the node's pages: no offset is recorded past it.
func TestPageListStopsAtAnUnexplainedGlyph(t *testing.T) {
	node := textNode("n-1", "b1", "Alpha beta gamma delta.")
	document := &paperdoc.Document{MainBlockOrder: []string{"n-1"}, Nodes: map[string]*paperdoc.Node{"n-1": node}}
	readingView := ReadingView{Blocks: []ReadingBlockView{{ID: "b1", Pages: []int64{1, 2}}}}
	source := &Source{pageSets: blockPageSets(readingView)}
	wrong := glyphRunes("Alpha beta Xamma ")
	owners := ownersForGlyphs("n-1", wrong, glyphRunes("delta."))
	got := source.PageList(document, owners)
	if got.Pages[1].TextOffset != 0 || got.Pages[1].Word != "" {
		t.Errorf("mismatch must record no offset: %+v", got.Pages)
	}
}
