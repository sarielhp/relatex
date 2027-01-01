package mathml

import (
	"strconv"
	"strings"
	"testing"
)

// A row of nothing but fractions stands where its fractions say (papers4/0942): their lines are 3.94 above and 3.45 below it in a
// line of text, 6.77 and 6.86 in a display.
func TestRowsOfFractions(t *testing.T) {
	fraction := `<mfrac><mi>x</mi><mi>y</mi></mfrac>`
	for name, test := range map[string]struct {
		rows   []string
		glyphs string
		sizes  map[string]float64
		want   float64
	}{
		"the last row":             {[]string{"<mi>a</mi>", fraction}, "a@100 " + "x@112.06" + " y@119.45", map[string]float64{"x": 7, "y": 7}, 16},
		"the first row":            {[]string{fraction, "<mi>a</mi>"}, "x@96.06 y@103.45 a@116", map[string]float64{"x": 7, "y": 7}, 16},
		"all rows":                 {[]string{fraction, fraction}, "x@96.06 y@103.45 x@112.06 y@119.45", map[string]float64{"x": 7, "y": 7}, 16},
		"a display's fraction":     {[]string{"<mi>a</mi>", fraction}, "a@100 x@123.23 y@136.86", nil, 30},
		"half of a fraction":       {[]string{"<mi>a</mi>", "<mfrac><mi>x</mi><mrow/></mfrac>"}, "a@100 x@112.06", nil, 0},
		"a fraction in a script":   {[]string{"<mi>a</mi>", "<msup><mrow/>" + fraction + "</msup>"}, "a@100 x@112.06 y@119.45", nil, 0},
		"a fraction of a fraction": {[]string{"<mi>a</mi>", "<mfrac>" + fraction + "<mi>z</mi></mfrac>"}, "a@100 x@110 y@114 z@120", nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			glyphs := printed(test.glyphs)
			for at := range glyphs {
				if size := test.sizes[glyphs[at].Text]; size > 0 {
					glyphs[at].Size = size
				}
			}
			rows := ReadArrayRows(ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">`+arrayOf(test.rows...)+"</math>"), glyphs)
			if test.want == 0 {
				if len(rows) != 0 {
					t.Fatalf("rows read: %v", rows)
				}
				return
			}
			if len(rows) != 2 {
				t.Fatalf("%d rows", len(rows))
			}
			if got := 10 * (ems(t, rows[0].Depth) + ems(t, rows[1].Height)); got < test.want-0.05 || got > test.want+0.05 {
				t.Errorf("rows %.3f apart, printed %.3f", got, test.want)
			}
		})
	}
}

func ems(t *testing.T, text string) float64 {
	t.Helper()
	value, err := strconv.ParseFloat(strings.TrimSuffix(text, "em"), 64)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// A last \\ leaves an empty row, which has no line of its own: the rows before it are read all the same (papers4/1142).
func TestAnEmptyLastRow(t *testing.T) {
	read := func(rows ...string) int {
		return len(ReadArrayRows(ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">`+arrayOf(rows...)+"</math>"), printed("a@100 b@130")))
	}
	if got := read("<mi>a</mi>", "<mi>b</mi>", "<mrow/>"); got != 2 {
		t.Errorf("%d rows read before an empty one, want 2", got)
	}
	if got := read("<mi>a</mi>", "<mi>b</mi>", "<mi>c</mi>"); got != 0 {
		t.Errorf("%d rows read before one whose letter is not found, want 0", got)
	}
}
