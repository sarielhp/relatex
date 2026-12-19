package pagesetup

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/zgzip"
)

func TestDerivePageSetupTagsLeftFallback(t *testing.T) {
	word := func(text string, x0, x1, y float64, line int) LayoutWord {
		return LayoutWord{Text: text, Line: line, Boxes: [][]float64{{x0, y - 10, x1, y}}}
	}
	// A short body never reaches the right edge (textWidth < 0.4 page), so SetupFromPages
	// refuses it; the recorded words still show three left-edge tags over two pages.
	pages := []LayoutPage{
		{Width: 595.28, Height: 841.89, Words: []LayoutWord{
			word("The", 134, 150, 100, 1),
			word("(2.1)", 134.5, 150, 120, 2), word("x", 250, 260, 120, 3),
		}},
		{Width: 595.28, Height: 841.89, Words: []LayoutWord{
			word("(2.2)", 134.5, 150, 150, 4), word("y", 250, 260, 150, 14),
			word("(2.3)", 134.5, 150, 200, 5), word("z", 250, 260, 200, 15),
		}},
	}
	if _, ok := SetupFromPages(pages); ok {
		t.Fatalf("short layout unexpectedly derived a page setup")
	}
	setup := DerivePageSetup(nil, LayoutData{First: pages})
	if setup.Derived {
		t.Fatalf("short layout: want Derived false")
	}
	if !setup.TagsLeft {
		t.Errorf("short layout with three left-edge tags: want TagsLeft")
	}
	// A right-tag short layout stays right.
	rightPages := []LayoutPage{
		{Width: 595.28, Height: 841.89, Words: []LayoutWord{
			word("The", 134, 150, 100, 1), word("text", 152, 170, 100, 10),
			word("goes", 134, 150, 130, 11), word("on", 152, 170, 130, 12),
			word("here", 134, 150, 160, 13), word("too", 152, 170, 160, 14),
			word("(2.1)", 492, 510.5, 120, 2), word("x", 250, 260, 120, 12),
			word("(2.2)", 492, 510.5, 150, 3), word("y", 250, 260, 150, 13),
			word("(2.3)", 492, 510.5, 200, 4), word("z", 250, 260, 200, 14),
		}},
	}
	if DerivePageSetup(nil, LayoutData{First: rightPages}).TagsLeft {
		t.Errorf("short right-tag layout gained TagsLeft")
	}
}

// A two-column article of two sparse pages: page 1's words reach only the left column's
// right edge and page 2 (a few caption words) is dropped as a partial page. The body's
// text width is under 0.4 of the page, yet the half-column inference derives the
// symmetric margins, two columns and the gutter instead of refusing the page block.
func TestSparseTwoPageTwoColumnSetup(t *testing.T) {
	page := LayoutPage{Width: 612, Height: 792, Number: 1}
	for row := 0; row < 30; row++ {
		y := 125 + float64(row)*19
		x1 := 80.0
		if row%10 == 9 {
			x1 = 300 // the left column's right edge (column width 228, gutter 12)
		}
		page.Boxes = append(page.Boxes, [4]float64{72, y, x1, y + 9})
	}
	sparse := LayoutPage{Width: 612, Height: 792, Number: 2}
	for row := 0; row < 4; row++ {
		y := 373 + float64(row)*12
		sparse.Boxes = append(sparse.Boxes, [4]float64{101, y, 394, y + 9})
	}
	setup, ok := SetupFromPages([]LayoutPage{page, sparse})
	if !ok {
		t.Fatal("half-column sparse two-page article derived no page setup")
	}
	if setup.Columns != 2 || setup.Gutter != 12 || setup.Left != 72 || setup.Right != 72 || !setup.HalfColumn {
		t.Errorf("setup = %+v, want two columns with gutter 12, margins 72/72 and HalfColumn", setup)
	}
	// A genuinely narrow one-column body does not reach half the symmetric block: refused.
	narrow := page
	narrow.Boxes = nil
	for row := 0; row < 30; row++ {
		y := 125 + float64(row)*19
		x1 := 80.0
		if row%10 == 9 {
			x1 = 200 // column width 128 against a half block of 234
		}
		narrow.Boxes = append(narrow.Boxes, [4]float64{72, y, x1, y + 9})
	}
	if _, narrowOK := SetupFromPages([]LayoutPage{narrow}); narrowOK {
		t.Error("a narrow one-column body derived a page setup")
	}
	// A few words near the half width are no column: too few boxes to tell one.
	sparseOnly := page
	sparseOnly.Boxes = page.Boxes[:5]
	if _, sparseOK := SetupFromPages([]LayoutPage{sparseOnly}); sparseOK {
		t.Error("five boxes at the half width derived a page setup")
	}
	// A full one-column block keeps one column (no gutter reading from so few words).
	full := page
	full.Boxes = nil
	for row := 0; row < 30; row++ {
		y := 125 + float64(row)*19
		full.Boxes = append(full.Boxes, [4]float64{72, y, 540, y + 9})
	}
	setup, ok = SetupFromPages([]LayoutPage{full})
	if !ok || setup.Columns != 1 || setup.HalfColumn {
		t.Errorf("full one-column setup = %+v (ok %v), want one column", setup, ok)
	}
}

func syntheticPage(left, right float64) LayoutPageWire {
	return LayoutPageWire{Width: 612, Height: 792, Words: []LayoutWord{
		{Text: "text", Boxes: [][]float64{{left, 80, right, 100}}},
		{Text: "foot", Line: 2, Boxes: [][]float64{{left, 700, right, 720}}}, // a body reaches the page foot
	}}
}

func tagLine(text string, x, y float64, line int) []LayoutWord {
	return []LayoutWord{
		{Text: text, Line: line, Boxes: [][]float64{{x, y, x + 14, y + 10}}},
		{Text: "x", Line: line + 1, Boxes: [][]float64{{x + 60, y, x + 90, y + 10}}},
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func writePart(t *testing.T, dir string, first int, pages ...LayoutPageWire) any {
	t.Helper()
	last := first + len(pages) - 1
	name := fmt.Sprintf("layout/pages-%04d-%04d.json.gz", first, last)
	path := filepath.Join(dir, filepath.FromSlash(name))
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	raw, err := json.Marshal(layoutPartWire{Pages: pages})
	must(t, err)
	gz, err := zgzip.Compress(raw)
	must(t, err)
	must(t, os.WriteFile(path, gz, 0o644))
	return map[string]any{"file": name, "first_page": first, "last_page": last}
}

func partsLayout(dir string, parts ...any) map[string]any {
	return map[string]any{"directory": dir, "parts": parts}
}

func mainMatterRows() []frontpage.Decoration {
	return []frontpage.Decoration{{Page: 3, Source: furnOutputPageSource, Text: "1"}, {Page: 4, Source: furnOutputPageSource, Text: "2"}}
}

func TestBodyPagesTwoSidedAndTagsFromLaterParts(t *testing.T) {
	dir := t.TempDir()
	front := writePart(t, dir, 1, syntheticPage(136, 476), syntheticPage(136, 476))
	body := []LayoutPageWire{}
	for number := 3; number <= 8; number++ {
		left, right := 106.0, 450.0
		if number%2 == 0 {
			left, right = 160, 504
		}
		body = append(body, syntheticPage(left, right))
	}
	body = append(body,
		LayoutPageWire{Width: 612, Height: 792, Words: append(tagLine("(1)", 107.5, 100, 1), tagLine("(2)", 107.5, 160, 3)...)},
		LayoutPageWire{Width: 612, Height: 792, Words: tagLine("(3)", 161.5, 100, 1)})
	data := LayoutPages(partsLayout(dir, front, writePart(t, dir, 3, body...)))
	setup := DerivePageSetup(&paperdoc.Document{PageDecorations: mainMatterRows()}, data)
	if !setup.Derived || !setup.TwoSided || setup.Width != 612 || setup.Height != 792 || setup.Left != 107 || setup.Right != 161 {
		t.Fatalf("setup = %+v, want derived two-sided 612x792 inside 107 outside 161", setup)
	}
	if !setup.TagsLeft {
		t.Errorf("tags after the body window: want TagsLeft")
	}
	if line := setup.PageLines()[0]; !strings.Contains(line, "inside: 107pt, outside: 161pt") {
		t.Errorf("page line = %q, want inside/outside margins", line)
	}
}

func TestFrontMatterFurnitureFromBodyPart(t *testing.T) {
	dir := t.TempDir()
	front := writePart(t, dir, 1, syntheticPage(136, 476), syntheticPage(136, 476))
	rows := []frontpage.Decoration{}
	pages := []LayoutPageWire{}
	for number := 3; number <= 8; number++ {
		pages = append(pages, LayoutPageWire{Width: 612, Height: 792, Words: []LayoutWord{
			{Text: "HEAD", Line: 1, Boxes: [][]float64{{100, 20, 140, 30}}},
			{Text: "text", Line: 2, Boxes: [][]float64{{106, 100, 450, 120}}},
			{Text: fmt.Sprintf("%d", number-2), Line: 3, Boxes: [][]float64{{300, 755, 308, 765}}},
		}})
		rows = append(rows,
			frontpage.Decoration{Page: int64(number), Source: furnOutputPageSource, Text: "HEAD"},
			frontpage.Decoration{Page: int64(number), Source: furnOutputPageSource, Text: fmt.Sprintf("%d", number-2)})
	}
	setup := DerivePageSetup(&paperdoc.Document{PageDecorations: rows},
		LayoutPages(partsLayout(dir, front, writePart(t, dir, 3, pages...))))
	if line := setup.PageLines()[0]; !strings.Contains(line, "header:") || !strings.Contains(line, "HEAD") ||
		!strings.Contains(line, "footer:") || !strings.Contains(line, "+ (-2)") {
		t.Errorf("page line = %q, want body furniture with folio offset -2", line)
	}
}

func TestBodyPagesOneSidedBookUsesBodyNotFrontMatter(t *testing.T) {
	dir := t.TempDir()
	front := writePart(t, dir, 1, syntheticPage(150, 450), syntheticPage(150, 450))
	body := writePart(t, dir, 3, syntheticPage(72, 540), syntheticPage(72, 540), syntheticPage(72, 540), syntheticPage(72, 540))
	setup := DerivePageSetup(&paperdoc.Document{PageDecorations: mainMatterRows()}, LayoutPages(partsLayout(dir, front, body)))
	if !setup.Derived || setup.TwoSided || setup.Left != 72 || setup.Right != 72 {
		t.Errorf("one-sided body setup = %+v, want left/right 72", setup)
	}
	pages := []LayoutPage{{Width: 612, Height: 792, Boxes: [][4]float64{{150, 100, 450, 110}}}}
	rows := []frontpage.Decoration{{Page: 10, Source: furnOutputPageSource, Text: "1"}, {Page: 11, Source: furnOutputPageSource, Text: "2"}}
	if empty := DerivePageSetup(&paperdoc.Document{PageDecorations: rows}, LayoutData{First: pages}); empty.Derived || empty.Width != DefaultPageWidthPt {
		t.Errorf("empty body sample setup = %+v, want default page", empty)
	}
}

// The recorded body top is the block's top even when it lies past the old 13% band
// (a book with a running head above the block: books/0007).
func TestLargeRecordedTopMarginKept(t *testing.T) {
	pages := []LayoutPage{}
	for number := 1; number <= 5; number++ {
		page := LayoutPage{Width: 612, Height: 792, Number: number}
		for line := range 40 {
			y := 113 + float64(line)*15
			page.Boxes = append(page.Boxes, [4]float64{72, y, 532, y + 9})
		}
		pages = append(pages, page)
	}
	setup, ok := SetupFromPages(pages)
	if !ok || math.Abs(setup.Top-113) > 0.01 {
		t.Errorf("setup top = %.2f (ok %v), want the recorded body top 113", setup.Top, ok)
	}
}

func TestTwoSidedSmallShiftKeepsRecordedWidth(t *testing.T) {
	pages := []LayoutPage{
		{Width: 612, Height: 792, Number: 1, Boxes: [][4]float64{{79, 100, 540, 110}, {79, 712, 540, 722}}},
		{Width: 612, Height: 792, Number: 2, Boxes: [][4]float64{{72, 100, 533, 110}, {72, 712, 533, 722}}},
		{Width: 612, Height: 792, Number: 3, Boxes: [][4]float64{{79, 100, 540, 110}, {79, 712, 540, 722}}},
		{Width: 612, Height: 792, Number: 4, Boxes: [][4]float64{{72, 100, 533, 110}, {72, 712, 533, 722}}},
	}
	setup, ok := SetupFromPages(pages)
	if !ok || !setup.TwoSided {
		t.Fatalf("setup = %+v (ok %v), want a two-sided setup", setup, ok)
	}
	if math.Abs(setup.TextWidthPt()-461) > 0.01 || math.Abs(setup.Left-79) > 0.01 || math.Abs(setup.Right-72) > 0.01 {
		t.Errorf("setup = %+v, want the recorded 461pt block with margins inside 79 outside 72", setup)
	}
}

func paperPage() LayoutPage {
	boxes := [][4]float64{}
	for index := range 100 {
		y, left, right := float64(50+index%40)*10, 72+float64(index)*2, 315+float64(index)*2
		boxes = append(boxes, [4]float64{left, y, left + 4, y + 8}, [4]float64{right, y, right + 4, y + 8})
	}
	return LayoutPage{Width: 595.28, Height: 841.89, Boxes: boxes}
}

func TestTwoColumnPaperUnchanged(t *testing.T) {
	page := paperPage()
	setup := DerivePageSetup(nil, LayoutData{First: []LayoutPage{page, page, page, page}})
	if !setup.Derived || setup.TwoSided || setup.Columns != 2 {
		t.Fatalf("paper setup = %+v, want derived one-sided two columns", setup)
	}
	lines := setup.PageLines()
	if len(lines) < 2 || !strings.Contains(lines[0], "columns: 2") || strings.Contains(lines[0], "inside:") ||
		!strings.HasPrefix(lines[1], "#set columns(gutter:") {
		t.Errorf("paper page lines = %q", lines)
	}
}

// A contents page's dot leaders leave a regular gap between dots on every entry line;
// that narrow gap is not a column gutter (books/0005, books/0006).
func TestContentsLeaderDotsAreNotTwoColumns(t *testing.T) {
	contents := LayoutPage{Width: 612, Height: 792}
	for line := range 50 {
		y := 150 + float64(line)*11
		contents.Boxes = append(contents.Boxes,
			[4]float64{72, y, 110, y + 8}, [4]float64{115, y, 160, y + 8})
		for x := 220.0; x < 510; x += 9 {
			contents.Boxes = append(contents.Boxes, [4]float64{x, y, x + 1.4, y + 6})
		}
		contents.Boxes = append(contents.Boxes, [4]float64{528, y, 540, y + 8})
	}
	body := LayoutPage{Width: 612, Height: 792}
	for line := range 50 {
		y := 100 + float64(line)*12
		for x := 72.0; x < 520; x += 45 {
			start := x + float64((line*17+int(x))%9)
			body.Boxes = append(body.Boxes, [4]float64{start, y, start + 35, y + 8})
		}
		body.Boxes = append(body.Boxes, [4]float64{502, y, 540, y + 8})
	}
	title := LayoutPage{Width: 612, Height: 792, Boxes: [][4]float64{{200, 200, 300, 220}}}
	setup, ok := SetupFromPages([]LayoutPage{title, contents, body, body})
	if !ok || setup.Columns != 1 || setup.TwoSided {
		t.Fatalf("setup = %+v (ok %v), want one-column one-sided", setup, ok)
	}
}

// A slide's sparse frames leave the lower page empty: a derived bottom over a quarter of the
// page takes the top margin; a bottom within it stays.
func TestSlideBottomMarginFromSparseFrames(t *testing.T) {
	setup := SanePageSetup(PageSetup{Width: 362.83, Height: 272.13, Left: 9.23, Right: 9.23, Top: 20.84, Bottom: 79.72})
	if setup.Bottom != 20.84 {
		t.Errorf("bottom = %v, want the top 20.84", setup.Bottom)
	}
	setup = SanePageSetup(PageSetup{Width: 362.83, Height: 272.13, Left: 9.23, Right: 9.23, Top: 20.84, Bottom: 30})
	if setup.Bottom != 30 {
		t.Errorf("bottom = %v, want the recorded 30", setup.Bottom)
	}
}

// A slide-sized setup keeps its recorded asymmetric side margins, one column, one-sided.
func TestSlideKeepsRecordedSideMargins(t *testing.T) {
	setup := SanePageSetup(PageSetup{Width: 362.83, Height: 272.13, Left: 9.8, Right: 30.01,
		Top: 20.84, Bottom: 30, Columns: 2, Gutter: 12, TwoSided: true})
	if setup.Left != 9.8 || setup.Right != 30.01 || setup.Columns != 1 || setup.Gutter != 0 || setup.TwoSided {
		t.Errorf("setup = %+v, want recorded sides 9.8/30.01, one column, one-sided", setup)
	}
}

func slidePage(number int, left, right float64) LayoutPage {
	page := LayoutPage{Width: 362.83, Height: 272.13, Number: number}
	for line := range 3 {
		y := 40 + float64(line)*12
		page.Boxes = append(page.Boxes, [4]float64{left, y, right, y + 8})
	}
	return page
}

// Sparse frames differ in content (an indented block on one page), not in layout parity:
// the slide keeps the recorded column instead of turning two-sided and averaging the parities.
func TestSlideParityContentKeepsRecordedColumn(t *testing.T) {
	pages := []LayoutPage{
		slidePage(1, 9.8, 332.82),
		slidePage(2, 9.8, 332.82),
		slidePage(3, 49.62, 332.82),
		slidePage(4, 9.8, 332.82),
	}
	setup, ok := SetupFromPages(pages)
	if !ok || setup.TwoSided || setup.Fallback || setup.Columns != 1 {
		t.Fatalf("setup = %+v (ok %v), want one-sided one-column slide", setup, ok)
	}
	if math.Abs(setup.Left-9.8) > 0.01 || math.Abs(setup.Right-30.01) > 0.01 || math.Abs(setup.TextWidthPt()-323.02) > 0.01 {
		t.Errorf("setup = %+v, want recorded block 9.8..332.82 (margins 9.8/30.01)", setup)
	}
}

// A short slide deck's first frame is part of the column's median: dropping it moved the
// right edge from 332.52 (median of 332.52, 332.82, 320.00) to the even median 332.82.
func TestSlideColumnMedianKeepsFirstFrame(t *testing.T) {
	pages := []LayoutPage{
		slidePage(1, 9.8, 332.52),
		slidePage(2, 9.8, 332.82),
		slidePage(3, 9.8, 320.0),
	}
	setup, ok := SetupFromPages(pages)
	if !ok || math.Abs(setup.Left-9.8) > 0.01 || math.Abs(setup.Right-30.31) > 0.01 {
		t.Errorf("setup = %+v (ok %v), want recorded median column 9.8..332.52 (margins 9.8/30.31)", setup, ok)
	}
}

// A slide deck's column is the median of every frame: sparse frames and frames past the
// paper sample window take part (the layout check reads the whole deck's median).
func TestSlideColumnUsesEveryFrame(t *testing.T) {
	pages := []LayoutPage{}
	for number := 1; number <= 3; number++ {
		page := LayoutPage{Width: 362.83, Height: 272.13, Number: number}
		for line := range 10 {
			y := 40 + float64(line)*12
			page.Boxes = append(page.Boxes, [4]float64{50, y, 300, y + 8})
		}
		pages = append(pages, page)
	}
	for number := 4; number <= 7; number++ {
		pages = append(pages, LayoutPage{Width: 362.83, Height: 272.13, Number: number,
			Boxes: [][4]float64{{10, 40, 340, 48}}})
	}
	setup, ok := SetupFromPages(pages)
	if !ok || math.Abs(setup.Left-10) > 0.01 || math.Abs(setup.Right-22.83) > 0.01 ||
		math.Abs(setup.TextWidthPt()-330) > 0.01 {
		t.Errorf("setup = %+v (ok %v), want whole deck column 10..340 (margins 10/22.83)", setup, ok)
	}
	derived := DerivePageSetup(nil, LayoutData{First: pages})
	if math.Abs(derived.Left-10) > 0.01 || math.Abs(derived.Right-22.83) > 0.01 ||
		math.Abs(derived.TextWidthPt()-330) > 0.01 {
		t.Errorf("derived setup = %+v, want the whole deck read past the paper sample window", derived)
	}
}

// A word box reaching outside its page is an embedded page's measurement artefact, not
// part of the slide's text block: off-page boxes are left out and an off-page-only frame
// is skipped.
func TestSlideColumnIgnoresOffPageBoxes(t *testing.T) {
	offPage := LayoutPage{Width: 362.83, Height: 272.13, Number: 3,
		Boxes: [][4]float64{{-50, 40, 500, 48}}}
	pages := []LayoutPage{
		slidePage(1, 10, 340),
		slidePage(2, 10, 340),
		offPage,
		{Width: 362.83, Height: 272.13, Number: 4, Boxes: [][4]float64{
			{10, 40, 340, 48},
			{-20, 40, 500, 48},
			{10, -5, 340, 48},
			{10, 40, 340, 300},
		}},
	}
	setup, ok := SetupFromPages(pages)
	if !ok || math.Abs(setup.Left-10) > 0.01 || math.Abs(setup.Right-(362.83-340)) > 0.01 {
		t.Errorf("setup = %+v (ok %v), want recorded on-page column 10..340", setup, ok)
	}
}

// A paper's page setup still samples only its first six body pages (the slide whole-deck
// reading never reaches a paper).
func TestPaperSampleStaysFirstSixPages(t *testing.T) {
	pages := []LayoutPage{}
	for number := 1; number <= 12; number++ {
		left, right := 72.0, 523.0
		if number > 6 {
			left, right = 20.0, 575.0
		}
		page := LayoutPage{Width: 595.28, Height: 841.89, Number: number}
		for line := range 5 {
			y := 80 + float64(line)*12
			page.Boxes = append(page.Boxes, [4]float64{left, y, right, y + 8})
		}
		pages = append(pages, page)
	}
	setup, ok := SetupFromPages(pages)
	if !ok || math.Abs(setup.Left-72) > 0.01 || math.Abs(setup.Right-(595.28-523)) > 0.01 {
		t.Errorf("setup = %+v (ok %v), want the first six pages' column 72..523", setup, ok)
	}
}

// The compiled Typst page block's text edges are the recorded slide column within 1pt.
func TestSlideCompiledTextBlockMatchesRecordedColumn(t *testing.T) {
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	left, right := 9.8, 332.82
	pages := []LayoutPage{
		slidePage(1, left, right),
		slidePage(2, left, right),
		slidePage(3, 49.62, right),
		slidePage(4, left, right),
	}
	setup, ok := SetupFromPages(pages)
	if !ok {
		t.Fatal("no setup derived")
	}
	lines := append(setup.PageLines(), "#set text(size: 10pt)", "#set par(justify: true)",
		strings.Repeat("words fill the recorded slide body column across a full justified line ", 8))
	directory := t.TempDir()
	main := filepath.Join(directory, "main.typ")
	if err := os.WriteFile(main, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(directory, "main.pdf")
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", main, pdf).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s\n%s", err, output, strings.Join(lines, "\n"))
	}
	out, err := exec.Command(pdftotext, "-bbox", pdf, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	wordXMin := regexp.MustCompile(`<word [^>]*xMin="([0-9.]+)"`)
	wordXMax := regexp.MustCompile(`<word [^>]*xMax="([0-9.]+)"`)
	minX, maxX := math.Inf(1), math.Inf(-1)
	for _, line := range strings.Split(string(out), "\n") {
		lo, hi := wordXMin.FindStringSubmatch(line), wordXMax.FindStringSubmatch(line)
		if lo == nil || hi == nil {
			continue
		}
		leftEdge, leftErr := strconv.ParseFloat(lo[1], 64)
		rightEdge, rightErr := strconv.ParseFloat(hi[1], 64)
		if leftErr != nil || rightErr != nil {
			t.Fatalf("pdftotext box: %v, %v", leftErr, rightErr)
		}
		minX, maxX = math.Min(minX, leftEdge), math.Max(maxX, rightEdge)
	}
	if math.IsInf(minX, 1) {
		t.Fatalf("no text boxes read from pdftotext:\n%s", out)
	}
	if math.Abs(minX-left) > 1.0 || math.Abs(maxX-right) > 1.0 {
		t.Errorf("Typst text block = %.2f..%.2f, want the recorded %.2f..%.2f within 1pt", minX, maxX, left, right)
	}
}
