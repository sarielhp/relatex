package pagetext

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The reading of words from mutool's structured text, and the facts other than words.

type textPiece struct{ font, text string }

// readLines gives the words of lines of structured text, a character every 5 bp.
func readLines(t *testing.T, places *Places, lines ...[]textPiece) []string {
	t.Helper()
	text := `<page id="page1">` + "\n"
	for row, line := range lines {
		at := 0
		for _, own := range line {
			text += `<font name="ABCDEF+` + own.font + `" size="10">` + "\n"
			for _, char := range own.text {
				text += `<char c="` + string(char) + `" quad="` + strconv.Itoa(at*5) + ` 0 ` + strconv.Itoa(at*5+5) + ` 0" x="` + strconv.Itoa(at*5) + `" y="` + strconv.Itoa(row*12) + `" color="#000000">` + "\n"
				at++
			}
		}
		text += "</line>\n"
	}
	words, err := ReadWords(strings.NewReader(text), places)
	if err != nil {
		t.Fatal(err)
	}
	return printedTexts(words)
}

func plain(text string) []textPiece { return []textPiece{{"CMR10", text}} }

func TestAHyphenOfTheTextIsPartOfTheWord(t *testing.T) {
	if got := readLines(t, &Places{}, plain("a well-"), plain("known fact")); strings.Join(got, "|") != "a|well-known|fact" {
		t.Errorf("words %q", got)
	}
}

func TestAHyphenBeforeWhatDoesNotGoOnStays(t *testing.T) {
	got := readLines(t, &Places{}, plain("in gen-"), plain("Figure 2"))
	slices.Sort(got)
	if strings.Join(got, "|") != "2|Figure|gen-|in" {
		t.Errorf("words %q", got)
	}
}

// «sense-» in italic with its hyphen upright goes on in italic.
func TestABrokenWordIsKnownByTheFontOfItsLetters(t *testing.T) {
	got := readLines(t, &Places{}, []textPiece{{"CMTI10", "sense"}, {"CMR10", "-"}}, []textPiece{{"CMTI10", "inference"}})
	if strings.Join(got, "|") != "sense-inference" {
		t.Errorf("words %q", got)
	}
}

func TestThePiecesAreTheSameHoweverTheWordsAreParted(t *testing.T) {
	got := keys(atomsOf([]string{"(see", "[24].", "ﬁne", "´e", "10", "714"}))
	if want := []string{"(", "see", "[", "2", "4", "]", ".", "fine", "é", "1", "0", "7", "1", "4"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestTheSecondLetterOfALigatureIsToldFromTheFirst(t *testing.T) {
	trace := `<page number="1">` + "\n" + `<fill_text colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0">` + "\n" +
		`<span font="F" trm="10 0 0 10">` + "\n" + `<g unicode="f" glyph="1" x="5" y="5" adv=".5"/>` + "\n" +
		`<g unicode="f" glyph="1" x="5" y="5" adv="0"/>` + "\n</span>\n</fill_text>\n</page>\n"
	glyphs := readGlyphs(trace)[1]
	if len(glyphs) != 2 || glyphs[0].part != 0 || glyphs[1].part != 1 || glyphs[0].x != glyphs[1].x {
		t.Errorf("%+v", glyphs)
	}
}

func TestASlantedLineThePageLacks(t *testing.T) {
	trace := `<page number="3">` + "\n" + `<stroke_path linewidth=".4" transform="1 0 0 -1 92 98">` + "\n" +
		`<moveto x="0" y="40"/>` + "\n" + `<lineto x="43" y="0"/>` + "\n</stroke_path>\n" +
		`<stroke_path transform="1 0 0 1 0 0">` + "\n" + `<moveto x="0" y="5"/>` + "\n" + `<lineto x="90" y="5"/>` + "\n</stroke_path>\n</page>\n"
	lines := SlantedLines(trace, nil)
	if len(lines) != 1 || len(diagonalFindings(lines, 0)) != 1 || len(diagonalFindings(lines, 1)) != 0 {
		t.Errorf("lines %v", lines)
	}
	if inside := SlantedLines(trace, Drawings{3: {{80, 40, 150, 110}}}); len(inside) != 0 {
		t.Errorf("a line of a picture: %v", inside)
	}
}

func TestARunningHeadIsNotMissed(t *testing.T) {
	words := []PrintedWord{{Text: "Short title", Page: 1, Decoration: true}, {Text: "Short title", Page: 3, Decoration: true}}
	if got := decorationFindings(words, []Word{{Text: "Text"}}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestTheNoticesOfTheFirstPage(t *testing.T) {
	printed := []PrintedWord{{Text: "Preprint", Page: 1, Decoration: true}, {Text: "L", Page: 1, X: 60, Decoration: true}, {Text: "ATEX", Page: 1, X: 70, Decoration: true}, {Text: "2026", Page: 2, Decoration: true},
		{Text: "Text", Page: 1}}
	shown := []Word{}
	for _, text := range []string{"Preprint", "Preprint", "2026", "LATEX", "print"} {
		shown = append(shown, Word{Text: text, In: []string{"notices"}})
	}
	var left []string
	for _, word := range withoutNotices(printed, append(shown, Word{Text: "Text"})) {
		left = append(left, word.Text)
	}
	if strings.Join(left, " ") != "Preprint 2026 print Text" {
		t.Errorf("%q", left)
	}
}

// Print lists the report numbers in a row, the page one under the other (papers4/1126).
func TestReportNumbersUnderEachOther(t *testing.T) {
	head := []PrintedWord{{Text: "KA-TP-14,", Page: 1, Decoration: true}, {Text: "N3AS-26,", Page: 1, X: 60, Decoration: true}, {Text: "X-7", Page: 1, X: 120, Decoration: true}}
	shown := []Word{{Text: "KA-TP-14"}, {Text: "N3AS-26"}, {Text: "X-7"}}
	if got := decorationFindings(head, shown); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := decorationFindings(head, shown[:2]); len(got) != 1 {
		t.Errorf("a number that is not on the page: %+v", got)
	}
}

func TestABoxThatCutsOrRunsBeyondTheWindowIsTold(t *testing.T) {
	var boxes []Beyond
	for _, where := range []string{"table", "display", "text"} {
		boxes = append(boxes, Beyond{Where: where, Count: 1, By: 140, Text: "x"})
	}
	var got []string
	for _, one := range edgeFindings(boxes) {
		told, _, _ := strings.Cut(one.text, " stands")
		got = append(got, told)
	}
	if strings.Join(got, "|") != "a table|a display|the running text" || len(edgeFindings(nil)) != 0 {
		t.Errorf("%q", got)
	}
}

// The number of the first page stands on the line of a notice that has two lines (papers6/0538); any other number is missed.
func TestANoticeBesideThePageNumber(t *testing.T) {
	line := func(number string) []PrintedWord {
		return []PrintedWord{{Text: "This", Page: 1, Decoration: true}, {Text: "draft", Page: 1, X: 30, Decoration: true}, {Text: number, Page: 1, X: 400, Decoration: true}}
	}
	shown := []Word{{Text: "This"}, {Text: "draft"}, {Text: "was"}}
	if got := decorationFindings(line("1"), shown); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := decorationFindings(line("14"), shown); len(got) != 1 {
		t.Errorf("a number that is not on the page: %+v", got)
	}
}

// The hyphen TeX adds at the end of a line of the licence has no owner, and belongs to the licence (papers/1174).
func TestTheHyphenOfANoticeIsPartOfIt(t *testing.T) {
	kinds := func(owner int) string {
		page := recordPage{Page: 1}
		page.Glyphs.Text, page.Glyphs.DX, page.Glyphs.DY = []json.RawMessage{[]byte(`"a"`), []byte(`"-"`)}, []float64{0, 9e5}, []float64{0, 0}
		page.Glyphs.Owner, page.Glyphs.Slot, page.Glyphs.Flags = []int{owner, 0}, []int{1, 0}, []int{0, hyphenAdded}
		var found []string
		for _, own := range page.places(map[Furniture]bool{{1, 50, 1}: true}, nil, nil) {
			found = append(found, strconv.Itoa(int(own[0].kind)))
		}
		slices.Sort(found)
		return strings.Join(found, " ")
	}
	notice, text := strconv.Itoa(int(inFurniture)), strconv.Itoa(int(inText))
	if got := kinds(50); got != notice+" "+notice {
		t.Errorf("the hyphen of a notice: %s", got)
	}
	if got := kinds(7); got != text+" "+text {
		t.Errorf("a hyphen of the text: %s", got)
	}
}
