package pagetext

import (
	"slices"
	"strings"
	"testing"
)

// False alarms found on papers of the stores, each with the fault next to it that must still be told.

// \textcircled{2}: the PDF names the circle as a mark over the digit.
func TestACircledNumber(t *testing.T) {
	if got := keys(atomsOf([]string{"2\u20dd"})); strings.Join(got, " ") != "2 ◯" {
		t.Errorf("atoms %q", got)
	}
	circled := strings.Replace(sentence, " ", " 2\u20dd ", 1)
	if found := Compare(Print{Words: printed(circled)}, shown(strings.Replace(sentence, " ", " 2 ◯ ", 1))); len(found) != 0 {
		t.Errorf("circled in both: %+v", found)
	}
	if found := Compare(Print{Words: printed(circled)}, shown(strings.Replace(sentence, " ", " 2 ", 1))); kinds(found) != "lost" {
		t.Errorf("without its circle: %+v", found)
	}
}

// The dots of a table of contents have a record as text and one as leaders.
func TestTheDotsOfLeadersAreNoWords(t *testing.T) {
	places := &Places{at: map[int]map[[2]int][]recorded{1: {cell(100, 100): {{kind: inText, char: "."}}, cell(200, 100): {{kind: inText, char: "."}}}},
		leader: map[int][]box{1: {{100, 98.9, 102.8, 100}}}}
	if own, _ := places.find(1, 100, 100, "."); own.kind != inPicture {
		t.Errorf("a dot of leaders: %+v", own)
	}
	if own, _ := places.find(1, 200, 100, "."); own.kind != inText {
		t.Errorf("a full stop: %+v", own)
	}
}

// The arrow of \overrightarrow is stretched by leaders, whose box reaches up to the baseline of the text above it
// (papers2/0477: "Leveraging" was read "Leveragin").
func TestALetterAboveAStretchedArrow(t *testing.T) {
	places := &Places{at: map[int]map[[2]int][]recorded{1: {cell(100, 100): {{kind: inText, char: "g"}}}},
		leader: map[int][]box{1: {{96, 100, 104, 106}}}}
	if own, _ := places.find(1, 100, 100, "g"); own.kind != inText {
		t.Errorf("a letter of the line above: %+v", own)
	}
	for _, char := range []string{"x", "−"} {
		if own, _ := places.find(1, 100, 100, char); own.kind != inPicture {
			t.Errorf("%s without a record in the leaders' box: %+v", char, own)
		}
	}
}

// Two short notes under each other in print, with links back between them on the page, far from there.
func TestShortNotesAreFoundWhereverTheyStand(t *testing.T) {
	filler := strings.Repeat("lorem ipsum dolor sit amet consectetur. ", 700)
	notes := "1 Corresponding author 2 Corresponding author"
	words := printed(notes + " " + filler)
	page := shown(filler + "1 Corresponding author ↩ 2 Corresponding author ↩")
	for index, word := range page.Words {
		if word.Text == "↩" {
			page.Words[index].In = []string{"backlinks"}
		}
	}
	for index := range page.Words[len(page.Words)-8:] {
		own := &page.Words[len(page.Words)-8+index]
		own.In = append(own.In, "note")
	}
	if found := Compare(Print{Words: words}, page); len(found) != 0 {
		t.Errorf("notes: %+v", found)
	}
	if found := Compare(Print{Words: words}, shown(filler)); kinds(found) != "lost" {
		t.Errorf("without the notes: %+v", found)
	}
}

func TestABoxThatScrollsToNothingIsMild(t *testing.T) {
	found := edgeFindings([]Beyond{{Where: "display", Count: 1, By: 119, Text: "x", Empty: true}})
	if len(found) != 1 || found[0].kind != "scrolls" || !strings.Contains(found[0].text, "119 px, with nothing to see there") {
		t.Errorf("%+v", found)
	}
}

// The letters of a listing stand in columns 0.6 em wide; letters with a space between them are parted.
func TestTheLettersOfAProgramInColumns(t *testing.T) {
	words := printed(sentence + " l i n e")
	place := func(step float64) {
		for index := range words[len(words)-4:] {
			own := &words[len(words)-4+index]
			own.X, own.Points = 100+float64(index)*step, 10
		}
	}
	place(6)
	if found := Compare(Print{Words: words}, shown(sentence+" line")); len(found) != 0 {
		t.Errorf("in columns: %+v", found)
	}
	place(9)
	if found := Compare(Print{Words: words}, shown(sentence+" line")); kinds(found) != "spacing" {
		t.Errorf("apart: %+v", found)
	}
}

// A narrow space between the columns: the last word of a caption stands no further from the next column than a space.
func TestTwoColumnsNearEachOther(t *testing.T) {
	var words []PrintedWord
	for row := range 21 {
		for x := 50; x < 280; x += 40 {
			words = append(words, PrintedWord{Page: 1, X: float64(x), Right: float64(x + 30), Y: float64(200 + row*12)})
		}
		for x := 290; x < 520; x += 40 {
			words = append(words, PrintedWord{Page: 1, X: float64(x), Right: float64(x + 30), Y: float64(200 + row*12)})
		}
	}
	boxes := Drawings{1: {{50, 50, 275, 180}, {292, 50, 510, 180}}}
	stacked := []ShownPicture{{0, 0, 220, 130, ""}, {0, 200, 210, 130, ""}}
	if got := pictureFindings(boxes, stacked, words); len(got) != 0 {
		t.Errorf("two columns: %+v", got)
	}
}

// \includegraphics[bb=...] shows a part of a graphic, whose whole box may leave the paper.
func TestAGraphicOfWhichAPartIsShown(t *testing.T) {
	page := func(own box) *recordPage {
		for side := range own {
			own[side] *= spPerBP
		}
		return &recordPage{Page: 1, Width: 600 * spPerBP, Height: 800 * spPerBP, Images: []box{own}}
	}
	if got := drawingsOf(page(box{76, -166, 547, 228})); len(got) != 0 {
		t.Errorf("beyond the paper: %v", got)
	}
	if got := drawingsOf(page(box{76, 100, 547, 228})); len(got) != 1 {
		t.Errorf("on the paper: %v", got)
	}
}

// The numbers of a program's lines are page furniture to the records; a page number on the page is still told.
func TestTheNumbersOfAProgramsLines(t *testing.T) {
	words := printed(sentence)
	body := words[len(words)-1]
	number := PrintedWord{Text: "71", Page: body.Page, X: 20, Y: body.Y, Decoration: true}
	page := shown(sentence)
	page.Words = append(page.Words, Word{Text: "71"})
	if got := kinds(Compare(Print{Words: append(slices.Clone(words), number)}, page)); got != "" {
		t.Errorf("a line's number: %s", got)
	}
	number.Y = body.Y + 300
	if got := kinds(Compare(Print{Words: append(slices.Clone(words), number)}, page)); got != "added" {
		t.Errorf("a page's number: %s", got)
	}
}

// \widehat{S} after a word: mutool names the accent before the space.
func TestTheAccentOfTheNextFormula(t *testing.T) {
	const text = `<page id="page1">
<font name="ABCDEF+cmr10" size="10">
<char c="a" quad="" x="10" y="10" color="#000000"/>
</font>
<font name="ABCDEF+cmex10" size="10">
<char c="&#x302;" quad="" x="15" y="10" color="#000000"/>
</font>
<font name="ABCDEF+cmr10" size="10">
<char c=" " quad="" x="15" y="10" color="#000000"/>
<char c="b" quad="" x="20" y="10" color="#000000"/>
</font>
</line>
</page>
`
	words, err := ReadWords(strings.NewReader(text), &Places{})
	if err != nil || len(words) != 2 || words[0].Text != "a" {
		t.Errorf("words %+v, %v", words, err)
	}
}

// mutool reads Rafii, set with the ligature fi, as Rafi.
func TestALetterAfterItsLigature(t *testing.T) {
	if normal("Rafii") != normal("Rafi") || normal("Hawaii") == normal("Hawai") {
		t.Errorf("%q %q", normal("Rafii"), normal("Hawaii"))
	}
}

// The number of a formula that the page has as a word stands before «(2)»: its bracket is not the printed one.
func TestTheBracketOfANumber(t *testing.T) {
	page := shown(sentence)
	words := page.Words
	page.Words = append(slices.Clone(words), Word{Text: "(3.8)", In: []string{"number"}})
	for _, text := range []string{"(2)", "There", "exists", "another", "constant"} {
		page.Words = append(page.Words, Word{Text: text})
	}
	if got := Compare(Print{Words: printed(sentence + " (2) There exists another constant")}, page); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestThePagesOfAnotherLayout(t *testing.T) {
	places := &Places{}
	for range 100 {
		places.count(1, "a", recorded{char: "a"})
		places.count(2, "a", recorded{char: "b"})
		places.count(3, "a", recorded{kind: inPicture})
	}
	places.count(4, "a", recorded{})
	if got := places.Unlike(); len(got) != 1 || !got[2] {
		t.Errorf("%v", got)
	}
}

// The mark of a sixth note is ∥ in print and ‖ on the page.
func TestTheTwoDoubleLines(t *testing.T) {
	if normal("∥") != normal("‖") || normal("∥") == normal("|") {
		t.Errorf("%q %q", normal("∥"), normal("‖"))
	}
}

// structured is a page of mutool's structured text of the lines, each a list of characters with their size and place.
func structured(lines ...string) string {
	return "<page id=\"page1\" width=\"612\" height=\"792\">\n" + strings.Join(lines, "") + "</page>\n"
}

func setIn(size, char, quad, place string) string {
	return "<font name=\"ABCDEF+NimbusRomNo9L-Regu\" size=\"" + size + "\">\n<char c=\"" + char + "\" quad=\"" + quad + "\" x=\"" + place + "\" y=\"10\" color=\"#000000\"/>\n</font>\n"
}

// A title in small capitals: the hyphen at the end of its line has the size of the capitals (papers2/0520).
func TestAWordInSmallCapitalsBrokenAtItsHyphen(t *testing.T) {
	first := setIn("17.3", "P", "", "10") + setIn("13.9", "Y", "", "20") + setIn("17.3", "-", "", "30") + "</line>\n"
	for size, want := range map[string]string{"17.2": "PY-PG", "13.9": "PY-PG", "9": "PY- PG"} {
		words, err := ReadWords(strings.NewReader(structured(first, setIn(size, "P", "", "10")+setIn("13.9", "G", "", "20")+"</line>\n")), &Places{})
		var texts []string
		for _, word := range words {
			texts = append(texts, word.Text)
		}
		slices.Sort(texts)
		wanted := strings.Fields(want)
		slices.Sort(wanted)
		if err != nil || !slices.Equal(texts, wanted) {
			t.Errorf("%s: %q, %v", size, texts, err)
		}
	}
}

// The second letter of the ligature ff has no record; the box of the figure over the caption reaches there (papers/0112).
func TestTheSecondLetterOfALigatureInTheBoxOfAFigure(t *testing.T) {
	places := &Places{at: map[int]map[[2]int][]recorded{1: {cell(20, 10): {{char: "f"}}, cell(10, 10): {{char: "o"}}}},
		figures: map[int][]box{1: {{0, 0, 100, 9}}}}
	line := setIn("10", "o", "10 0 20 0 10 9 20 9", "10") + setIn("10", "f", "20 0 25 0 20 9 25 9", "20")
	for quad, want := range map[string]string{"25 0 25 0 25 9 25 9": "off", "25 0 30 0 25 9 30 9": "of"} {
		words, err := ReadWords(strings.NewReader(structured(line+setIn("10", "f", quad, "25")+"</line>\n")), places)
		if err != nil || len(words) != 1 || words[0].Text != want {
			t.Errorf("%s: %+v, %v", quad, words, err)
		}
	}
}

// The long description of a figure is opened on demand and not printed; its words are no words of the text either, so that a word printed in two
// pieces ("Depth", "Pro") is not taken for one of its words.
func TestTheDescriptionOfAFigureIsNoAddedText(t *testing.T) {
	described := "Description of the figure The curve of the Depth falls to zero at five and stays there. "
	page := shown("The curve of DepthPro. " + described + "Figure 1: The curve.")
	for index := range page.Words[4 : 4+len(strings.Fields(described))] {
		page.Words[4+index].In = []string{"float", "described"}
	}
	if found := Compare(Print{Words: printed("The curve of Depth Pro. Figure 1: The curve.")}, page); kinds(found) != "spacing" {
		t.Errorf("%+v", found)
	}
}
