package split

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// ContentsName is the contents page, the entry of a split book.
const ContentsName = "index.html"

// namer gives the units their file names: front.html, part-N.html, chapter-NN.html for a numbered
// chapter, appendix-x.html for a lettered one, and a name from the title for the others
// (preface.html, bibliography.html), each name once.
type namer struct {
	taken map[string]bool
	parts int
	// printed are the numbers the collector saw the headings print, by node id (printedNumbers).
	printed map[string]string
}

func newNamer(printed map[string]string) *namer {
	return &namer{taken: map[string]bool{ContentsName: true}, printed: printed}
}

func (n *namer) name(p *piece) (name, title string) {
	switch p.kind {
	case "front":
		return n.unique("front"), "Front matter"
	case "part":
		n.parts++
		return n.unique(fmt.Sprintf("part-%d", n.parts)), headingTitle(p.part, "Part "+strconv.Itoa(n.parts), (*pagetree.Node).HeadingText)
	}
	section := p.content[0]
	for _, candidate := range p.content {
		if candidate.Name == "section" {
			section = candidate
			break
		}
	}
	headings := leadingHeadings(section)
	title = headingTitle(section, "Untitled", (*pagetree.Node).HeadingText)
	if len(headings) == 0 {
		return n.unique(slug(title)), title
	}
	number := paperdoc.ChapterNumber(n.numberText(headings[0]))
	switch {
	case paperdoc.IsChapterDigits(number):
		value, _ := strconv.Atoi(number)
		return n.unique(fmt.Sprintf("chapter-%02d", value)), title
	case paperdoc.IsChapterLetter(number):
		return n.unique("appendix-" + strings.ToLower(number)), title
	}
	// Existing URLs are based on printed text. A new or edited alternative
	// may change the navigation label without renaming the chapter.
	printedTitle := headingTitle(section, "Untitled", (*pagetree.Node).TextContent)
	return n.unique(slug(printedTitle)), title
}

// numberText is what a unit's first heading is read for its number: the number the collector saw the heading print
// where it observed one ("Chapter 1", "1"; "" for an unnumbered chapter, which is named by its title), else the
// heading's text, the frozen legacy reading.
func (n *namer) numberText(heading *pagetree.Node) string {
	id, _ := heading.Attr("id")
	if printed, observed := n.printed[id]; observed {
		return printed
	}
	return heading.TextContent()
}

func (n *namer) unique(stem string) string {
	name := stem + ".html"
	for count := 2; n.taken[name]; count++ {
		name = fmt.Sprintf("%s-%d.html", stem, count)
	}
	n.taken[name] = true
	return name
}

// headingTitle is the text of the headings a section opens with, or the fallback.
func headingTitle(section *pagetree.Node, fallback string, wording func(*pagetree.Node) string) string {
	var words []string
	for _, heading := range leadingHeadings(section) {
		words = append(words, strings.Fields(wording(heading))...)
	}
	if len(words) == 0 {
		return fallback
	}
	return strings.Join(words, " ")
}

// ownFiles are the files beside the chapters: the contents page, the navigation of the EPUB package and the export's report.
var ownFiles = map[string]bool{"index": true, "nav": true, "accessibility": true}

// slug is a file stem from a title: lower-case ASCII letters and digits joined by hyphens, at most
// about forty characters; "section" when nothing is left.
func slug(title string) string {
	var words []string
	length := 0
	for _, word := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		if length > 0 && length+len(word) > 40 {
			break
		}
		words = append(words, word)
		length += len(word) + 1
	}
	if len(words) == 0 {
		return "section"
	}
	stem := strings.Join(words, "-")
	if ownFiles[stem] {
		stem = "book-" + stem
	}
	return stem
}
