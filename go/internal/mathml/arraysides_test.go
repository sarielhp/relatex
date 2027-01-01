package mathml

import "testing"

// The lines of a \substack have the next sign of the formula right behind them, those of an array the room of its column (papers2/0441).
func TestSidesOfLinesOverEachOther(t *testing.T) {
	const sign, after = `<munder><mo movablelimits="true">∑</mo>`, `</munder><mo stretchy="false">(</mo><mi>x</mi>`
	lines := arrayOf("<mi>a</mi><mi>b</mi>", "<mi>c</mi>")
	kern := `<mspace width="-4.981pt"/>`
	// The rows end at 40, and the bracket begins behind them.
	glyphs := func(bracket float64) []PrintedGlyph {
		found := printed("∑@92 a@110 b@110 c@118 (@100 x@100")
		for index, left := range []float64{25, 30, 35, 32, bracket, bracket + 4} {
			found[index].Left, found[index].Right = left, left+5
		}
		return found
	}
	for name, one := range map[string]struct {
		source  string
		bracket float64
		want    bool
	}{
		"a substack":                {sign + lines + after, 40.5, true},
		"before a relation":         {sign + lines + after, 43.3, true},
		"an array":                  {sign + lines + after, 45, false},
		"under a wider sign":        {sign + lines + after, 52, false},
		"a sign that is not behind": {sign + lines + after, 20, false},
		"a matrix takes it back":    {"<mrow>" + kern + lines + kern + `<mo stretchy="false">(</mo><mi>x</mi></mrow>`, 40, false},
		"two columns":               {sign + arrayOf("<mi>a</mi>&<mi>b</mi>", "<mi>c</mi>&") + after, 40.5, false},
		"nothing behind it":         {sign + lines + "</munder>", 40.5, false},
	} {
		rows := ReadArrayRows(ParsePaper(`<math xmlns="`+Namespace+`">`+one.source+`</math>`), glyphs(one.bracket))
		if len(rows) != 2 || rows[0].Close != one.want || rows[1].Close != one.want {
			t.Errorf("%s: %+v", name, rows)
		}
	}
}
