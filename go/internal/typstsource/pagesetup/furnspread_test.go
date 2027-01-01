package pagesetup

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
)

// spreadLine is a head line of text and folio at their recorded places.
func spreadLine(text string, x0, x1 float64, folio string, f0, f1 float64) furnLine {
	return furnLine{segments: []furnSegment{
		{words: strings.Fields(text), folio: -1, class: furnClass(x0, x1, 54, 558), x0: x0, x1: x1},
		{words: []string{folio}, folio: 0, class: "right", x0: f0, x1: f1},
	}}
}

// pattern of one class whose pages carry the given head lines.
func spreadExpr(lines ...furnLine) string {
	pages := [][]furnLine{}
	for _, line := range lines {
		pages = append(pages, []furnLine{line})
	}
	common, ok := furnCommonRun(pages, "head", len(pages))
	if !ok {
		return ""
	}
	return furnPattern{block: furnPlace{left: 54, right: 558}}.linesExpr("head", common)
}

func TestHeadStandsWhereItWasPrinted(t *testing.T) {
	const folio = "#context counter(page).display()"
	cases := []struct {
		name  string
		lines []furnLine
		want  string
	}{
		{"folio in a box of fixed width (papers2/0417)",
			[]furnLine{spreadLine("Title", 300, 530, "9", 553, 558), spreadLine("Title", 300, 530, "11", 548, 558)},
			"block(width: 100%)[#place(right, dx: -28pt)[Title]#place(right, dx: 0pt)[" + folio + "]#hide[A]]"},
		{"a quad before the folio (papers3/0837)",
			[]furnLine{spreadLine("Title", 300, 533, "9", 553, 558), spreadLine("Title", 295, 528, "11", 548, 558)},
			"align(right)[Title#h(20pt);" + folio + "]"},
		{"parts at their classes' places",
			[]furnLine{spreadLine("Title", 206, 406, "9", 553, 558), spreadLine("Title", 206, 406, "11", 548, 558)},
			"grid(columns: (1fr, auto, 1fr), align(left)[], align(center)[Title], align(right)[" + folio + "])"},
		{"a folio hung in the right margin (papers4/1021)",
			[]furnLine{spreadLine("Title", 54, 200, "9", 590, 595), spreadLine("Title", 54, 200, "11", 590, 600)},
			"layout(room => { let line = [Title #h(1fr) " + folio + "]; set text(size: 1em * calc.min(1, room.width / measure(line).width)); line })"},
		{"a centred text as wide as the block (papers5/1262)",
			[]furnLine{spreadLine("Title", 60, 552, "9", 554, 558), spreadLine("Title", 60, 552, "11", 553, 558)},
			""},
	}
	for _, c := range cases[:4] {
		if got := spreadExpr(c.lines...); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	if got := spreadExpr(cases[4].lines...); strings.Contains(got, "#place") {
		t.Errorf("%s: %s, want no parts printed over one another", cases[4].name, got)
	}
}

// An even page of a two-sided layout has its block shifted: its segments are read against its own sides.
func TestEvenPageBlock(t *testing.T) {
	setup := PageSetup{Width: 600, Left: 90, Right: 110, TwoSided: true}
	if left, right, shift := setup.furnBlock(2); left != 110 || right != 510 || shift != 20 {
		t.Errorf("even block = %v, %v, shift %v, want 110, 510, 20", left, right, shift)
	}
	if left, right, shift := setup.furnBlock(3); left != 90 || right != 490 || shift != 0 {
		t.Errorf("odd block = %v, %v, shift %v, want 90, 490, 0", left, right, shift)
	}
}

func TestLinesOfAHeadKeepTheirDistance(t *testing.T) {
	line := func(word string, base float64) furnLine {
		return furnLine{base: base, segments: []furnSegment{{words: []string{word}, folio: -1, class: "left"}}}
	}
	lines := []furnLine{line("First", 20), line("Second", 52)}
	place := func(edge, dy, word string) string {
		return "#place(" + edge + ", dy: " + dy + ")[#block(width: 100%)[#align(left)[" + word + "]]]"
	}
	if got, want := (furnPattern{}).linesExpr("head", lines), "block(width: 100%)["+place("bottom", "-32pt", "First")+"#align(left)[Second]]"; got != want {
		t.Errorf("head = %s, want %s", got, want)
	}
	if got, want := (furnPattern{}).linesExpr("foot", lines), "block(width: 100%)["+place("top", "32pt", "Second")+"#align(left)[First]]"; got != want {
		t.Errorf("foot = %s, want %s", got, want)
	}
}

// headWord is a word of letters 5pt wide from x0, all on the baseline 60.
func headWord(text string, x0 float64) furnWord {
	word := furnWord{text: text, size: 9, x0: x0, x1: x0 + float64(5*len(text)), y0: 52, y1: 61}
	for index, letter := range text {
		word.glyphs = append(word.glyphs, layoutGlyphLink{text: string(letter), size: 9, x: x0 + float64(5*index), baseline: 60, baselineOK: true})
	}
	return word
}

// The folio the layout joined to the head's last word is cut off where its recorded row begins.
func TestFolioRowCutFromItsWord(t *testing.T) {
	rows := []string{"SINGULAR INTEGRALS ", "11"}
	compact := []furnRow{furnRowOf(rows[0], furnRowRuns{}), furnRowOf(rows[1], furnRowRuns{})}
	line, ok := furnLineRecorded([]furnWord{headWord("SINGULAR", 100), headWord("INTEGRALS11", 145)}, rows, compact, make([]bool, 2))
	if !ok || len(line) != 3 || line[1].text != "INTEGRALS" || line[2].text != "11" || !line[2].folioRow || line[2].x0 != 190 || line[1].x1 != 190 {
		t.Errorf("line = %+v, want the folio 11 as a word of its own at 190", line)
	}
	rows = []string{"L", "A", "TEX 11"}
	compact = []furnRow{furnRowOf(rows[0], furnRowRuns{}), furnRowOf(rows[1], furnRowRuns{}), furnRowOf(rows[2], furnRowRuns{})}
	if line, ok := furnLineRecorded([]furnWord{headWord("LATEX11", 100)}, rows, compact, make([]bool, 3)); !ok || len(line) != 1 {
		t.Errorf("line = %+v, want one word: no row is a folio alone", line)
	}
}

// The first page of a recorded document prints its own lines, whatever the later pages carry.
func TestFirstPagePrintsItsRecordedLines(t *testing.T) {
	pages, rows := recordHeadPages()
	pages[0] = furnPageOf(append(append([][]furnSpecWord{furnWords(52, 54, "Under", "consideration", "1")}, furnBodyLines(75, 50)...), furnWords(720, 54, "Notice")))
	own := []frontpage.Decoration{{Page: 1, Source: furnOutputPageSource, Text: "Under consideration "}, {Page: 1, Source: furnOutputPageSource, Text: "1"},
		{Page: 1, Source: furnOutputPageSource, Text: "Notice"}}
	record := furnRecordOf(append(own, rows[3:]...))
	pattern := furnitureFromPages(pages, furnSetup(), furnRecordedPages(pages, record, nil), furnRecordLastPage(record))
	head, _, _ := strings.Cut(pattern.bandExpr("head"), "} else")
	foot, _, _ := strings.Cut(pattern.bandExpr("foot"), "} else")
	if !strings.Contains(head, "[Under consideration #context counter(page).display()]") || !strings.Contains(foot, "[Notice]") {
		t.Errorf("first page's head %s and foot %s, want its recorded lines", head, foot)
	}
}

func TestLogoInAHead(t *testing.T) {
	word := headWord("LATEX", 100)
	if logo := furnLogo(word, 60); logo != 0 {
		t.Errorf("the plain word LATEX reads as logo %q", logo)
	}
	word.glyphs[1].baseline, word.glyphs[1].size = 58, 6
	word.glyphs[3].baseline = 62.1
	if marked, ok := furnMarkScripts([]furnWord{word, headWord("template", 140)}); !ok || marked[0].text != string(furnLatexMark) {
		t.Errorf("marked = %+v, %v, want the LaTeX logo", marked, ok)
	}
	tex := headWord("TEX", 100)
	tex.glyphs[1].baseline = 62.1
	if logo := furnLogo(tex, 60); logo != furnTexMark {
		t.Errorf("TEX with a low E reads as %q, want the TeX logo", logo)
	}
}

// The page number LaTeX prints over the end of a title too long for the line is a part of its own, at the right; a number that
// follows a title past the margin at a word's distance is not.
func TestNumberOverTheEndOfALongTitle(t *testing.T) {
	run := []furnWord{{text: "TITLE", x0: 127, x1: 480}, {text: "BLOCK", x0: 484, x1: 512}, {text: "3", x0: 512, x1: 515}}
	if parts := furnSplitEdgeFolio(run, 127, 486); len(parts) != 2 || parts[1][0].text != "3" {
		t.Errorf("the number stays with the title: %v", parts)
	}
	run[2].x0, run[2].x1 = 516, 519
	if parts := furnSplitEdgeFolio(run, 127, 486); len(parts) != 1 {
		t.Errorf("a number of the title is cut off: %v", parts)
	}
}
