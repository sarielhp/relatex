package mathml

import "testing"

// A row that holds only an array stands where the middle of the array says (papers6/1455): the lines c and d, 14 apart, under a line 28 above
// the first of them. The array reaches from 8.4 above c to 3.6 below d, and its middle lies 2.5 above the line.
func TestRowsOfOnlyAnArray(t *testing.T) {
	inner := arrayOf("<mi>c</mi>", "<mi>d</mi>")
	for name, test := range map[string]struct {
		row    string
		glyphs string
		want   float64
	}{
		"an array alone":          {inner, "a@100 c@128 d@142", 35.1},
		"a sign beside it":        {inner + "<msup><mrow/><mi>x</mi></msup>", "a@100 c@128 d@142 x@130", 0},
		"two arrays beside":       {inner + arrayOf("<mi>e</mi>", "<mi>f</mi>"), "a@100 c@128 d@142 e@128 f@142", 0},
		"above the line before":   {inner, "a@200 c@128 d@142", 0},
		"an array that is unread": {inner, "a@100 c@128", 0},
	} {
		t.Run(name, func(t *testing.T) {
			rows := ReadArrayRows(ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML">`+arrayOf("<mi>a</mi>", test.row)+"</math>"), printed(test.glyphs))
			outer := []ArrayRow{}
			for _, row := range rows {
				if len(row.Path) == len("/math/mtable[1]/mtr[1]") {
					outer = append(outer, row)
				}
			}
			if test.want == 0 {
				if len(outer) != 0 {
					t.Fatalf("rows read: %v", outer)
				}
				return
			}
			if len(outer) != 2 {
				t.Fatalf("%d rows", len(outer))
			}
			if got := 10 * (ems(t, outer[0].Depth) + ems(t, outer[1].Height)); got < test.want-0.1 || got > test.want+0.1 {
				t.Errorf("rows %.3f apart, want %.3f", got, test.want)
			}
		})
	}
}
