package pagesetup

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// recordHeadPages is the case 20261215-furniture-gates in small: a two-line running head
// (tops 40 and 52, the second a body pitch below the first) whose first line holds as many
// words as a body line, a centred foot folio, and a body from y 75. Margin and percentile
// gates read the first head line as the block's top and cut the second line off.
func recordHeadPages() ([]LayoutPage, []frontpage.Decoration) {
	first := []string{"a", "be", "to", "in", "on", "at", "by", "do", "go", "he", "me", "my", "no"}
	second := []string{"Second", "line", "of", "the", "head"}
	pages := []LayoutPage{}
	rows := []frontpage.Decoration{}
	for page := 1; page <= 5; page++ {
		lines := [][]furnSpecWord{furnWords(40, 54, first...), furnWords(52, 54, second...)}
		lines = append(lines, furnBodyLines(75, 50)...)
		lines = append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
		for _, text := range []string{strings.Join(first, " "), strings.Join(second, " ") + " ", itoa(page)} {
			rows = append(rows, frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource, Text: text})
		}
	}
	return pages, rows
}

// A recorded two-page document (a short article of two sparse pages) keeps its recorded
// decoration rows: the folio offset reads from both pages and each page class prints its
// recorded foot, first page and even page alike. Without recorded rows two pages still
// read no pattern.
func TestRecordedTwoPageFurniture(t *testing.T) {
	pages := []LayoutPage{}
	rows := []frontpage.Decoration{}
	for page := 1; page <= 2; page++ {
		lines := furnBodyLines(100, 40)
		lines = append(lines, []furnSpecWord{{text: itoa(page), x0: 300, x1: 312, y: 720}})
		pages = append(pages, furnPageOf(lines))
		rows = append(rows, frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource, Text: itoa(page) + " "})
	}
	record := furnRecordOf(rows)
	pattern := furnitureFromPages(pages, furnSetup(), furnRecordedPages(pages, record, nil), furnRecordLastPage(record))
	want := "context if here().page() == 1 { align(center)[#context counter(page).display()] }" +
		" else if calc.odd(here().page()) { none } else { align(center)[#context counter(page).display()] }"
	if got := pattern.bandExpr("foot"); got != want {
		t.Errorf("foot expr = %q, want %q", got, want)
	}
	if got := pattern.bandExpr("head"); got != "" {
		t.Errorf("head expr = %q, want none", got)
	}
	if bare := furnitureFromPages(pages, furnSetup(), nil, 0); bare.bandExpr("foot") != "" {
		t.Errorf("unrecorded two-page foot = %q, want none", bare.bandExpr("foot"))
	}
}

func TestRecordedHeadKeepsBothLines(t *testing.T) {
	pages, rows := recordHeadPages()
	setup := DerivePageSetup(&paperdoc.Document{PageDecorations: rows}, LayoutData{First: pages})
	if setup.Top < 75-1 || setup.Top > 75+1 {
		t.Errorf("top margin %.2f, want the body's top 75 (the head lines left out)", setup.Top)
	}
	for _, want := range []string{"block(width: 100%)[", "a be to in", "Second line of the head", "#place(center, dx: 21pt)[#context counter(page).display()]"} {
		if !strings.Contains(setup.headerExpr+setup.footerExpr, want) {
			t.Errorf("furniture lacks %q:\nhead %s\nfoot %s", want, setup.headerExpr, setup.footerExpr)
		}
	}
}

// A two-run recorded head takes its style from the run holding the most characters, and
// its multi-run row does not replace the layout line's median size with one run's size.
func TestRecordedTwoRunHeadStyle(t *testing.T) {
	pages := []LayoutPage{}
	rows := []frontpage.Decoration{}
	for page := 1; page <= 5; page++ {
		head := []furnSpecWord{
			{text: "Short", x0: 54, x1: 84, y: 40, size: 12},
			{text: "Title", x0: 90, x1: 120, y: 40, size: 10},
			{text: "Longer", x0: 126, x1: 156, y: 40, size: 10},
		}
		lines := append([][]furnSpecWord{head}, furnBodyLines(100, 40)...)
		pages = append(pages, furnPageOf(lines))
		rows = append(rows, frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource,
			Text: "Short Title Longer", HasRuns: true, Runs: []frontpage.DecorationRun{
				{Text: "Short ", HasStyle: true, Style: &stylemodel.Style{SizeSP: 786432, Family: "lmss", Generic: "serif", Series: "m", Shape: "n"}},
				{Text: "Title Longer ", HasStyle: true, Style: &stylemodel.Style{SizeSP: 524288, Family: "lmtt", Generic: "monospace", Series: "bx", Shape: "n"}},
			}})
	}
	setup := DerivePageSetup(&paperdoc.Document{PageDecorations: rows}, LayoutData{First: pages})
	want := `text(size: 10pt, font: "DejaVu Sans Mono", weight: 700)[#align(left)[Short Title Longer]]`
	if setup.headerExpr != want {
		t.Errorf("head = %q, want %q", setup.headerExpr, want)
	}
}

// A document read back from document.json keeps its decoration rows as stored records.
func TestRecordedHeadFromStoredRows(t *testing.T) {
	pages, rows := recordHeadPages()
	document := &paperdoc.Document{Extra: map[string]any{"page_decorations": frontpage.EncodeDecorations(rows)}}
	if got := len(furnRecordOf(documentDecorations(document))); got != 5 {
		t.Fatalf("stored rows read for %d pages, want 5", got)
	}
	setup := DerivePageSetup(document, LayoutData{First: pages})
	if !strings.Contains(setup.headerExpr, "Second line of the head") {
		t.Errorf("head %s", setup.headerExpr)
	}
}

// Without a record the same pages keep the layout-only derivation (unchanged by the
// record): the first head line pulls the top margin into the head.
func TestNoRecordKeepsLayoutDerivation(t *testing.T) {
	pages, _ := recordHeadPages()
	if furnRecordOf(nil) != nil {
		t.Fatal("no rows made a record")
	}
	setup := DerivePageSetup(&paperdoc.Document{}, LayoutData{First: pages})
	if setup.Top >= 75-1 {
		t.Errorf("top margin %.2f: the layout-only derivation changed", setup.Top)
	}
	if plain := DerivePageSetup(nil, LayoutData{First: pages}); !reflect.DeepEqual(plain, setup) {
		t.Errorf("a document without rows derives %+v, without a document %+v", setup, plain)
	}
}

// Only lines whose text is the page's rows are furniture, each row once: a body line
// repeating the head's text (a title equal to the running head) stays body, and the
// copyright block of acmart (another decoration source) is no head or foot.
func TestRecordedLinesExact(t *testing.T) {
	lines := [][]furnSpecWord{
		furnWords(40, 54, "Short", "Title"),
		furnWords(75, 54, "Short", "Title"),
		furnWords(87, 54, "body", "text", "here"),
		furnWords(700, 54, "Copyright", "notice"),
		furnWords(720, 300, "–", "3", "–"),
	}
	page := furnPageOf(lines)
	record := furnRecordOf([]frontpage.Decoration{
		{Page: 1, Source: furnOutputPageSource, Text: "Short Title "},
		{Page: 1, Source: "acmart-copyright", Text: "Copyright notice"},
		{Page: 1, Source: furnOutputPageSource, Text: "– 3 – "},
	})
	head, foot := furnRecordedEdges(page, record[1]).furnSplit(90)
	if len(head) != 1 || len(foot) != 1 || foot[0][1].text != "3" {
		t.Fatalf("head %d lines, foot %v", len(head), foot)
	}
	body := furnBodyPages([]LayoutPage{page}, furnRecordedPages([]LayoutPage{page}, record, nil))[0]
	if got, want := len(body.Boxes), len(page.Boxes)-5; got != want {
		t.Errorf("body boxes %d, want %d (the head and foot words left out)", got, want)
	}
}

// A line made of two rows (a head text and its folio, packed apart) is furniture; a line
// holding a row and other text (a caption beside a folio) is not.
func TestRecordedLineOfRows(t *testing.T) {
	lines := [][]furnSpecWord{
		append(furnWords(40, 54, "Title"), furnWords(40, 500, "4")...),
		furnWords(75, 54, "body", "text"),
		append(furnWords(720, 54, "Fig.", "1"), furnWords(720, 500, "5")...),
	}
	record := furnRecord{1: {"Title", "4", "5"}}
	head, foot := furnRecordedEdges(furnPageOf(lines), record[1]).furnSplit(60)
	if len(head) != 1 || len(foot) != 0 {
		t.Errorf("head %d lines, foot %d lines; want 1 and 0", len(head), len(foot))
	}
}

// Rows are matched from the page edges inward, a line nearer its edge claiming a row
// first: a body line equal to the folio above the foot stays body and the folio is the
// foot, and a body line equal to the folio just under the head stays body too.
func TestRecordedFromEdgesInward(t *testing.T) {
	lines := [][]furnSpecWord{
		furnWords(40, 54, "Head"),
		furnWords(75, 54, "12"),
		furnWords(87, 54, "body", "text", "here"),
		furnWords(99, 54, "12"),
		furnWords(720, 300, "12"),
	}
	head, foot := furnRecordedEdges(furnPageOf(lines), []string{"Head", "12"}).furnSplit(70)
	if len(head) != 1 || len(foot) != 1 || foot[0][0].y0 != 720 {
		t.Fatalf("head %v, foot %v; want the head line and the folio at 720", head, foot)
	}
}

// A page of recorded lines only (a blank page's head and folio) has no body between its
// runs: its lines are placed by the derived block top, above it head, below it foot.
func TestRecordedOnlyPageSplitsAtBlockTop(t *testing.T) {
	lines := [][]furnSpecWord{furnWords(40, 54, "Head"), furnWords(720, 300, "7")}
	edges := furnRecordedEdges(furnPageOf(lines), []string{"Head", "7"})
	head, foot := edges.furnSplit(75)
	if len(head) != 1 || len(foot) != 1 || head[0][0].text != "Head" || foot[0][0].text != "7" {
		t.Fatalf("head %v, foot %v", head, foot)
	}
	if head, foot := edges.furnSplit(800); len(head) != 2 || len(foot) != 0 {
		t.Errorf("block top below both lines: head %d, foot %d; want 2 and 0", len(head), len(foot))
	}
}

// In a recorded document a page without rows has no furniture, whatever its layout shows
// (missing furniture is a lesser defect than wrong furniture), and its boxes are kept whole.
func TestRecordedPageWithoutRowsHasNoFurniture(t *testing.T) {
	pages, rows := recordHeadPages()
	kept := rows[:0]
	for _, row := range rows {
		if row.Page != 3 {
			kept = append(kept, row)
		}
	}
	recorded := furnRecordedPages(pages, furnRecordOf(kept), nil)
	if head, foot := recorded[2].furnSplit(75); len(head)+len(foot) != 0 {
		t.Errorf("page 3 without rows: head %d, foot %d lines", len(head), len(foot))
	}
	if body := furnBodyPages(pages, recorded)[2]; len(body.Boxes) != len(pages[2].Boxes) {
		t.Errorf("page 3 boxes %d, want %d", len(body.Boxes), len(pages[2].Boxes))
	}
	if head, _ := recorded[1].furnSplit(75); len(head) != 2 {
		t.Errorf("page 2 head %d lines, want 2", len(head))
	}
}

// slideDeckPages is a six-frame deck whose footline prints "N / total" at the foot right,
// with the output routine's rows for it.
// The rows hold the folio and total as sep joins them: "/" as beamer's \,/\, kerns record
// (no space), " / " for interword spaces.
func slideDeckPages(total int, sep string) ([]LayoutPage, []frontpage.Decoration) {
	pages := []LayoutPage{}
	rows := []frontpage.Decoration{}
	for page := 1; page <= 6; page++ {
		lines := [][]furnSpecWord{furnWords(11, 10, "Frame", "title"), furnWords(118, 29, "Some", "words", "on", "the", "frame")}
		lines = append(lines, []furnSpecWord{
			{text: itoa(page), x0: 342, x1: 345, y: 264, h: 5},
			{text: "/", x0: 347, x1: 349, y: 264, h: 5},
			{text: itoa(total), x0: 351, x1: 357, y: 264, h: 5},
		})
		slide := furnPageOf(lines)
		slide.Width, slide.Height = 362.8, 272.1
		pages = append(pages, slide)
		rows = append(rows, frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource, Text: itoa(page) + sep + itoa(total)})
	}
	return pages, rows
}

// A slide deck (W6, case 20261216-slide-footline): beamer's frame number footline "N / 6"
// stands at the slide's foot right. With the output routine's rows it prints, the folio as
// the page counter and the total, the last recorded page, as Typst's own total (W13),
// placed where LaTeX printed it (its right edge 357 past the block's 352.8, kept inside the
// block: furnplace.go); without them the slide stays exempt (its footline stands inside the
// block the gates read). A second number that is not the page total but the same on every
// page (a lecture-wide frame count, slides/0013) is the deck's total and prints as recorded
// (furnframes.go).
func TestRecordedSlideFootline(t *testing.T) {
	setup := PageSetup{Width: 362.8, Height: 272.1, Left: 10, Right: 10, Top: 18, Bottom: 18, Columns: 1}
	pages, rows := slideDeckPages(6, "/")
	record := furnRecordOf(rows)
	recorded := furnRecordedPages(pages, record, nil)
	pattern := furnitureFromPages(pages, setup, recorded, furnRecordLastPage(record))
	want := "#place(right, dx: 0pt)[#context counter(page).display()" + furnKernSpace + "/" + furnKernSpace +
		"#context counter(page).final().first()]"
	if foot := pattern.bandExpr("foot"); !strings.Contains(foot, want) {
		t.Errorf("recorded slide foot = %q, want %q", foot, want)
	}
	if head := pattern.bandExpr("head"); head != "" {
		t.Errorf("recorded slide head = %q, want none (the frame title is body)", head)
	}
	if bare := furnitureFromPages(pages, setup, nil, 0); bare.bandExpr("foot") != "" || bare.bandExpr("head") != "" {
		t.Errorf("unrecorded slide furniture = %+v, want none", bare)
	}
	pages, rows = slideDeckPages(12, "/")
	record = furnRecordOf(rows)
	foot := furnitureFromPages(pages, setup, furnRecordedPages(pages, record, nil), furnRecordLastPage(record)).bandExpr("foot")
	if !strings.Contains(foot, "counter(page).display()"+furnKernSpace+"/"+furnKernSpace+"12]") || strings.Contains(foot, "final()") {
		t.Errorf("foot with a deck total = %q, want the folio and the total 12 as recorded", foot)
	}
}

// Words one recorded row holds with no space between them were set apart by a kern
// (beamer's \,/\, folio "1/8", case 20261216-paren-footline): they print at
// furnKernSpace, not a word space, so the Typst folio reads as one word where LaTeX's
// does. Words a recorded space parts, or that stand in two rows, keep a space.
func TestRecordedKernedWords(t *testing.T) {
	setup := PageSetup{Width: 362.8, Height: 272.1, Left: 10, Right: 10, Top: 18, Bottom: 18, Columns: 1}
	foot := func(sep string) string {
		pages, rows := slideDeckPages(6, sep)
		record := furnRecordOf(rows)
		return furnitureFromPages(pages, setup, furnRecordedPages(pages, record, nil), furnRecordLastPage(record)).bandExpr("foot")
	}
	kerned := foot("/")
	if !strings.Contains(kerned, "display()"+furnKernSpace+"/"+furnKernSpace+"#context") || strings.Contains(kerned, " / ") {
		t.Errorf("kerned folio = %q, want the words joined at %q", kerned, furnKernSpace)
	}
	spaced := foot(" / ")
	if !strings.Contains(spaced, "display() / #context") || strings.Contains(spaced, furnKernSpace) {
		t.Errorf("spaced folio = %q, want the words parted by spaces", spaced)
	}
	line := []furnWord{{text: "Ann"}, {text: "Author"}, {text: "(UNI"}, {text: "X)"}}
	furnMarkKerned(line, []string{"Ann Author", "   (UNI", "X)"}, []int{0, 1, 2})
	for index, want := range []bool{false, false, false, false} {
		if line[index].kerned != want {
			t.Errorf("word %d %q kerned %v, want %v (a space or a row boundary parts it)", index, line[index].text, line[index].kerned, want)
		}
	}
	short := []furnWord{{text: "1"}, {text: "/"}}
	furnMarkKerned(short, []string{"1/8"}, []int{0})
	if short[1].kerned {
		t.Errorf("words that do not spell the rows are marked kerned")
	}
}

// A title frame whose title is the text of the foot's title row (slides/0025): matched
// from the top first, the title line took the row and the foot below could not be
// covered; starting at the bottom matches more rows, so the foot is the page's furniture
// and the title stays body. A page both turns match alike keeps the top-first reading.
func TestRecordedTitleEqualToFootRow(t *testing.T) {
	lines := [][]furnSpecWord{
		furnWords(60, 54, "Bootstrap", "Methods"),
		furnWords(100, 54, "Willi", "Author"),
		append(furnWords(260, 20, "Willi"), append(furnWords(260, 130, "Bootstrap", "Methods"), furnWords(260, 300, "1")...)...),
	}
	rows := []string{"Willi", "Bootstrap Methods", "1"}
	head, foot := furnRecordedEdges(furnPageOf(lines), rows).furnSplit(50)
	if len(head) != 0 || len(foot) != 1 || foot[0][0].y0 != 260 {
		t.Fatalf("head %v, foot %v; want no head and the foot line at 260", head, foot)
	}
	head, foot = furnRecordedEdges(furnPageOf(lines[:2]), []string{"Bootstrap Methods"}).furnSplit(50)
	if len(head) != 1 || len(foot) != 0 {
		t.Errorf("head %d lines, foot %d; want the top line read first when it alone matches", len(head), len(foot))
	}
}
