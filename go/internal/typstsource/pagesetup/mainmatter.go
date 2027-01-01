package pagesetup

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Where a book's main matter begins: its pages are numbered from 1 again behind a front matter that Typst sets on another number of pages
// than LaTeX. The numbers count from the heading that opens it.

// mainHeading is the heading of a chapter or a part that opens the page numbered 1, "" when another block does or no page before it has
// another number.
func mainHeading(document *paperdoc.Document, printed *PrintedPages, offset int) string {
	if offset >= 0 || document == nil {
		return ""
	}
	for _, id := range document.MainBlockOrder {
		pages := printed.Of(id)
		if len(pages) == 0 || pages[0] < 1-offset {
			continue
		}
		if node := document.Nodes[id]; pages[0] == 1-offset && opensPages(node) {
			return id
		}
		break
	}
	return ""
}

// opensPages tells whether the block is the heading of a chapter or a part.
func opensPages(node *paperdoc.Node) bool {
	if node == nil || node.Type != "heading" || node.Semantics == nil || node.Semantics.Counter == nil {
		return false
	}
	return *node.Semantics.Counter == "chapter" || *node.Semantics.Counter == "part"
}

// fixedShift is what is added to a page's place in the document for its number.
func fixedShift(offset int) string { return "(" + strconv.Itoa(offset) + ")" }

// MainMark is the mark behind the page break of the heading that opens the main matter.
const MainMark = "#metadata(none) <ltd-main>"

// FolioShift is fixedShift for this document: counted from the main matter's first page where a heading opens it.
func (s PageSetup) FolioShift() string {
	if s.MainHeading == "" {
		return fixedShift(s.FolioOffset)
	}
	return "(query(<ltd-main>).map(m => 1 - m.location().page()) + (" + strconv.Itoa(s.FolioOffset) + ",)).first()"
}

// countFromMain lets the numbers in the heads and feet count from the main matter's first page.
func countFromMain(s *PageSetup, document *paperdoc.Document, printed *PrintedPages) {
	if s.MainHeading = mainHeading(document, printed, s.FolioOffset); s.MainHeading == "" {
		return
	}
	bands := []*string{&s.headerExpr, &s.footerExpr}
	if s.Heads != nil {
		bands = append(bands, &s.Heads.header, &s.Heads.footer)
	}
	for _, band := range bands {
		*band = strings.ReplaceAll(*band, " + "+fixedShift(s.FolioOffset), " + "+s.FolioShift())
	}
}

// furniturePages are the pages whose heads and feet are read: the document's first part. A part of front matter only (title, contents) has
// no page of the main matter to read them from: its pages follow then, each at its place in the document, so that the parity and the
// sequence of the numbers stay (books/0003, ten pages of contents before page 1). Without a record the front matter is left blank.
func furniturePages(first, main []LayoutPage, mainStart int, recorded bool) []LayoutPage {
	if count := len(first); count >= 3 && (count >= mainStart+2 || count >= mainStart-1+len(main)) {
		return first
	}
	pages := make([]LayoutPage, mainStart-1+len(main))
	if recorded {
		copy(pages[:mainStart-1], first)
	}
	copy(pages[mainStart-1:], main)
	return pages
}

// Decorated tells whether LaTeX printed a head or a foot on the page.
func Decorated(document *paperdoc.Document, page int) bool {
	return len(furnRecordOf(documentDecorations(document))[page]) > 0
}
