package split

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// TestStandardClassChapterNames: the book class prints "Chapter 1" above the title and
// "Appendix A" above an appendix's; the files are chapter-01.html and appendix-a.html.
func TestStandardClassChapterNames(t *testing.T) {
	page := strings.NewReplacer(`<h2 id="h2a"> 1 </h2>`, `<h2 id="h2a">Chapter 1</h2>`,
		`<h2 id="h3a">2</h2>`, `<h2 id="h3a">Appendix A</h2>`).Replace(bookPage)
	files, reason := Write(bookDocument(bookCounters), page)
	if files == nil {
		t.Fatalf("no split: %s", reason)
	}
	if files[4].Name != "chapter-01.html" || files[5].Name != "appendix-a.html" {
		t.Errorf("files %s and %s", files[4].Name, files[5].Name)
	}
}

// The heading-number switch: a chapter whose number the collector saw print is named by that number, not by its
// heading's text ("Appendix A" printed above a heading that reads "2"); a chapter observed unnumbered is named by its
// title. Without a printed number the heading's text is read, as in TestWriteSplitsABookByChapter.
func TestChapterNamesUseThePrintedNumber(t *testing.T) {
	document := bookDocument(bookCounters)
	nodes := document["nodes"].(map[string]any)
	nodes["h2a"].(map[string]any)["semantics"].(map[string]any)["printed_number"] = ""
	nodes["h3a"].(map[string]any)["semantics"].(map[string]any)["printed_number"] = "Appendix A"
	files, reason := Write(document, bookPage)
	if files == nil {
		t.Fatalf("no split: %s", reason)
	}
	if files[4].Name != "1-grids.html" || files[5].Name != "appendix-a.html" {
		t.Errorf("files %s and %s", files[4].Name, files[5].Name)
	}
}

// "Nav" and "Accessibility" are chapters like others: their files are not the package's navigation nor the export's report.
func TestAChapterNamedLikeAnotherFile(t *testing.T) {
	for title, want := range map[string]string{"Nav": "book-nav", "Accessibility": "book-accessibility", "Index": "book-index", "Navigation": "navigation"} {
		if got := slug(title); got != want {
			t.Errorf("%s: %s, want %s", title, got, want)
		}
	}
}

// A margin note on a part's title page has the part as its section, and goes in its file.
func TestANoteOfAPartStaysWithIt(t *testing.T) {
	element := func(name, id string, children ...*pagetree.Node) *pagetree.Node {
		return &pagetree.Node{Name: name, Attrs: []pagetree.Attribute{{Name: "id", Value: id}}, Children: children}
	}
	part := element("section", "part")
	pieces := []*piece{{kind: "chapter", content: []*pagetree.Node{element("section", "first")}}, {kind: "part", part: part},
		{kind: "chapter", part: part, content: []*pagetree.Node{element("section", "last")}}}
	notes := []*pagetree.Node{element("aside", "n1"), element("aside", "n2")}
	assigned := assignNotes(pieces, notes, map[string]string{"n1": "part", "n2": "last"})
	if len(assigned[0]) != 0 || len(assigned[1]) != 1 || len(assigned[2]) != 1 {
		t.Errorf("notes by file: %v", assigned)
	}
}
