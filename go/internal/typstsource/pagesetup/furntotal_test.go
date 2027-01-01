package pagesetup

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// furnTotalPages is count pages of body text, each with a foot line built by foot from
// the page's printed folio (offset plus the page number): right on odd pages, left on
// even ones (fancyhdr's RO,LE).
func furnTotalPages(count, offset int, foot func(folio int) []string) []LayoutPage {
	pages := []LayoutPage{}
	for page := 1; page <= count; page++ {
		x0 := 54.0
		if page%2 == 1 {
			x0 = 558 - 36*float64(len(foot(page+offset))) + 6
		}
		lines := append(furnBodyLines(100, 40), furnWords(720, x0, foot(page+offset)...))
		pages = append(pages, furnPageOf(lines))
	}
	return pages
}

// articleFoot is aa.cls's foot "Article number, page N of M".
func articleFoot(total int) func(int) []string {
	return func(folio int) []string {
		return []string{"Article", "number,", "page", strconv.Itoa(folio), "of", strconv.Itoa(total)}
	}
}

func TestArticleNumberFootPrintsWhole(t *testing.T) {
	pages := furnTotalPages(5, 0, articleFoot(5))
	pattern := furnitureFromPages(pages, furnSetup(), nil, 5)
	text := "Article number, page #context counter(page).display() of #context counter(page).final().first()"
	want := "context if here().page() == 1 { align(right)[" + text + "] } else if calc.odd(here().page()) { align(right)[" +
		text + "] } else { align(left)[" + text + "] }"
	if got := pattern.bandExpr("foot"); got != want {
		t.Errorf("foot expr = %q, want %q", got, want)
	}
}

func TestArticleNumberFootWithoutRecord(t *testing.T) {
	// Without a last page the folio is the word that counts the pages (furncounted.go).
	pages := furnTotalPages(5, 0, articleFoot(5))
	want := "[Article number, page #context counter(page).display() of #context counter(page).final().first()]"
	if got := furnitureFromPages(pages, furnSetup(), nil, 0).bandExpr("foot"); !strings.Contains(got, want) {
		t.Errorf("foot expr without a record = %q, want %q", got, want)
	}
}

func TestFolioOfOtherNumberPrintsThePageCount(t *testing.T) {
	// "3 of 7" in a document whose last recorded page is 5: the page count of an earlier LaTeX run,
	// printed as Typst's own count, with a record as without one.
	foot := func(folio int) []string { return []string{strconv.Itoa(folio), "of", "7"} }
	pages := furnTotalPages(5, 0, foot)
	without := furnitureFromPages(pages, furnSetup(), nil, 0).bandExpr("foot")
	with := furnitureFromPages(pages, furnSetup(), nil, 5).bandExpr("foot")
	if with != without || !strings.Contains(with, "counter(page).display() of #context counter(page).final().first()") {
		t.Errorf("foot expr = %q, want the folio and the page count, as without a record: %q", with, without)
	}
}

func TestFolioOfTotalShortSegment(t *testing.T) {
	foot := func(folio int) []string { return []string{strconv.Itoa(folio), "of", "5"} }
	pages := furnTotalPages(5, 0, foot)
	got := furnitureFromPages(pages, furnSetup(), nil, 5).bandExpr("foot")
	if !strings.Contains(got, "align(right)[#context counter(page).display() of #context counter(page).final().first()]") {
		t.Errorf("foot expr = %q, want the folio of the final page counter", got)
	}
}

func TestFolioOfTotalWithOffset(t *testing.T) {
	// A volume starting at page 11: the folio prints as the physical page plus 10, and so
	// does the total.
	pages := furnTotalPages(5, 10, articleFoot(15))
	got := furnitureFromPages(pages, furnSetup(), nil, 5).bandExpr("foot")
	want := "#context { let n = here().page() + (10); if n > 0 [Article number, page #{str(n)} of " +
		"#{str(counter(page).final().first() + (10))}] }"
	if !strings.Contains(got, want) {
		t.Errorf("foot expr = %q, want it to hold %q", got, want)
	}
}

func TestFolioOfStaleTotalPrintsThePageCount(t *testing.T) {
	// LaTeX printed a stale total (4 on a 5-page document, as papers2/0414 printed 21 on
	// its 22 pages): the line prints whole, with Typst's page count.
	pages := furnTotalPages(5, 0, articleFoot(4))
	if got := furnitureFromPages(pages, furnSetup(), nil, 5).bandExpr("foot"); !strings.Contains(got, "page #context counter(page).display() of #context counter(page).final().first()") {
		t.Errorf("foot expr = %q, want the page count", got)
	}
}

func TestFurnRecordLastPage(t *testing.T) {
	if got := furnRecordLastPage(furnRecord{1: {"a"}, 7: {"b"}, 3: {"c"}}); got != 7 {
		t.Errorf("last page = %d, want 7", got)
	}
	if got := furnRecordLastPage(nil); got != 0 {
		t.Errorf("last page of no record = %d, want 0", got)
	}
}

// furnRightFootPages is count pages with foot(folio) set at the right on every page (a
// one-sided article's fancyfoot[RO,LE]).
func furnRightFootPages(count int, foot func(folio int) []string) []LayoutPage {
	pages := []LayoutPage{}
	for page := 1; page <= count; page++ {
		words := foot(page)
		lines := append(furnBodyLines(100, 40), furnWords(720, 558-36*float64(len(words))+6, words...))
		pages = append(pages, furnPageOf(lines))
	}
	return pages
}

func TestShortDocumentTotalFootPrintsWhole(t *testing.T) {
	// Three pages: the odd and even classes hold one page each and fall back to the later
	// pages, which carry the same line.
	pattern := furnitureFromPages(furnRightFootPages(3, articleFoot(3)), furnSetup(), nil, 3)
	want := "align(right)[Article number, page #context counter(page).display() of #context counter(page).final().first()]"
	if got := pattern.bandExpr("foot"); got != want {
		t.Errorf("foot expr = %q, want %q", got, want)
	}
}

func TestShortDocumentDifferingFootKeepsFolio(t *testing.T) {
	// The later pages' words differ: the bare folio, as without a total.
	foot := func(folio int) []string {
		word := "Article"
		if folio == 3 {
			word = "Letter"
		}
		return []string{word, "number,", "page", strconv.Itoa(folio), "of", "3"}
	}
	got := furnitureFromPages(furnRightFootPages(3, foot), furnSetup(), nil, 3).bandExpr("foot")
	if strings.Contains(got, "final") || strings.Contains(got, "Article") {
		t.Errorf("foot expr = %q, want the bare folio", got)
	}
}

func TestShortDocumentStaleTotal(t *testing.T) {
	foot := func(folio int) []string { return []string{strconv.Itoa(folio), "of", "7"} }
	got := furnitureFromPages(furnRightFootPages(3, foot), furnSetup(), nil, 3).bandExpr("foot")
	if want := "align(right)[#context counter(page).display() of #context counter(page).final().first()]"; got != want {
		t.Errorf("foot expr = %q, want %q", got, want)
	}
}

// A compound "N/M" foot word is the folio and page total, right on odd and left on even.
func TestCompoundFolioTotalFootAndParity(t *testing.T) {
	pages := []LayoutPage{furnPageOf(furnBodyLines(100, 40))}
	for page := 2; page <= 5; page++ {
		x0 := 54.0
		if page%2 == 1 {
			x0 = 528
		}
		lines := append(furnBodyLines(100, 40), furnWords(720, x0, strconv.Itoa(page)+"/5"))
		pages = append(pages, furnPageOf(lines))
	}
	pattern := furnitureFromPages(pages, furnSetup(), nil, 5)
	wantText := `[#context counter(page).display()/#context counter(page).final().first()]`
	if got, want := furnLinesExpr(pattern.byClass["odd"]["foot"], pattern.body, 0), "align(right)"+wantText; got != want {
		t.Errorf("odd foot = %q, want %q", got, want)
	}
	if got, want := furnLinesExpr(pattern.byClass["even"]["foot"], pattern.body, 0), "align(left)"+wantText; got != want {
		t.Errorf("even foot = %q, want %q", got, want)
	}
	if got := pattern.bandExpr("foot"); !strings.Contains(got, "calc.odd(here().page())") {
		t.Errorf("foot expr = %q, want the two alternating slots", got)
	}
}

// The recorded run's style (size and weight) is emitted with the foot, per class; a
// generic family Typst lacks (sans-serif) is inherited, not emitted.
func TestRecordedFootStyle(t *testing.T) {
	pages := []LayoutPage{furnPageOf(furnBodyLines(100, 40))}
	rows := []frontpage.Decoration{}
	for page := 2; page <= 5; page++ {
		text := strconv.Itoa(page) + "/5"
		x0 := 54.0
		if page%2 == 1 {
			x0 = 528
		}
		pages = append(pages, furnPageOf(append(furnBodyLines(100, 40), furnWords(720, x0, text))))
		rows = append(rows, frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource, Text: text,
			HasRuns: true, Runs: []frontpage.DecorationRun{{Text: text, HasStyle: true,
				Style: &stylemodel.Style{SizeSP: 589824, Family: "lmss", Generic: "sans-serif", Series: "bx", Shape: "n"}}}})
	}
	setup := DerivePageSetup(&paperdoc.Document{PageDecorations: rows}, LayoutData{First: pages})
	right := `text(size: 8.97pt, weight: 700)[#align(right)[#context counter(page).display()/#context counter(page).final().first()]]`
	left := `text(size: 8.97pt, weight: 700)[#align(left)[#context counter(page).display()/#context counter(page).final().first()]]`
	want := "context if here().page() == 1 { none } else if calc.odd(here().page()) { " + right + " } else { " + left + " }"
	if setup.footerExpr != want {
		t.Errorf("footer = %q, want %q", setup.footerExpr, want)
	}
}

// Recorded families map only to fonts the Typst writer uses; the "unknown" sentinel and a
// raw NFSS family are inherited, never emitted.
func TestRecordedFootFontMapping(t *testing.T) {
	for _, test := range []struct {
		name, family, generic string
		want                  string
	}{
		{"unknown", "lmss", "unknown", ""},
		{"raw NFSS", "lmss", "", ""},
		{"monospace", "lmtt", "monospace", `font: "DejaVu Sans Mono", `},
	} {
		t.Run(test.name, func(t *testing.T) {
			pages := []LayoutPage{furnPageOf(furnBodyLines(100, 40))}
			rows := []frontpage.Decoration{}
			for page := 2; page <= 5; page++ {
				text := strconv.Itoa(page) + "/5"
				pages = append(pages, furnPageOf(append(furnBodyLines(100, 40), furnWords(720, 528, text))))
				rows = append(rows, frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource, Text: text,
					HasRuns: true, Runs: []frontpage.DecorationRun{{Text: text, HasStyle: true,
						Style: &stylemodel.Style{SizeSP: 589824, Family: test.family, Generic: test.generic, Series: "bx", Shape: "n"}}}})
			}
			setup := DerivePageSetup(&paperdoc.Document{PageDecorations: rows}, LayoutData{First: pages})
			style := `text(size: 8.97pt, ` + test.want + `weight: 700)`
			if !strings.Contains(setup.footerExpr, style) {
				t.Errorf("footer = %q, want style %q", setup.footerExpr, style)
			}
			if test.want == "" && strings.Contains(setup.footerExpr, "font:") ||
				test.want == "" && strings.Contains(setup.footerExpr, test.family) {
				t.Errorf("footer = %q, want no recorded family", setup.footerExpr)
			}
		})
	}
}

// A compound word's sides must be bare digit runs: inner punctuation is a near miss.
func TestCompoundFolioRejectsInnerPunctuation(t *testing.T) {
	for _, word := range []string{"2/6", "(2/6)", "2/6."} {
		if _, _, _, folio, total, ok := furnCompoundParts(word); !ok || folio != 2 || total != 6 {
			t.Errorf("furnCompoundParts(%q) = %d/%d, %v; want 2/6, true", word, folio, total, ok)
		}
	}
	for _, word := range []string{"2,/6", "2/(6)", "2/,6", "2//6", "/6", "2/"} {
		if _, _, _, _, _, ok := furnCompoundParts(word); ok {
			t.Errorf("furnCompoundParts(%q) accepted a near miss", word)
		}
	}
}

// A recorded document with no foot records no footer, not an empty one.
func TestRecordedNoFootPrintsNothing(t *testing.T) {
	pages := []LayoutPage{}
	rows := []frontpage.Decoration{}
	for page := 1; page <= 5; page++ {
		pages = append(pages, furnPageOf(append([][]furnSpecWord{furnWords(70, 54, "Running", "Head")}, furnBodyLines(100, 40)...)))
		rows = append(rows, frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource, Text: "Running Head"})
	}
	setup := DerivePageSetup(&paperdoc.Document{PageDecorations: rows}, LayoutData{First: pages})
	if setup.footerExpr != "" {
		t.Errorf("footer expr = %q, want none", setup.footerExpr)
	}
	for _, line := range setup.PageLines() {
		if strings.Contains(line, "footer:") {
			t.Errorf("page line = %q, want no footer argument", line)
		}
	}
}

func TestLoneOddPageAlternatingSidesKeepsFolio(t *testing.T) {
	// Four pages, right on odd and left on even: the lone odd page 3 falls back to the later
	// pages 2-4, whose sides differ, so it prints the bare folio.
	pattern := furnitureFromPages(furnTotalPages(4, 0, articleFoot(4)), furnSetup(), nil, 4)
	if odd := furnLinesExpr(pattern.byClass["odd"]["foot"], pattern.body, 0); strings.Contains(odd, "final") {
		t.Errorf("odd foot = %q, want the bare folio", odd)
	}
	if even := furnLinesExpr(pattern.byClass["even"]["foot"], pattern.body, 0); !strings.Contains(even, "align(left)[Article number") {
		t.Errorf("even foot = %q, want the whole line on the left", even)
	}
}

// "Spin 1/2" on page 1 is a fraction: a total that is not the document's needs two pages that count (Codex's review of 2026-12-29).
func TestAFractionIsNoPageOfTwo(t *testing.T) {
	refs := []furnSegRef{{0, &furnSegment{words: []string{"Spin", "1/2"}, folio: -1}}, {1, &furnSegment{words: []string{"Spin", "1/2"}, folio: -1}}}
	totals := furnTotalsOf(refs, 0, 9, 0)
	furnMarkSegment(refs[0].segment, 0, 0, totals)
	if totals.counting || refs[0].segment.words[1] != "1/2" || refs[0].segment.folio != -1 {
		t.Errorf("counting %v, segment %+v", totals.counting, *refs[0].segment)
	}
	refs[1].segment.words[1] = "2/2"
	if !furnTotalsOf(refs, 0, 9, 0).counting {
		t.Error("two pages that count, and none found")
	}
}

// The number behind a page number is the total only where "of" or a stroke joins the two: "Page 3 Revision 5" is a revision.
func TestAnotherNumberIsNoTotal(t *testing.T) {
	for text, want := range map[string]int{"3 of 5": 2, "3 / 5": 2, "3 out of 5": 3, "3 5": 1, "3 Revision 5": -1, "3 of Section 5": -1} {
		segment := &furnSegment{words: strings.Fields(text)}
		if got := furnTotalAfter(segment, 0, 5); got != want {
			t.Errorf("%s: %d, want %d", text, got, want)
		}
	}
}
