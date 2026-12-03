package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// pageEvidenceFixture: a theorem set on physical page 3 (printed "1", after two front-matter
// pages i and ii) and the book's \HLinkPage use: \hyperref (reference 1) printing "Theorem 1.2"
// and, in a formula, "p" with the \pageref (reference 2) printing the page.
func pageEvidenceFixture(pagePrinted string) (*Evidence, *Span, *Span, *Span) {
	references := omap.New[any, *ReferenceRecord]()
	references.Set(int64(1), &ReferenceRecord{Target: "theo:a", Selector: `\hyperref`})
	references.Set(int64(2), &ReferenceRecord{Target: "theo:a", Selector: pageSelector})
	records := []map[string]any{
		{"kind": "page", "type": "number", "page": int64(1), "printed": "i"},
		{"kind": "page", "type": "number", "page": int64(2), "printed": "ii"},
		{"kind": "page", "type": "number", "page": int64(3), "printed": "1"},
	}
	use := &Span{Type: "reference", ID: "r1", Reference: int64(1), Text: " Theorem 1.2", HasText: true, Target: "theo:a"}
	piece := &Span{Type: "reference", ID: "r2", Reference: int64(1), Text: "p", HasText: true, Target: "theo:a"}
	page := &Span{Type: "reference", ID: "r3", Reference: int64(2), Text: pagePrinted, HasText: true, Target: "theo:a"}
	e := &Evidence{
		references:   references,
		printedPages: printedPagesFromRecords(records),
		targets:      []*Target{{Label: "theo:a", Number: "1.2", Block: "b1", Anchor: "theorem.1.2"}},
		blocks: []*Block{
			{ID: "b1", Pages: []any{int64(3)}, Content: []*Span{{Type: "text", Text: "Theorem 1.2. A statement.", HasText: true}}},
			{ID: "b2", Pages: []any{int64(1)}, Content: []*Span{use}},
		},
		mathReferences: []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{piece, page}}},
	}
	return e, use, piece, page
}

// TestPageReferenceLinksToTheElementOnThePrintedPage: \pageref printing the printed number of
// the page its label's element is set on links to that element; the \hyperref text running into
// the formula is one use, linked by its piece outside the formula, its "p" left unlinked.
func TestPageReferenceLinksToTheElementOnThePrintedPage(t *testing.T) {
	e, use, piece, page := pageEvidenceFixture("1")
	e.resolveReferences()
	if len(e.diagnostics) != 0 {
		t.Fatalf("diagnostics %v", e.diagnostics)
	}
	if page.TargetBlock != "b1" || use.TargetBlock != "b1" {
		t.Errorf("page %+v use %+v", page, use)
	}
	if !unlinked(piece) {
		t.Errorf("formula piece %+v", piece)
	}
}

// TestPageReferenceOnAnotherOrUnknownPageIsADiagnostic: a page that is not the element's, the
// physical page index instead of the printed number, or a stream without printed pages is no
// silent pass: the use is a diagnostic and prints unlinked.
func TestPageReferenceOnAnotherOrUnknownPageIsADiagnostic(t *testing.T) {
	for _, printed := range []string{"2", "3", "ii", ""} {
		e, _, _, page := pageEvidenceFixture(printed)
		e.resolveReferences()
		if !unlinked(page) || len(e.diagnostics) != 1 || e.diagnostics[0].Code != "unverified_page_reference" {
			t.Errorf("%q: page %+v diagnostics %v", printed, page, e.diagnostics)
		}
	}
	e, _, _, page := pageEvidenceFixture("1")
	e.printedPages = nil
	e.resolveReferences()
	if !unlinked(page) || len(e.diagnostics) != 1 || e.diagnostics[0].Code != "unverified_page_reference" {
		t.Errorf("no printed pages: page %+v diagnostics %v", page, e.diagnostics)
	}
}

// TestPrintedPagesRejectsARepeatedOrMalformedPage: one printed number per shipped page.
func TestPrintedPagesRejectsARepeatedOrMalformedPage(t *testing.T) {
	repeated := []map[string]any{
		{"kind": "page", "type": "number", "page": int64(1), "printed": "1"},
		{"kind": "page", "type": "number", "page": int64(1), "printed": "2"},
	}
	if printedPagesFromRecords(repeated) != nil {
		t.Error("a page printed twice")
	}
	if printedPagesFromRecords([]map[string]any{{"kind": "page", "type": "number", "page": int64(1)}}) != nil {
		t.Error("a page without its printed number")
	}
}

// TestNamedPageReferenceEndsWithThePage: \autopageref prints "page 7"; \pageref prints "7" alone.
func TestNamedPageReferenceEndsWithThePage(t *testing.T) {
	pages := []any{"7", "xii"}
	for _, test := range []struct {
		printed string
		named   bool
		want    bool
	}{{"page 7", true, true}, {"7", true, true}, {"page xii", true, true}, {"page 7", false, false},
		{"page 17", true, false}, {"page7", true, false}, {"page 8", true, false}, {"7", false, true}} {
		if got := printsPage(test.printed, pages, test.named); got != test.want {
			t.Errorf("%q named %v: %v, want %v", test.printed, test.named, got, test.want)
		}
	}
}
