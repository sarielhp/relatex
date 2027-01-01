package pagetext

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Planted faults taken from the prototype's tests of single rules.

func TestTwoFiguresInTwoColumnsAreNoRow(t *testing.T) {
	line := func(down float64, from, to int) []PrintedWord {
		var found []PrintedWord
		for x := from; x < to; x += 40 {
			found = append(found, PrintedWord{Page: 1, X: float64(x), Right: float64(x + 30), Y: down})
		}
		return found
	}
	// A table over both columns at the head of the page.
	var head []PrintedWord
	for row := range 5 {
		head = append(head, line(float64(-60+row*12), 50, 550)...)
	}
	var two, full []PrintedWord
	for row := range 21 {
		down := float64(200 + row*12)
		two = append(append(two, line(down, 50, 280)...), line(down, 320, 550)...)
		full = append(full, line(down, 50, 550)...)
	}
	boxes := Drawings{1: {{60, 50, 280, 180}, {330, 50, 540, 180}}}
	stacked := []ShownPicture{{0, 0, 220, 130, ""}, {0, 200, 210, 130, ""}}
	for name, one := range map[string]struct {
		words []PrintedWord
		want  int
	}{"two columns": {two, 0}, "two columns under a table": {slices.Concat(head, two), 0}, "one column under a table": {slices.Concat(head, full), 1}, "one column": {full, 1}, "a caption of both": {slices.Concat(two, line(190, 90, 500)), 1}} {
		if got := pictureFindings(boxes, stacked, one.words); len(got) != one.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestPicturesOfTwoFiguresMayStandOneUnderTheOther(t *testing.T) {
	boxes := Drawings{1: {{60, 50, 280, 180}, {330, 50, 540, 180}}}
	for _, one := range []struct {
		first, second string
		want          int
	}{{"a", "b", 0}, {"a", "a", 1}, {"a", "", 1}} {
		shown := []ShownPicture{{0, 0, 220, 130, one.first}, {0, 200, 210, 130, one.second}}
		if got := pictureFindings(boxes, shown, nil); len(got) != one.want {
			t.Errorf("figures %q and %q: %+v", one.first, one.second, got)
		}
	}
}

func TestThePageNumbersOfAContentsListAreNoLostLinks(t *testing.T) {
	list := func(numbers ...string) []PrintedLink {
		var links []PrintedLink
		for index, number := range numbers {
			links = append(links, PrintedLink{Page: 1, Words: number, Dest: "section." + strconv.Itoa(index+1), Line: "A title"})
		}
		return links
	}
	for _, one := range []struct {
		name  string
		links []PrintedLink
		want  int
	}{
		{"a list of contents", list("2", "3", "3", "7", "10", "12"), 0},
		{"four numbers are no list", list("2", "3", "3", "7"), 4},
		{"the numbers of the sections", list("1", "2", "3", "4", "5"), 5},
		{"numbers that fall", list("2", "3", "12", "7", "10"), 5},
		{"another number behind the list", append(list("2", "3", "3", "7", "10"), PrintedLink{Page: 1, Words: "16", Dest: "cite.x", Line: "x"}), 1},
	} {
		if got := linkFindings(one.links, nil); len(got) != one.want {
			t.Errorf("%s: %d, want %d", one.name, len(got), one.want)
		}
	}
}

func TestAnExponentMayStandBeforeItsIndex(t *testing.T) {
	shown := []ShownLink{{Text: "4.3. Rescaled FUP involving Fhani", Href: "#a"}}
	for words, want := range map[string]int{"4.3. Rescaled FUP involving Fanih": 0, "4.3. Rescaled FUP involving Fanix": 1, "4.3. Resacled FUP involving Fhani": 1} {
		count := 0
		for _, one := range linkFindings([]PrintedLink{{Page: 1, Words: words, Dest: "subsection.4.3", Line: words}}, shown) {
			if one.kind == "link" {
				count++
			}
		}
		if count != want {
			t.Errorf("%s: %d", words, count)
		}
	}
	if got := linkFindings([]PrintedLink{{Page: 1, Words: "a@b.org", URI: "mailto:"}}, shown); len(got) != 0 {
		t.Errorf("an empty address: %+v", got)
	}
}

func TestALinkToAPanelIsRightAtThePanelAndItsFigure(t *testing.T) {
	printed := []PrintedLink{{Page: 1, Words: "3a", Dest: "figure.caption.4"}}
	for target, want := range map[string]int{"(a) Equal loss": 0, "Figure 3: Scaling of the three.": 0, "(b) Equal data": 1,
		"Figure 31: Another.": 1, "Figure 4: Another.": 1} {
		if got := linkFindings(printed, []ShownLink{{Text: "3a", Href: "#a", Target: &target}}); len(got) != want {
			t.Errorf("%q: %+v", target, got)
		}
	}
}

func TestEachFontHasItsOwnBrokenWord(t *testing.T) {
	type piece struct {
		size int
		text string
	}
	text := `<page id="page1">` + "\n"
	for row, line := range [][]piece{{{10, "the cali-"}}, {{6, "1"}, {8, "Calibra-"}}, {{8, "tion"}}, {{10, "bration"}}} {
		at := 0
		for _, own := range line {
			text += `<font name="CMR" size="` + strconv.Itoa(own.size) + `">` + "\n"
			for _, char := range own.text {
				at++
				text += `<char c="` + string(char) + `" quad="" x="` + strconv.Itoa(at*5) + `" y="` + strconv.Itoa(row*12) + `" color="#000000">` + "\n"
			}
		}
		text += "</line>\n"
	}
	words, err := ReadWords(strings.NewReader(text), &Places{})
	got := printedTexts(words)
	slices.Sort(got)
	if err != nil || strings.Join(got, " ") != "1Calibra-tion cali-bration the" {
		t.Errorf("words %q, %v", got, err)
	}
}

func TestARecordMadeElsewhere(t *testing.T) {
	record := func(chars ...string) *Places {
		var found []recorded
		for index, char := range chars {
			own := recorded{kind: inText, char: char}
			if index == len(chars)-1 {
				own.kind = inFormula
			}
			found = append(found, own)
		}
		return &Places{at: map[int]map[[2]int][]recorded{1: {cell(100, 100): found}}, formulaSigns: map[int]map[string]bool{}}
	}
	alone := record("≈")
	if own, ok := alone.find(1, 100, 100, "n"); !ok || own.told != toldStray {
		t.Errorf("a sign of mathematics over a letter: %+v %v", own, ok)
	}
	if own, ok := alone.find(1, 200, 100, "≈"); !ok || own.kind != inFormula || own.told != toldSign {
		t.Errorf("a sign the formulas have: %+v %v", own, ok)
	}
	if _, ok := alone.find(1, 200, 100, "±"); ok {
		t.Error("a sign no formula has")
	}
	both := record("n", "≈")
	if own, _ := both.find(1, 100, 100, "n"); own.kind != inText {
		t.Errorf("the printed character's record speaks: %+v", own)
	}
	if own, _ := both.find(1, 100, 100, "≈"); own.kind != inFormula {
		t.Errorf("the printed sign's record speaks: %+v", own)
	}
}

func TestTheLineAtADestinationBeginsInItsOwnColumn(t *testing.T) {
	words := []PrintedWord{{Text: "and", X: 255, Right: 263, Y: 605}, {Text: "are", X: 272, Right: 280, Y: 605},
		{Text: "Best,", X: 305, Right: 313, Y: 614}, {Text: "P.", X: 332, Right: 340, Y: 614}}
	var begins []string
	for _, word := range words {
		if !follows(word, words, 250) {
			begins = append(begins, word.Text)
		}
	}
	if strings.Join(begins, " ") != "and Best, P." {
		t.Errorf("begins %q", begins)
	}
}

// The duck at the end of each proof is as square as the figures behind it, and not one of them (books/0004, page 106).
func TestTheMarkOfAProofIsNoFigure(t *testing.T) {
	drawings := Drawings{1: {{0, 0, 80, 80}, {100, 0, 180, 80}}}
	marks := []ShownPicture{{Left: 870, Top: 100, Width: 14, Height: 14}, {Left: 870, Top: 300, Width: 14, Height: 14}}
	figures := []ShownPicture{{Left: 100, Top: 500, Width: 110, Height: 110}, {Left: 230, Top: 500, Width: 110, Height: 110}}
	if found := pictureFindings(drawings, append(slices.Clone(marks), figures...), nil); len(found) != 0 {
		t.Errorf("found %+v", found)
	}
	if found := pictureFindings(drawings, marks, nil); len(found) != 2 {
		t.Errorf("with the marks alone: %+v", found)
	}
}
