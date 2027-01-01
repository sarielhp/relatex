package pagesetup

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// slideDeckNumbered is a deck whose foot right prints numbers[i] (0: no footline on that page,
// a plain frame) as "N / total" (or "N" when total is 0), with the output routine's rows.
func slideDeckNumbered(numbers []int, total int) furnPattern {
	setup := PageSetup{Width: 362.8, Height: 272.1, Left: 10, Right: 10, Top: 18, Bottom: 18, Columns: 1}
	pages := []LayoutPage{}
	record := furnRecord{}
	for index, number := range numbers {
		lines := [][]furnSpecWord{furnWords(11, 10, "Frame", "title"), furnWords(118, 29, "Some", "words", "on", "the", "frame")}
		if number > 0 {
			foot := []furnSpecWord{{text: itoa(number), x0: 338, x1: 345, y: 264, h: 5}}
			row := itoa(number)
			if total > 0 {
				foot = append(foot, furnSpecWord{text: "/", x0: 347, x1: 349, y: 264, h: 5},
					furnSpecWord{text: itoa(total), x0: 351, x1: 357, y: 264, h: 5})
				row += " / " + itoa(total)
			}
			lines = append(lines, foot)
			record[index+1] = []string{row}
		}
		slide := furnPageOf(lines)
		slide.Width, slide.Height = setup.Width, setup.Height
		pages = append(pages, slide)
	}
	return furnitureFromPages(pages, setup, furnRecordedPages(pages, record, nil), len(numbers))
}

// A deck whose frame numbers fall behind its pages (case 20261217-beamer-frame-numbers,
// slides/0017): a plain title and section frame print no footline and an overlay repeats its
// frame's number, so no folio offset reads; the frame number prints as Typst's frame count
// and the total as its frame total, from the first frame on, only where the Typst frame count
// is the recorded one (the total 6; without a total, the largest number, also 6).
func TestFrameNumbersBehindPages(t *testing.T) {
	foot := slideDeckNumbered([]int{0, 1, 2, 2, 3, 0, 4, 5, 5, 6}, 6).bandExpr("foot")
	for _, want := range []string{"let n = " + furnFrameCount + "; if n > 0 and " + furnFrameAll + " == 6 [", "#{str(n)} / " + furnFrameTotal} {
		if !strings.Contains(foot, want) {
			t.Errorf("frame foot = %q, want %q", foot, want)
		}
	}
	if strings.Contains(foot, "counter(page)") {
		t.Errorf("frame foot = %q prints the page counter", foot)
	}
	bare := slideDeckNumbered([]int{0, 1, 2, 2, 3, 0, 4, 5, 5, 6}, 0).bandExpr("foot")
	if !strings.Contains(bare, "if n > 0 and "+furnFrameAll+" == 6 [#{str(n)}]") {
		t.Errorf("bare frame foot = %q, want the frame count alone", bare)
	}
}

// What is no frame-number sequence keeps the page reading: numbers one per page (the page
// folio, TestRecordedSlideFootline), a number that falls (a year, a section number) or one
// that rises faster than the pages, and a sequence on too few pages.
func TestFrameNumbersNeedASequence(t *testing.T) {
	for name, numbers := range map[string][]int{
		"falls":     {0, 1, 2, 2, 1, 0, 3, 4, 4, 5},
		"jumps":     {0, 1, 2, 2, 7, 0, 8, 9, 9, 10},
		"few pages": {0, 0, 0, 1, 1, 0, 0, 0, 2, 0},
	} {
		if foot := slideDeckNumbered(numbers, 0).bandExpr("foot"); strings.Contains(foot, "heading.where") {
			t.Errorf("%s: foot = %q, want no frame count", name, foot)
		}
	}
	frames := []furnFrameRef{{page: 1, number: 1}, {page: 2, number: 2}, {page: 3, number: 3}}
	if furnFrameSequence(frames) {
		t.Errorf("a page sequence read as frames")
	}
}

// Only frame-number shapes count: a bare number, "N/M", "N / M".
func TestFrameShape(t *testing.T) {
	for words, want := range map[string]bool{"3": true, "3/16": true, "3 / 16": true, "(3)": true,
		"3 of 16": false, "Lecture 3": false, "3/16/2026": false, "x/16": false} {
		segment := furnSegment{words: strings.Fields(words)}
		if _, ok := furnFrameShape(&segment); ok != want {
			t.Errorf("%q read as a frame number: %v, want %v", words, ok, want)
		}
	}
}

// A deck whose total is the same on every page but no page total keeps it as recorded only
// in a deck; a paper's foot counts its pages (TestFolioBesideANumber).
func TestDeckTotalNeedsTheSameTotal(t *testing.T) {
	setup := PageSetup{Width: 362.8, Height: 272.1, Left: 10, Right: 10, Top: 18, Bottom: 18, Columns: 1}
	pages, rows := slideDeckPages(12, "/")
	rows[3].Text = "4/13"
	pages[3].Words[len(pages[3].Words)-1].Text = "13"
	record := furnRecordOf(rows)
	foot := furnitureFromPages(pages, setup, furnRecordedPages(pages, record, nil), furnRecordLastPage(record)).bandExpr("foot")
	first, later, _ := strings.Cut(foot, "} else")
	if strings.Contains(later, "12]") || strings.Contains(later, "13]") {
		t.Errorf("foot with differing totals = %q, want no total", foot)
	}
	if !strings.Contains(first, "12]") {
		t.Errorf("first page's foot = %q, want its own recorded line", first)
	}
}

// A recorded deck's lines print each segment at its recorded place, kept inside the block
// (slides/0029's infolines foot, slides/0015's head): a left segment by its left
// edge, a right one by its right edge, a centred one by its middle.
func TestPlacedDeckSegments(t *testing.T) {
	place := furnPlace{left: 10, right: 350}
	line := furnLine{segments: []furnSegment{
		{words: []string{"Author"}, folio: -1, class: "left", x0: 58, x1: 93},
		{words: []string{"Title"}, folio: -1, class: "centre", x0: 160, x1: 210},
		{words: []string{"Date"}, folio: -1, class: "right", x0: 300, x1: 330},
		{words: []string{"Wide"}, folio: -1, class: "right", x0: 340, x1: 360},
	}}
	got, ok := place.lineExpr(line, 0)
	want := "block(width: 100%)[#place(left, dx: 48pt)[Author]#place(center, dx: 5pt)[Title]" +
		"#place(right, dx: -20pt)[Date]#place(right, dx: 0pt)[Wide]" + furnStrut + "]"
	if !ok || got != want {
		t.Errorf("placed line = %q, want %q", got, want)
	}
	built := furnLine{segments: []furnSegment{{words: []string{furnFolioPlaceholder}, folio: 0, class: "right"}}}
	if _, ok := place.lineExpr(built, 0); ok {
		t.Errorf("a segment without a recorded extent was placed")
	}
	if left := (furnPlace{left: 10, right: 350}); left.anchorOffset(furnSegment{class: "left", x0: 2, x1: 30}) != 0 {
		t.Errorf("a left segment past the block's left edge is not kept inside")
	}
}

func (f furnPlace) anchorOffset(segment furnSegment) float64 {
	_, dx := f.anchor(segment)
	return dx
}

// A bare year is no frame number: the same on every page, it never rises (\date{2026} beside
// a frame number numbered page by page keeps the page folio; a year alone prints no count).
func TestYearIsNoFrameNumber(t *testing.T) {
	setup := PageSetup{Width: 362.8, Height: 272.1, Left: 10, Right: 10, Top: 18, Bottom: 18, Columns: 1}
	for _, withFolio := range []bool{true, false} {
		pages := []LayoutPage{}
		record := furnRecord{}
		for page := 1; page <= 6; page++ {
			lines := [][]furnSpecWord{furnWords(11, 10, "Frame", "title"), furnWords(118, 29, "Some", "words", "on", "the", "frame")}
			foot := []furnSpecWord{{text: "2026", x0: 250, x1: 270, y: 264, h: 5}}
			rows := []string{"2026"}
			if withFolio {
				foot = append(foot, furnSpecWord{text: itoa(page), x0: 338, x1: 345, y: 264, h: 5},
					furnSpecWord{text: "/", x0: 347, x1: 349, y: 264, h: 5}, furnSpecWord{text: "6", x0: 351, x1: 357, y: 264, h: 5})
				rows = append(rows, itoa(page)+" / 6")
			}
			lines = append(lines, foot)
			record[page] = rows
			slide := furnPageOf(lines)
			slide.Width, slide.Height = setup.Width, setup.Height
			pages = append(pages, slide)
		}
		foot := furnitureFromPages(pages, setup, furnRecordedPages(pages, record, nil), 6).bandExpr("foot")
		if strings.Contains(foot, "heading.where") {
			t.Errorf("with folio %v: foot = %q reads the year as a frame number", withFolio, foot)
		}
		if withFolio && (!strings.Contains(foot, "[2026]") || !strings.Contains(foot, "counter(page).display()")) {
			t.Errorf("year and page folio: foot = %q, want the year as text and the page folio", foot)
		}
	}
}

// The frame count compiled: a deck of four frame titles after an untitled title page prints
// 1/4 to 4/4 on the frame pages, where the record says 4 frames (0017's 16/16); a record of
// five frames over four titles prints no frame number at all, where the count would print every
// number one low, unless the record begins with frame 2 (the title page is a frame without a title,
// slides/0026's 2/29 to 29/29 over 28 titles): then the count starts there.
func TestFrameCountCompiled(t *testing.T) {
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	segment := furnSegment{words: []string{"1", "/", "4"}, folio: 0, total: 3, class: "right"}
	for _, c := range []struct {
		recorded, untitled int
		want               string
	}{{4, 0, "1/4 2/4 3/4 4/4"}, {5, 0, ""}, {5, 1, "2/5 3/5 4/5 5/5"}, {4, 1, "1/4 2/4 3/4 4/4"}, {6, 1, ""}} {
		segment.frames, segment.untitled = c.recorded, c.untitled
		source := "#set page(width: 362.8pt, height: 272.1pt, footer: align(right)[" + furnFrameText(segment) + "])\n" +
			"Title page\n" + strings.Repeat("#pagebreak()\n= Frame\nBody\n", 4)
		dir := t.TempDir()
		main := filepath.Join(dir, "main.typ")
		if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", main).CombinedOutput(); err != nil {
			t.Fatalf("typst compile: %v\n%s\n%s", err, output, source)
		}
		out, err := exec.Command(pdftotext, filepath.Join(dir, "main.pdf"), "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		printed := regexp.MustCompile(`\d+ */ *\d+`).FindAllString(string(out), -1)
		if got := strings.ReplaceAll(strings.Join(printed, " "), " / ", "/"); got != c.want {
			t.Errorf("%d recorded frames, %d untitled: prints %q, want %q", c.recorded, c.untitled, got, c.want)
		}
	}
}

// The frames before the first recorded number are counted in, in the whole line and in the folio alone.
func TestFrameNumbersFromTheSecondFrame(t *testing.T) {
	foot := slideDeckNumbered([]int{0, 2, 3, 3, 4, 5, 0, 6, 7, 7}, 0).bandExpr("foot")
	if want := "let untitled = 7 - " + furnFrameAll; !strings.Contains(foot, want) {
		t.Errorf("foot = %q, want %q", foot, want)
	}
	segment := furnSegment{words: []string{"2"}, class: "right", frames: 7, untitled: 1}
	if got := furnSegmentOfSig(furnFolioSig(segment)); got.class != "right" || got.frames != 7 || got.untitled != 1 {
		t.Errorf("the folio alone = %+v, want the frames of %+v", got, segment)
	}
}
