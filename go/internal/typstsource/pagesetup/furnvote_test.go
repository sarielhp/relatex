package pagesetup

import (
	"fmt"
	"strings"
	"testing"
)

// namedHeads is the head expression after page 1 of a document whose layout part has eight pages headed by the first chapter, and
// whose record has a head for every one of its pages: name gives a page's.
func namedHeads(recorded int, name func(page int) string) string {
	head := func(page int) []string { return []string{"Chapter", name(page)} }
	pages := furnWordHeadPages(8, func(page int) []string { return append([]string{fmt.Sprint(page)}, head(page)...) })
	record := furnRecord{}
	for page := 1; page <= recorded; page++ {
		record[page] = []string{fmt.Sprintf("%d Chapter %s", page, name(page))}
	}
	pattern := furnitureFromPages(pages, furnSetup(), furnRecordedPages(pages, record, nil), recorded)
	expr := pattern.heldToRecord(record).bandExpr("head")
	return expr[strings.Index(expr, "else")+1:]
}

// The pages read in the layout all carry the first chapter's name; it prints only when most of the recorded pages do.
func TestHeadHeldToTheWholeRecord(t *testing.T) {
	chapters := func(page int) string { return []string{"One", "Two", "Three", "Four"}[min((page-1)/10, 3)] }
	if got := namedHeads(40, chapters); strings.Contains(got, "One") || !strings.Contains(got, "counter(page)") {
		t.Errorf("a head of changing chapters = %s, want the folio alone", got)
	}
	if got := namedHeads(12, chapters); !strings.Contains(got, "Chapter One") {
		t.Errorf("a head of one chapter = %s, want its name", got)
	}
}

// A folio that is recorded and not found in the layout counts for the place where the class's other pages have it.
func TestUnplacedFolioCounts(t *testing.T) {
	pages := []LayoutPage{}
	record := furnRecord{}
	for page := 1; page <= 7; page++ {
		lines := furnBodyLines(100, 40)
		row := fmt.Sprint(page)
		switch page {
		case 3:
			lines = append(lines, furnWords(50, 54, "label", row, "label"))
		case 7:
			row = "1"
			lines = append(lines, furnWords(50, 54, row))
		default:
			lines = append(lines, furnWords(50, 54, row))
		}
		pages = append(pages, furnPageOf(lines))
		record[page] = []string{row}
	}
	odd := func() []furnLine {
		return furnitureFromPages(pages, furnSetup(), furnRecordedPages(pages, record, nil), 7).byClass["odd"]["head"]
	}
	if lines := odd(); len(lines) != 1 || lines[0].segments[0].class != "left" {
		t.Errorf("odd head = %+v, want the folio at the left", lines)
	}
	record[3] = []string{"Another head 3"}
	if lines := odd(); len(lines) != 0 {
		t.Errorf("odd head = %+v, want none: one page of three has the folio", lines)
	}
}

// The logo of a head is marked in the pattern and letters in the record.
func TestRecordedLineWithALogo(t *testing.T) {
	line := furnLine{segments: []furnSegment{{words: []string{"Nature", string(furnLatexMark), "template"}, folio: -1}}}
	if pages := []string{"2naturelatextemplate", "4naturelatextemplate"}; !line.recordedOn(pages) {
		t.Errorf("the line is not found on %q", pages)
	}
	if pages := []string{"2naturelatexstyle", "4naturelatexstyle"}; line.recordedOn(pages) {
		t.Errorf("the line is found on %q", pages)
	}
}
