package pagetext

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// Where blocks stand across the page, and the heights of those beside each other: planted faults, and each kind of false alarm met in papers.

// letters26 make words that differ from each other.
const letters26 = "abcdefghijklmnopqrstuvwxyz"

// setting is a print and its page as they are made block by block.
type setting struct {
	print Print
	page  Page
}

// add sets a block: its printed lines from side to side, and the lines the page draws of it, in a room from 100 to 900 px.
func (s *setting) add(printed [][2]float64, block Block) {
	block.Left, block.Right = 100, 900
	number := len(s.page.Blocks)
	s.page.Blocks = append(s.page.Blocks, block)
	for _, line := range printed {
		s.print.Lines = append(s.print.Lines, PrintedLine{1, line[0], line[1], float64(12 * len(s.print.Lines)), 10})
		at := len(s.print.Lines)
		for word := range 2 {
			text := "word" + strings.Repeat(string(letters26[at%26]), 1+at/26) + strings.Repeat("x", word+1)
			s.print.Words = append(s.print.Words, PrintedWord{Text: text, Page: 1, X: line[0] + float64(word*20), Y: float64(12 * at), Points: 10, Line: at})
			s.page.Words = append(s.page.Words, Word{Text: text, Block: number, Number: len(s.page.Words), Top: float64(30 * at), Size: 18})
		}
	}
}

// text is a paragraph of full lines from 100 to 500 bp, with an indent of 15.
func (s *setting) text() {
	s.add([][2]float64{{115, 500}, {100, 500}, {100, 500}, {100, 500}, {100, 500}, {100, 260}}, Block{Lines: [][2]float64{{100, 880}, {100, 890}, {100, 400}}})
}

func (s *setting) found() string {
	var all []string
	for _, one := range Compare(s.print, s.page) {
		all = append(all, one.Kind+": "+one.Text[strings.LastIndex(one.Text, "»")+len("»"):])
	}
	return strings.Join(all, "|")
}

var (
	drawnLeft   = [][2]float64{{100, 850}, {100, 500}}
	drawnCentre = [][2]float64{{110, 890}, {300, 700}}
)

const (
	leftOnPage   = "middle:  is printed in the middle, on the page at the left"
	middleOnPage = "middle:  is printed at the left, on the page in the middle"
)

func TestBlocksInTheMiddle(t *testing.T) {
	for name, one := range map[string]struct {
		printed [][2]float64
		block   Block
		want    string
	}{
		// The institutes of a REVTeX title (papers3/0786, papers/0020): one line each, and one of three.
		"a line in the middle, drawn at the left":      {[][2]float64{{150, 450}}, Block{Lines: drawnLeft}, leftOnPage},
		"nearly as wide as the text":                   {[][2]float64{{120.2, 480}}, Block{Lines: drawnLeft}, leftOnPage},
		"several lines":                                {[][2]float64{{160, 440}, {170, 430}, {150, 450}}, Block{Lines: drawnLeft}, leftOnPage},
		"a stray space of the author":                  {[][2]float64{{160, 440}, {125, 465}, {194, 418}}, Block{Lines: drawnLeft}, leftOnPage},
		"drawn in the middle":                          {[][2]float64{{160, 440}, {170, 430}, {150, 450}}, Block{Lines: drawnCentre}, ""},
		"the page fills its lines":                     {[][2]float64{{150, 450}}, Block{Lines: [][2]float64{{100, 890}}}, ""},
		"at the left, drawn in the middle":             {[][2]float64{{100, 350}}, Block{Lines: drawnCentre}, middleOnPage},
		"a paragraph drawn in the middle":              {[][2]float64{{115, 500}, {100, 300}}, Block{Lines: drawnCentre}, middleOnPage},
		"at the left in both":                          {[][2]float64{{100, 350}}, Block{Lines: drawnLeft}, ""},
		"full lines drawn in the middle":               {[][2]float64{{100, 500}, {100, 500}}, Block{Lines: drawnCentre}, ""},
		"a heading, at the left by design":             {[][2]float64{{150, 450}}, Block{Lines: drawnLeft, Heading: true}, ""},
		"a caption":                                    {[][2]float64{{150, 450}}, Block{Lines: drawnLeft, In: []string{"float", "caption"}}, ""},
		"a cell of a table":                            {[][2]float64{{150, 450}}, Block{Lines: drawnLeft, Cell: true}, ""},
		"an item":                                      {[][2]float64{{150, 450}}, Block{Lines: drawnLeft, Item: true}, ""},
		"a line off the axis":                          {[][2]float64{{150, 447}}, Block{Lines: drawnLeft}, ""},
		"a line in no room":                            {[][2]float64{{20, 580}}, Block{Lines: drawnLeft}, ""},
		"an indent as wide as what is left (4/1095)":   {[][2]float64{{115, 485}}, Block{Lines: drawnLeft}, ""},
		"two lines of an entry that hang (6/0836)":     {[][2]float64{{105, 500}, {120, 480}}, Block{Lines: drawnLeft}, ""},
		"an entry of several lines (3/0563)":           {[][2]float64{{105, 495}, {122, 490}, {122, 478}}, Block{Lines: drawnLeft}, ""},
		"an indented first line, a formula (6/1043)":   {[][2]float64{{113, 490}, {102, 498}}, Block{Lines: drawnLeft}, ""},
		"an author in a box beside others (0097)":      {[][2]float64{{112, 200}}, Block{Lines: drawnCentre}, ""},
		"beside a line of the page that has no place":  {[][2]float64{{150, 450}}, Block{}, ""},
		"a short first line, the second at the left":   {[][2]float64{{150, 450}, {100, 380}}, Block{Lines: drawnLeft}, ""},
		"lines that begin at one place inside the box": {[][2]float64{{130, 470}, {145, 455}, {145, 450}}, Block{Lines: drawnLeft}, ""},
	} {
		var own setting
		own.text()
		own.text()
		own.add(one.printed, one.block)
		if got := own.found(); got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}

// The entries of the references begin at one place and go on at another; the lines of an abstract are narrower than the text and end where
// it does (papers3/0812).
func TestLinesOfANarrowerRoomAreNotInTheMiddle(t *testing.T) {
	var own setting
	own.text()
	own.add([][2]float64{{130, 470}, {130, 470}, {130, 470}, {130, 470}}, Block{Lines: [][2]float64{{100, 890}}})
	own.add([][2]float64{{130, 470}}, Block{Lines: drawnLeft})
	if got := own.found(); got != "" {
		t.Errorf("a line of the abstract: %q", got)
	}
	// A line at the left edge of the abstract does not stand in the middle on the page (papers4/0991).
	own.add([][2]float64{{130, 350}}, Block{Lines: drawnCentre})
	if got := own.found(); got != middleOnPage {
		t.Errorf("a line at its left edge: %q", got)
	}
}

// The room of the text may be seen on the other pages alone (papers/0020), and the lines of a block on two pages have no axis.
func TestTheRoomOfTheDocument(t *testing.T) {
	var own setting
	own.text()
	own.text()
	own.add([][2]float64{{150, 450}}, Block{Lines: drawnLeft})
	last := &own.print.Lines[len(own.print.Lines)-1]
	last.Page = 2
	if got := own.found(); got != leftOnPage {
		t.Errorf("a page without full lines: %q", got)
	}
	own.add([][2]float64{{160, 440}, {120, 480}, {170, 430}}, Block{Lines: drawnLeft})
	own.print.Lines[len(own.print.Lines)-1].Page = 3
	if got := own.found(); got != leftOnPage {
		t.Errorf("a block on two pages: %q", got)
	}
}

// Two blocks of the page whose words stand on one printed line are cells, or stand beside each other in print.
func TestBlocksThatShareAPrintedLine(t *testing.T) {
	var own setting
	own.text()
	own.text()
	own.add([][2]float64{{150, 450}}, Block{Lines: drawnLeft})
	own.page.Blocks = append(own.page.Blocks, Block{Left: 100, Right: 900, Lines: drawnLeft})
	own.page.Words[len(own.page.Words)-1].Block++
	if got := own.found(); got != "" {
		t.Errorf("%q", got)
	}
}

// Two authors beside each other, printed at one height (papers6/1039).
func TestBlocksBesideEachOther(t *testing.T) {
	for name, one := range map[string]struct {
		printed, drawn float64
		want           string
	}{
		"16 px lower":                   {0, 16, "level:  beside it, on the page 16 px lower"},
		"higher":                        {0, -30, "level:  beside it, on the page 30 px higher"},
		"at one height":                 {0, 0, ""},
		"a few pixels":                  {0.5, 5, ""},
		"at different heights in print": {12, 16, ""},
	} {
		inPrint, page := printed("Anna Bertha"), shown("Anna Bertha")
		inPrint[1].Y += one.printed
		for index := range page.Words {
			page.Words[index].Number, page.Words[index].Size = index, 16
		}
		page.Words[1].Top += one.drawn
		page.Beside = [][2]int{{0, 1}, {1, 7}}
		found := Compare(Print{Words: inPrint, Lines: []PrintedLine{{Page: 1}}}, page)
		got := ""
		if len(found) > 0 {
			got = found[0].Kind + ": " + found[0].Text[strings.LastIndex(found[0].Text, "»")+len("»"):]
		}
		if len(found) > 1 || got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}

// signs gives the structured text of a line: each sign 5 bp wide, at a place and on a line of its own.
func signs(attributes, size string, places ...[3]any) string {
	text := "<line " + attributes + ">\n<font name=\"CMR10\" size=\"" + size + "\">\n"
	for _, one := range places {
		text += fmt.Sprintf("<char c=\"%v\" quad=\"%v 0 %d 0 0 0 0 0\" x=\"%v\" y=\"%v\"/>\n", one[0], one[1], one[1].(int)+5, one[1], one[2])
	}
	return text + "</line>\n"
}

func TestThePrintedLines(t *testing.T) {
	const across = `dir="1 0"`
	places := &Places{at: map[int]map[[2]int][]recorded{1: {cell(10, 200): {{kind: inFurniture, char: "h"}}, cell(300, 60): {{kind: inFormula, char: "y"}}}}}
	text := structured(
		// A raised mark, then its line in another piece: one line.
		signs(across, "7", [3]any{"1", 50, 56}), signs(across, "10", [3]any{"a", 55, 60}, [3]any{"b", 60, 60}),
		// The line of a formula is as wide as its signs.
		signs(across, "10", [3]any{"y", 300, 60}),
		// The next line, whose last word goes on below.
		signs(across, "10", [3]any{"c", 50, 72}, [3]any{"-", 55, 72}), signs(across, "10", [3]any{"d", 50, 84}),
		// The head of the page and a line that runs upwards are none.
		signs(across, "10", [3]any{"h", 10, 200}), signs(`dir="0 -1"`, "10", [3]any{"u", 10, 300}, [3]any{"v", 10, 290}))
	words, err := ReadWords(strings.NewReader(text), places)
	if err != nil {
		t.Fatal(err)
	}
	want := []PrintedLine{{1, 50, 305, 60, 10}, {1, 50, 60, 72, 10}, {1, 50, 55, 84, 10}}
	if fmt.Sprint(places.Lines()) != fmt.Sprint(want) {
		t.Errorf("lines %v, want %v", places.Lines(), want)
	}
	on := map[string][2]int{}
	for _, word := range words {
		on[word.Text] = [2]int{word.Line, word.Ends}
	}
	if fmt.Sprint(on) != fmt.Sprint(map[string][2]int{"1": {1, 0}, "ab": {1, 0}, "c-d": {2, 3}, "h": {0, 0}, "uv": {0, 0}}) {
		t.Errorf("words %v", on)
	}
}

func TestTheRoomsOfTwoColumns(t *testing.T) {
	var lines []PrintedLine
	for range 3 {
		lines = append(lines, PrintedLine{1, 50, 290, 0, 10}, PrintedLine{1, 310, 550, 0, 10})
	}
	rooms := newLayout(lines).rooms[1]
	if whole := rooms[len(rooms)-1]; len(rooms) != 3 || math.Abs(whole.middle()-300) > 0.01 {
		t.Errorf("rooms %v", rooms)
	}
}
