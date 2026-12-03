package split

import (
	"strings"
	"testing"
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
