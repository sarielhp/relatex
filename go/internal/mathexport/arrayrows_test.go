package mathexport

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

func pageRows(source string, rows []mathml.ArrayRow) string {
	root := ParsePaper(`<math xmlns="` + mathml.Namespace + `">` + source + `</math>`)
	SetArrayRows(root, rows)
	page := ProjectPageMeanings(root, map[string]any{}, nil, "", nil, func(ink string) string { return ink })
	return strings.ReplaceAll(page, " width='0pt'", "")
}

func TestRowsHaveTheirPrintedRoom(t *testing.T) {
	cell := func(content string) string { return "<mtd>" + content + "</mtd>" }
	small := `<mrow><mstyle displaystyle="false" scriptlevel="1"><mi>a</mi></mstyle></mrow>`
	source := "<mtable><mtr>" + cell("") + cell(small) + "</mtr><mtr>" + cell("<mi>b</mi>") + cell("") + "</mtr></mtable>"
	page := pageRows(source, []mathml.ArrayRow{{Path: "/math/mtable[1]/mtr[1]", Height: "0.7000em", Depth: "0.3500em"}})
	for _, want := range []string{
		"scriptlevel='1'><mrow><mspace depth='0.3500em' height='0.7000em'/><mi>a</mi>", // in the size of the letters
		"<mspace depth='0.36em' height='0.84em'/><mi>b</mi>",                           // a row without a record
	} {
		if !strings.Contains(page, want) {
			t.Errorf("no %s in %s", want, page)
		}
	}
	if count := strings.Count(page, "<mspace"); count != 2 {
		t.Errorf("%d struts in %s", count, page)
	}
}

// A row of nothing but a space gives its room to the row below, whose fraction reaches into it in print; a line above the
// blank row stays where it is (papers3/0697), one between the two says where the blank one ends.
func TestABlankRowLeavesItsRoomToTheNext(t *testing.T) {
	source := `<mtable%s><mtr><mtd><mi>a</mi></mtd></mtr><mtr><mtd><mspace width="90pt"/></mtd></mtr><mtr><mtd><mi>b</mi></mtd></mtr></mtable>`
	rooms := []mathml.ArrayRow{}
	for at, height := range []string{"1em", "0.3em", "1.2em"} {
		rooms = append(rooms, mathml.ArrayRow{Path: fmt.Sprintf("/math/mtable[1]/mtr[%d]", at+1), Height: height, Depth: "0em"})
	}
	for lines, want := range map[string]string{"": "<mspace depth='0em' height='1.5000em'/><mi>b</mi>", ` rowlines="solid none"`: "<mspace depth='0em' height='1.5000em'/><mi>b</mi>",
		` rowlines="none solid"`: "<mspace depth='0em' height='1.2em'/><mi>b</mi>"} {
		if page := pageRows(fmt.Sprintf(source, lines), rooms); !strings.Contains(page, want) {
			t.Errorf("%q: no %s in %s", lines, want, page)
		}
	}
}

func TestALineBetweenTwoRows(t *testing.T) {
	row := func(style string) *Node {
		row := parseRaw("<mtr><mtd/></mtr>")
		row.Elements()[0].SetAttribute("style", style)
		return row
	}
	for _, test := range []struct {
		upper, lower string
		between      bool
	}{
		{"border-top:0.4pt solid;border-inline-start:0.4pt solid", "border-inline-start:0.4pt solid", false},
		{"border-bottom:0.4pt solid", "", true},
		{"", "border-top:0.4pt dashed", true},
		{"border-top:" + doubleBorder, "", true}, // its room is taken from the blank row itself (belowLines)
	} {
		if between := ruledBetween(row(test.upper), row(test.lower)); between != test.between {
			t.Errorf("%q over %q: %v", test.upper, test.lower, between)
		}
	}
}

// The number of an equation does not hold its row open, a display of several rows keeps \jot between them (a row of its
// own leaves \jot to the block spacing), and an author's rowspacing stays.
func TestRowsOfDisplays(t *testing.T) {
	row := `<mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd><mtd><mi>x</mi></mtd></mtr>`
	for _, class := range []string{"align", "eqnarray", "gather", "multline"} {
		page := pageRows(`<mtable class="`+class+`">`+row+row+`</mtable>`, nil)
		if !strings.Contains(page, "<mspace depth='0.66em' height='0.84em'/><mi>x</mi>") {
			t.Errorf("%s multi-row: %s", class, page)
		}
	}
	if page := pageRows(`<mtable class="align">`+row+`</mtable>`, nil); !strings.Contains(page, "<mspace depth='0.36em' height='0.84em'/><mi>x</mi>") {
		t.Errorf("single-row align: %s", page)
	}
	if page := pageRows(`<mtable rowspacing="1em"><mtr><mtd><mi>x</mi></mtd></mtr></mtable>`, nil); strings.Contains(page, "<mspace") {
		t.Errorf("%s", page)
	}
}

// The printed height of a row under \hline\hline holds the room of the two lines, which the page's border has.
func TestARowUnderADoubleLineLeavesItsRoomToTheBorder(t *testing.T) {
	row := `<mtr><mtd><mi>x</mi></mtd></mtr>`
	rows := []mathml.ArrayRow{{Path: "/math/mtable[1]/mtr[1]", Height: "0.8400em", Depth: "0.3978em"},
		{Path: "/math/mtable[1]/mtr[2]", Height: "1.0422em", Depth: "0.3600em"}, {Path: "/math/mtable[1]/mtr[3]", Height: "0.8800em", Depth: "0.3600em"}}
	page := pageRows(`<mtable rowlines="double solid">`+row+row+row+`</mtable>`, rows)
	for _, want := range []string{"height='0.8400em'", "height='0.7922em'", "height='0.8800em'"} {
		if !strings.Contains(page, want) {
			t.Errorf("no %s in %s", want, page)
		}
	}
}

// A line of a \substack has no room at its sides; a browser leaves 0.4 em there.
func TestLinesOverEachOtherHaveNoRoomAtTheirSides(t *testing.T) {
	source := "<mtable><mtr><mtd><mi>a</mi></mtd></mtr><mtr><mtd><mi>b</mi></mtd></mtr></mtable>"
	for shut, want := range map[bool]int{true: 1, false: 0} {
		page := pageRows(source, []mathml.ArrayRow{{Path: "/math/mtable[1]/mtr[1]", Height: "0.7000em", Depth: "0.3500em", Close: shut}})
		if got := strings.Count(page, "padding-inline:0"); got != want {
			t.Errorf("%v: %d in %s", shut, got, page)
		}
	}
}
