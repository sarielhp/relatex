package mathml

import (
	"fmt"
	"strings"
	"testing"
)

// The digits of a slanted fraction are smaller than the slash between them: the room of the row is stated in the size of the slash. In a small
// matrix the whole row is smaller, and the digits smaller still.
func TestRowOfSlantedFractions(t *testing.T) {
	small := func(level int, text string) string {
		return fmt.Sprintf(`<mstyle scriptlevel="%d"><mn>%s</mn></mstyle>`, level, text)
	}
	fraction := func(level int, above, below string) string {
		return `<mpadded voffset="2.4pt">` + small(level, above) + `</mpadded><mo>/</mo>` + small(level, below)
	}
	glyphs := printed("3@97.6 /@100 8@100 5@109.6 /@112 6@112")
	for index := range glyphs {
		if glyphs[index].Text != "/" {
			glyphs[index].Size = 7
		}
	}
	want := "mtr[1] 0.9400em 0.2300em; mtr[2] 0.9700em 0.3600em" // the digit above reaches 9.4 above the line
	inStyle := func(row string) string { return `<mstyle scriptlevel="1">` + row + `</mstyle>` }
	for name, source := range map[string]string{
		"in a display":      arrayOf(fraction(1, "3", "8"), fraction(1, "5", "6")),
		"in a small matrix": arrayOf(inStyle(fraction(2, "3", "8")), inStyle(fraction(2, "5", "6"))),
	} {
		got := []string{}
		for _, row := range ReadArrayRows(ParsePaper(`<math xmlns="`+Namespace+`">`+source+`</math>`), glyphs) {
			got = append(got, row.Path[strings.LastIndex(row.Path, "/")+1:]+" "+row.Height+" "+row.Depth)
		}
		if strings.Join(got, "; ") != want {
			t.Errorf("%s: %s, want %s", name, strings.Join(got, "; "), want)
		}
	}
}
