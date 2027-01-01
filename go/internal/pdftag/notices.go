package pdftag

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/frontpage"
)

// The notices of the first printed page (decision 105, "Printed notices"): a preprint number, where the paper appeared, its
// licence. As heads and feet they were Artifacts, which no reader says. The tagged PDF reads the notices that the web page
// shows, once, as the last part of the document.

// noticePage is the page whose notices are read.
const noticePage = 1

// noticeLeaf begins the name of a notice's leaf, which its number ends.
const noticeLeaf = "notice-"

// addNotices puts the notices at the end of the document, each a paragraph with the glyphs that print it.
func (t *tagger) addNotices(root *selem) {
	rows, names := t.doc.printedFurniture()
	head, _ := frontpage.HeadNotices(rows, names)
	foot, _ := frontpage.FootNotices(rows, names)
	aside := &selem{role: "Aside"}
	for _, notice := range slices.Concat(head, foot) {
		glyphs := t.openGlyphs(foldNotice(notice))
		if len(glyphs) == 0 {
			continue // pdfua.notices tells a notice that is not read
		}
		element := &selem{role: "P", leaf: noticeLeaf + strconv.Itoa(len(aside.kids)+1)}
		for _, glyph := range glyphs {
			t.binding.leafOf[glyphRef{noticePage, glyph}] = element.leaf
		}
		t.builder.leaves[element.leaf] = element
		t.builder.notices = append(t.builder.notices, piece{leaf: element.leaf, kind: pieceText, text: t.printedCase(notice, glyphs), first: true})
		aside.kids = append(aside.kids, element)
	}
	maps.Copy(t.leafText, leafExpectations(t.builder.notices))
	if len(aside.kids) > 0 {
		root.kids = append(root.kids, aside)
	}
}

// printedFurniture is what the document keeps of the heads and feet of its pages, with its title and its authors' names.
func (d *document) printedFurniture() (rows []frontpage.Decoration, names []string) {
	names = []string{d.Metadata.TitleFallback.Text}
	if title, ok := d.Frontmatter.Title.(string); ok {
		names = append(names, title)
	}
	for _, author := range d.Frontmatter.Authors {
		names = append(names, author.Name)
	}
	if d.Frontmatter.Decorations != nil {
		return frontpage.PreviewDecorationRecords(wholeNumbers(d.Frontmatter.Decorations)), names
	}
	return frontpage.PreviewDecorationRecords(wholeNumbers(d.PageDecorations)), names
}

// foldNotice is a notice as its glyphs spell it: without spaces and hyphens, the letters of a logo in either case.
func foldNotice(text string) []rune {
	folded := []rune(withoutHyphens(string(normalized(text))))
	for at, r := range folded {
		folded[at] = unicode.ToLower(r)
	}
	return folded
}

// openGlyphs are the glyphs of the first page, one after the other and none of them the text's, that spell the words;
// none where no such glyphs spell them exactly.
func (t *tagger) openGlyphs(words []rune) []int {
	var spelled []rune
	var of, open []int // the glyph of each character; the glyphs
	for index, glyph := range t.painted[noticePage] {
		if t.binding.leafOf[glyphRef{noticePage, index}] != "" {
			continue
		}
		open = append(open, index)
		for _, r := range foldNotice(glyph.text) {
			spelled, of = append(spelled, r), append(of, index)
		}
	}
	for at := 0; len(words) > 0 && at+len(words) <= len(spelled); at++ {
		if slices.Equal(spelled[at:at+len(words)], words) {
			first, last := of[at], of[at+len(words)-1] // with the hyphens between them
			return slices.DeleteFunc(open, func(index int) bool { return index < first || index > last })
		}
	}
	return nil
}

// printedCase is a notice with its letters as the glyphs print them: the web page writes the logo of LaTeX as a word.
func (t *tagger) printedCase(notice string, glyphs []int) string {
	var printed []rune
	for _, glyph := range glyphs {
		printed = append(printed, []rune(withoutHyphens(string(normalized(t.painted[noticePage][glyph].text))))...)
	}
	cased, at := []rune(notice), 0
	for index, r := range cased {
		size := len(foldNotice(string(r)))
		if size == 1 && at < len(printed) && unicode.ToLower(printed[at]) == unicode.ToLower(r) {
			cased[index] = printed[at]
		}
		at += size
	}
	return string(cased)
}

// joinBadges gives a link of the first page that has no words the Link of a notice that leads there: the badge of a licence
// is linked as the sentence beside it is, and would be a link without words at the document's end.
func (t *tagger) joinBadges() {
	pages := t.file.pages()
	if len(pages) < noticePage {
		return
	}
	annots := t.file.array(pages[noticePage-1].dict["/Annots"])
	for _, value := range annots {
		ref := textOf(value)
		annot := t.file.refDict(ref)
		if annot == nil || t.linkElements[ref] != nil || annot.text("/Subtype") != "/Link" {
			continue
		}
		at := slices.IndexFunc(annots, func(other pdfValue) bool {
			element := t.linkElements[textOf(other)]
			return element != nil && strings.HasPrefix(element.leaf, noticeLeaf) && t.file.sameTarget(annot, t.file.refDict(textOf(other)))
		})
		if at >= 0 {
			t.linkElements[ref] = t.linkElements[textOf(annots[at])]
		}
	}
}
