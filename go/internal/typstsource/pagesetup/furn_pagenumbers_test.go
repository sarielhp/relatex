package pagesetup

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestPageNumbersRomanToArabicReset(t *testing.T) {
	pageNumbers := map[int64]string{1: "i", 2: "ii", 3: "1", 4: "2", 5: "3", 6: "4"}
	offset, ok := arabicFolioOffset(pageNumbers)
	if !ok || offset != -2 {
		t.Fatalf("arabicFolioOffset = (%d, %v), want (-2, true)", offset, ok)
	}
	if start := mainMatterStartWithNumbers(nil, pageNumbers); start != 3 {
		t.Fatalf("mainMatterStartWithNumbers = %d, want 3", start)
	}
	pages := []LayoutPage{
		furnPageOf(append(furnBodyLines(100, 40), furnWords(720, 300, "i"))),
		furnPageOf(append(furnBodyLines(100, 40), furnWords(720, 300, "ii"))),
	}
	for arabic := 1; arabic <= 4; arabic++ {
		words := articleFoot(4)(arabic)
		x0 := 54.0
		if (arabic+2)%2 == 1 {
			x0 = 558 - 36*float64(len(words)) + 6
		}
		pages = append(pages, furnPageOf(append(furnBodyLines(100, 40), furnWords(720, x0, words...))))
	}
	pattern := furnitureFromPagesWithNumbers(pages, furnSetup(), nil, 0, pageNumbers, nil)
	if pattern.offset != -2 {
		t.Fatalf("pattern.offset = %d, want -2", pattern.offset)
	}
	got := pattern.bandExpr("foot")
	want := "#context { let n = here().page() + (-2); if n > 0 [Article number, page #{str(n)} of #{str(counter(page).final().first() + (-2))}] }"
	if !strings.Contains(got, want) {
		t.Fatalf("foot expr = %q, want it to contain %q", got, want)
	}
	if strings.Contains(got, "if here().page() == 1 { align(center)[") {
		t.Fatalf("roman page 1 should not be marked as an arabic folio: %q", got)
	}
}

func TestPageNumbersOfTotalWithoutDecorationRows(t *testing.T) {
	// Reproduces 20261213-t69-of-total-foot: fancyhdr "Article number, page N of M"
	// on every page including page 1, with exported PageNumbers and no decoration rows.
	pageNumbers := map[int64]string{1: "1", 2: "2", 3: "3", 4: "4", 5: "5", 6: "6"}
	pages := furnTotalPages(6, 0, articleFoot(6))
	pattern := furnitureFromPagesWithNumbers(pages, furnSetup(), nil, 0, pageNumbers, nil)
	want := "Article number, page #context counter(page).display() of #context counter(page).final().first()"
	got := pattern.bandExpr("foot")
	if !strings.Contains(got, want) {
		t.Fatalf("foot expr = %q, want it to contain %q", got, want)
	}
	if first := furnLinesExpr(pattern.byClass["first"]["foot"], pattern.body, pattern.offset); !strings.Contains(first, want) {
		t.Fatalf("first foot = %q, want it to contain %q", first, want)
	}
}

func TestPageNumbersVolumeOffsetOfTotal(t *testing.T) {
	pageNumbers := map[int64]string{1: "215", 2: "216", 3: "217", 4: "218", 5: "219"}
	pages := furnTotalPages(5, 214, articleFoot(219))
	got := furnitureFromPagesWithNumbers(pages, furnSetup(), nil, 0, pageNumbers, nil).bandExpr("foot")
	want := "#context { let n = here().page() + (214); if n > 0 [Article number, page #{str(n)} of #{str(counter(page).final().first() + (214))}] }"
	if !strings.Contains(got, want) {
		t.Fatalf("foot expr = %q, want it to contain %q", got, want)
	}
}

func TestPageNumbersShortRomanPlusSingleArabic(t *testing.T) {
	pageNumbers := map[int64]string{1: "i", 2: "ii", 3: "1"}
	offset, ok := arabicFolioOffset(pageNumbers)
	if !ok || offset != -2 {
		t.Fatalf("arabicFolioOffset = (%d, %v), want (-2, true)", offset, ok)
	}
	if start := mainMatterStartWithNumbers(nil, pageNumbers); start != 3 {
		t.Fatalf("mainMatterStartWithNumbers = %d, want 3", start)
	}
	perPage := []map[string][]furnLine{
		{"foot": {{segments: []furnSegment{{words: []string{"i"}, folio: -1, class: "center"}}}}},
		{"foot": {{segments: []furnSegment{{words: []string{"ii"}, folio: -1, class: "center"}}}}},
		{"foot": {{segments: []furnSegment{{words: []string{"1"}, folio: -1, class: "center"}}}}},
	}
	if got := markFoliosWithNumbers(perPage, 0, 0, pageNumbers); got != -2 {
		t.Fatalf("offset = %d, want -2", got)
	}
	if perPage[0]["foot"][0].segments[0].folio != -1 || perPage[1]["foot"][0].segments[0].folio != -1 {
		t.Fatalf("roman pages should not be marked as arabic folios")
	}
	if perPage[2]["foot"][0].segments[0].folio != 0 {
		t.Fatalf("arabic page 3 should be marked as folio 0")
	}
}

func TestPageNumbersFallsBackForBeamerFrameNumbers(t *testing.T) {
	// Reproduces slides/0022: \thepage is 1..6, page 1 is plain, and footlines print
	// Beamer frame numbers 1/5..5/5 on physical pages 2..6 (offset -1).
	pageNumbers := map[int64]string{1: "1", 2: "2", 3: "3", 4: "4", 5: "5", 6: "6"}
	perPage := []map[string][]furnLine{
		{"foot": nil},
	}
	for frame := 1; frame <= 5; frame++ {
		seg := furnSegment{words: []string{strconv.Itoa(frame), "/", "5"}, folio: -1, class: "right"}
		perPage = append(perPage, map[string][]furnLine{"foot": {{segments: []furnSegment{seg}}}})
	}
	got := markFoliosWithNumbers(perPage, 6, 5, pageNumbers)
	if got != -1 {
		t.Fatalf("offset = %d, want -1 (fallback to frame numbers)", got)
	}
	if seg := perPage[1]["foot"][0].segments[0]; seg.folio != 0 || seg.total != 3 {
		t.Fatalf("page 2 segment = %+v, want folio=0 total=3", seg)
	}
}

func TestPageNumbersNilPreservesFallback(t *testing.T) {
	pages := furnTotalPages(5, 0, articleFoot(5))
	if got := furnitureFromPagesWithNumbers(pages, furnSetup(), nil, 0, nil, nil).bandExpr("foot"); !strings.Contains(got, "page #context counter(page).display() of") {
		t.Fatalf("foot expr with nil PageNumbers and lastPage=0 = %q, want the counted folio", got)
	}
}

func TestPageNumbersConflictingResetReturnsFalse(t *testing.T) {
	tied := map[int64]string{1: "1", 2: "2", 3: "1", 4: "2"}
	if _, ok := arabicFolioOffset(tied); ok {
		t.Fatalf("expected tied arabic resets to return ok=false")
	}
}

func TestDerivePageSetupUsesDocumentPageNumbers(t *testing.T) {
	doc := &paperdoc.Document{PageNumbers: map[int64]string{1: "1", 2: "2", 3: "3", 4: "4", 5: "5"}}
	pages := furnTotalPages(5, 0, articleFoot(5))
	setup := DerivePageSetup(doc, LayoutData{First: pages})
	want := "Article number, page #context counter(page).display() of #context counter(page).final().first()"
	if !strings.Contains(setup.footerExpr, want) {
		t.Fatalf("DerivePageSetup footerExpr = %q, want it to contain %q", setup.footerExpr, want)
	}
}
