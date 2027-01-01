package papersource

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// pageTextStart is where a page begins inside a node's text: the rune offset of the first glyph
// TeX shipped on that page for the node, and the word (or its remainder, at a hyphenated break)
// starting there. Before names the descendant element (a formula, say) the page begins at when
// its first glyphs are that descendant's: the page's marker stands immediately before that
// element in the block, not before the word that follows it (Offset and Word then still say
// where its own text resumes).
type pageTextStart struct {
	Offset int64
	Word   string
	Before string
	// Split: the descendant of Before is a formula whose glyphs stand on the previous page too.
	Split bool
}

// glyphRune is one expanded glyph rune and the page that shipped it. A foreign glyph belongs to
// a descendant of the wanted node (a formula, a reference): it is no part of the node's text, but
// its page still decides whether a page begins after it or at it. Owner is then the descendant
// element the glyph was shipped from: the wanted node's child that holds it, whose element the
// page marker precedes.
type glyphRune struct {
	r       rune
	page    int64
	foreign bool
	owner   string
}

// pageTextStarts finds, for each wanted node, where each of its pages begins in the node's text,
// from the glyph owners: the glyphs a node owns, page by page in shipout order, aligned to the
// node's text. The alignment is strict: document whitespace and soft hyphens have no glyph, a
// hyphen TeX inserted has no document rune, and accents and ligatures are compared decomposed;
// the first glyph that matches none of these ends the node's pages, so a page whose start cannot
// be aligned has no entry and keeps its block marker (decision 094, 2026-12-10). A descendant's
// glyph (a formula's, say) is not the node's text and never aligns, but it is kept in the sequence
// at its page: a page whose first text glyph follows such a glyph on the same page begins at that
// glyph, not at the text, and an offset at the text would mark the page after the formula instead
// of before it, so the start records the descendant (Before) the page begins at instead.
func pageTextStarts(document *paperdoc.Document, wanted map[string]bool, owners *glyphowner.Owners) map[string]map[int64]pageTextStart {
	if document == nil || owners == nil || len(wanted) == 0 {
		return nil
	}
	sequences := glyphSequences(descendantRoots(document, wanted), owners)
	if len(sequences) == 0 {
		return nil
	}
	starts := map[string]map[int64]pageTextStart{}
	for id, sequence := range sequences {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		if found := alignPageStarts(nodeTextRunes(node), sequence); len(found) > 0 {
			starts[id] = splitFormulas(document, sequence, found)
		}
	}
	return starts
}

// splitFormulas marks the starts whose formula began on the previous page: TeX broke it across the pages, and no
// marker can stand inside it.
func splitFormulas(document *paperdoc.Document, sequence []glyphRune, starts map[int64]pageTextStart) map[int64]pageTextStart {
	on := map[string]map[int64]bool{}
	for _, glyph := range sequence {
		if glyph.foreign {
			if on[glyph.owner] == nil {
				on[glyph.owner] = map[int64]bool{}
			}
			on[glyph.owner][glyph.page] = true
		}
	}
	for page, start := range starts {
		node := document.Nodes[start.Before]
		if node != nil && strings.HasSuffix(node.Type, "math") && on[start.Before][page-1] && on[start.Before][page] {
			start.Split = true
			starts[page] = start
		}
	}
	return starts
}

// glyphRoot is a wanted node and the child of it a descendant belongs to: the descendant's
// glyph joins the wanted node's sequence, and a page beginning at that glyph is marked before
// the child's element (a formula node, say), not before a deeper node's.
type glyphRoot struct {
	root, anchor string
}

// descendantRoots maps each wanted node and every descendant of one to its wanted node and that
// node's child holding it, so a glyph owned by a formula or reference inside a wanted paragraph
// still joins its sequence (as a foreign glyph) instead of vanishing from it.
func descendantRoots(document *paperdoc.Document, wanted map[string]bool) map[string]glyphRoot {
	roots := map[string]glyphRoot{}
	for id := range wanted {
		roots[id] = glyphRoot{root: id, anchor: id}
		type pending struct{ at, child string }
		stack := []pending{}
		if node := document.Nodes[id]; node != nil {
			for _, child := range node.Children {
				stack = append(stack, pending{at: child, child: child})
			}
		}
		for len(stack) > 0 {
			at := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if _, seen := roots[at.at]; seen {
				continue
			}
			roots[at.at] = glyphRoot{root: id, anchor: at.child}
			if node := document.Nodes[at.at]; node != nil {
				for _, child := range node.Children {
					stack = append(stack, pending{at: child, child: at.child})
				}
			}
		}
	}
	return roots
}

// glyphSequences are the expanded glyph runes of the wanted nodes and their descendants, in the
// owners' page and shipout order, a descendant's glyphs marked foreign.
func glyphSequences(roots map[string]glyphRoot, owners *glyphowner.Owners) map[string][]glyphRune {
	sequences := map[string][]glyphRune{}
	for _, page := range owners.Pages {
		for index, leaf := range page.Leaf {
			if leaf < 1 || leaf > len(owners.Leaves) || index >= len(page.Text) {
				continue
			}
			owner := owners.Leaves[leaf-1]
			root, ok := roots[owner]
			if !ok {
				continue
			}
			for _, r := range page.Text[index] {
				for _, expanded := range expandRune(r) {
					sequences[root.root] = append(sequences[root.root], glyphRune{r: expanded, page: int64(page.Number), foreign: owner != root.root, owner: root.anchor})
				}
			}
		}
	}
	return sequences
}

// nodeTextRunes are a node's text spans and its references' and note marks' printed text, the
// text its glyphs were shipped from: their glyphs (the "1" of "Figure 1", a footnote mark) are owned by the
// paragraph itself, so they must align here, or the first one stops the node's pages and
// no later page of the paragraph gets a start (papers5/1402: page 27 begins at
// "procedures", after a "Figure 1" reference on page 26). The EPUB block's counted text
// includes a link's text too, so the offsets stay in that text's coordinates. Other spans
// (a formula, a note mark) set no text of their own here; a glyph that belongs to one does
// not align (alignPageStarts keeps its page beside the text it precedes).
func nodeTextRunes(node *paperdoc.Node) []rune {
	runes := []rune{}
	for _, span := range node.Content {
		if span != nil && setsNodeText(span.Type) && span.Text != nil {
			runes = append(runes, []rune(*span.Text)...)
		}
	}
	return runes
}

// setsNodeText: the span types whose printed text the node itself owns.
func setsNodeText(kind string) bool {
	return kind == "text" || kind == "reference" || kind == "note_reference"
}

// ligatures are the single glyphs TeX ships for letter pairs the document text spells out.
var ligatures = map[rune][]rune{
	'ﬁ': {'f', 'i'}, 'ﬂ': {'f', 'l'}, 'ﬀ': {'f', 'f'},
	'ﬃ': {'f', 'f', 'i'}, 'ﬄ': {'f', 'f', 'l'}, 'ﬅ': {'s', 't'}, 'ﬆ': {'s', 't'},
}

// expandRune decomposes one rune for alignment: ligatures spelled out, accents decomposed, so
// glyph and document runes meet whatever form each was recorded in.
func expandRune(r rune) []rune {
	if letters, ok := ligatures[r]; ok {
		return letters
	}
	return []rune(norm.NFD.String(string(r)))
}

// skippableDocRune is a document rune TeX sets no glyph for: white space and the soft hyphen.
func skippableDocRune(r rune) bool {
	return unicode.IsSpace(r) || r == '\u00ad'
}

// expandedDocument is a node's text expanded for alignment, with each expanded rune's offset
// in the node's text.
func expandedDocument(document []rune) ([]rune, []int) {
	doc := []rune{}
	docOrigin := []int{}
	for at, r := range document {
		for _, expanded := range expandRune(r) {
			doc, docOrigin = append(doc, expanded), append(docOrigin, at)
		}
	}
	return doc, docOrigin
}

// firstGlyphOnPage is, for each page in the sequence, the index of its first glyph of the node's
// own text (a descendant's glyphs do not count: the page may begin at one of those).
func firstGlyphOnPage(sequence []glyphRune) map[int64]int {
	firstOnPage := map[int64]int{}
	for at, glyph := range sequence {
		if glyph.foreign {
			continue
		}
		if _, seen := firstOnPage[glyph.page]; !seen {
			firstOnPage[glyph.page] = at
		}
	}
	return firstOnPage
}

// alignStep is one alignment step: the next document and glyph positions, whether the glyph
// matched the document (so a page's first glyph may be recorded), and whether alignment stops
// here (the text is exhausted, or the glyph matches none of the document rules).
func alignStep(doc []rune, sequence []glyphRune, at, glyphAt int) (int, int, bool, bool) {
	glyph := sequence[glyphAt].r
	if at < len(doc) && skippableDocRune(doc[at]) && !unicode.IsSpace(glyph) {
		return at + 1, glyphAt, false, false
	}
	if unicode.IsSpace(glyph) {
		if at < len(doc) && skippableDocRune(doc[at]) {
			at++
		}
		return at, glyphAt + 1, false, false
	}
	if at >= len(doc) {
		return at, glyphAt, false, true
	}
	switch {
	case glyph == doc[at]:
		return at + 1, glyphAt + 1, true, false
	case glyph == '-' && at > 0 && letterOrDigit(doc[at-1]) && letterOrDigit(doc[at]):
		// The hyphen TeX inserted at a line or page break, which the word does not carry.
		return at, glyphAt + 1, false, false
	default:
		return at, glyphAt, false, true
	}
}

// alignPageStarts walks the glyphs against the document text and records, for each page, the
// offset of its first glyph. It stops at the first glyph the text does not explain. A descendant's
// glyph does not stop it (its text is not the node's), but it is remembered until the node's next
// glyph is consumed: when that glyph is its page's first and a descendant's glyph stands on the same
// page before it, the page began at the descendant, so the start names that descendant (Before)
// instead of the word after it; a page with no text glyph of its own at all (its only glyphs are a
// descendant's, before the text resumes on a later page or never) likewise begins at its first
// descendant.
func alignPageStarts(document []rune, sequence []glyphRune) map[int64]pageTextStart {
	doc, docOrigin := expandedDocument(document)
	firstOnPage := firstGlyphOnPage(sequence)
	starts := map[int64]pageTextStart{}
	at, glyphAt := 0, 0
	gapForeign := []glyphRune{}
	for glyphAt < len(sequence) {
		if sequence[glyphAt].foreign {
			gapForeign = append(gapForeign, sequence[glyphAt])
			glyphAt++
			continue
		}
		page := sequence[glyphAt].page
		nextAt, nextGlyphAt, matched, stop := alignStep(doc, sequence, at, glyphAt)
		if stop {
			return starts
		}
		if matched && firstOnPage[page] == glyphAt {
			offset := offsetAt(document, docOrigin, at)
			starts[page] = pageTextStart{Offset: offset, Word: wordAt(document, offset), Before: ownerOnPage(gapForeign, page)}
		}
		if nextGlyphAt > glyphAt {
			recordForeignOnly(document, docOrigin, at, gapForeign, firstOnPage, starts)
			gapForeign = gapForeign[:0]
		}
		at, glyphAt = nextAt, nextGlyphAt
	}
	recordForeignOnly(document, docOrigin, at, gapForeign, firstOnPage, starts)
	return starts
}

// offsetAt is a position in the expanded document text as an offset in the node's text (the
// text's end past it).
func offsetAt(document []rune, docOrigin []int, at int) int64 {
	if at < len(docOrigin) {
		return int64(docOrigin[at])
	}
	return int64(len(document))
}

// ownerOnPage is the descendant element a page's first foreign glyph in the gap belongs to, ""
// when the gap holds none on that page.
func ownerOnPage(gap []glyphRune, page int64) string {
	for _, glyph := range gap {
		if glyph.page == page {
			return glyph.owner
		}
	}
	return ""
}

// recordForeignOnly records, for each page in the gap that has no text glyph of its own anywhere
// in the sequence and no start yet, a start at its first descendant, where the text after the
// gap resumes (at).
func recordForeignOnly(document []rune, docOrigin []int, at int, gap []glyphRune, firstOnPage map[int64]int, starts map[int64]pageTextStart) {
	seen := map[int64]bool{}
	for _, glyph := range gap {
		if seen[glyph.page] {
			continue
		}
		seen[glyph.page] = true
		if _, own := firstOnPage[glyph.page]; own {
			continue
		}
		if _, recorded := starts[glyph.page]; !recorded {
			offset := offsetAt(document, docOrigin, at)
			starts[glyph.page] = pageTextStart{Offset: offset, Word: wordAt(document, offset), Before: glyph.owner}
		}
	}
}

func letterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// wordAt is the run of non-space runes starting at offset, capped: the word a marker there
// precedes, or the remainder of a word a page break split.
func wordAt(document []rune, offset int64) string {
	word := []rune{}
	for at := offset; at < int64(len(document)) && len(word) < 64 && !unicode.IsSpace(document[at]); at++ {
		word = append(word, document[at])
	}
	return string(word)
}
