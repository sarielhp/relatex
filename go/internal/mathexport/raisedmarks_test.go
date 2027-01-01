package mathexport

import "testing"

func TestRaisedMarksAreNoPowers(t *testing.T) {
	for _, row := range []struct {
		before, raised string
		mark           bool
	}{
		{"Maria Skorupska", "1", true}, {"Ming Li", "1,2", true}, {"Li Xu", "∗", true}, {"", "2", true}, {"United Kingdom", "♠", true},
		{"seconds (ms). ", "†", true}, {"chiefly from ", "90", true}, {"Ning", "†,a,b", true}, {"Božović", "(1)", true}, {"interior,", "1", true},
		{"about 10", "6", false}, {"15 Mpc", "2", false}, {"in cm", "2", false}, {"4 arcsec", "2", false}, {"mJy beam", "−1", false}, {"The R", "2", false},
		{"stars (62", "′′", false}, {"for 19.4 ", "∘", false}, {"(x + y)", "2", false}, {"", "T", true}, {"variable ", "x+1", false},
		{"galaxies per arcmin", "2", false}, {"the invariant mass", "2", false}, {"(length", "2", false}, {"In GeV", "2", false}, {"The SNR", "2", false},
		{"The Mpc", "3", false}, {"10 ", "6", false}, {"m ", "2", false}, {"Ming Li", "2", true}, {"United Kingdom", "3", true}, {"earlier study", "7", true},
		{"University, ", "2", true}, {"Ada Berg ", "2", true}, {"LA 70803, USA ", "2", true}, {"the USA", "2", false},
	} {
		if got := marksText(row.before, row.raised); got != row.mark {
			t.Errorf("%q, %q: %v", row.before, row.raised, got)
		}
	}
}

func TestARaisedMarkIsNamed(t *testing.T) {
	const open, end = `<math id='n'><semantics><mrow><msup>`, `</msup></mrow><annotation encoding='application/x-tex'>^1</annotation></semantics></math>`
	for in, want := range map[string]string{
		open + `<mrow/><mn>1</mn>` + end: open[:len(open)-6] + `<msup intent='$mark'><mrow/><mn arg='mark'>1</mn>` + end,
		open + `<mrow/><mrow><mn>1</mn><mo lspace='0'>,</mo><mo lspace='0'>∗</mo></mrow>` + end: open[:len(open)-6] +
			`<msup intent='$mark'><mrow/><mrow arg='mark'><mrow><mn>1</mn><mo lspace='0'>,</mo><mo intent='asterisk' lspace='0'>∗</mo></mrow></mrow>` + end,
		open + `<mi>x</mi><mn>1</mn>` + end: open + `<mi>x</mi><mn>1</mn>` + end,
	} {
		if got := NameRaisedMark(in, "Kingdom"); got != want {
			t.Errorf("%s\nwant %s", got, want)
		}
		if got := NameRaisedMark(in, "10"); got != in {
			t.Errorf("a power is named: %s", got)
		}
	}
}

// On the page a mark is no script: a reader that does not see its name says "to the eighth power" of a script on nothing.
func TestARaisedMarkIsNoScriptOnThePage(t *testing.T) {
	const open, end = `<math id='n'><semantics><mrow>`, `</mrow></semantics></math>`
	const raised, down = `<mpadded style='padding-top:0.363em;padding-inline-end:0.056em' voffset='0.363em'><mstyle displaystyle='false' scriptlevel='1'>`, `</mstyle></mpadded>`
	const quantity = `<mrow><mn>2.2</mn><mo>×</mo><msup><mn>10</mn><mrow><mo>−</mo><mn>3</mn></mrow></msup></mrow>`
	const minusOne = `<mrow><mo>−</mo><mn>1</mn></mrow>`
	for _, test := range []struct{ raised, before, want string }{
		{`<mn>8</mn>`, "Kingdom", raised + `<mn>8</mn>` + down},
		{`<mo>∗</mo>`, "Kingdom", raised + `<mo intent='asterisk'>∗</mo>` + down},
		{quantity, "", raised + quantity + down},
		{quantity, "Kingdom", ""},
		{`<mn>2</mn>`, "4 cm", ""},
		{minusOne, "", ""},
		{`<mo>∘</mo>`, "", ""},
	} {
		in := open + `<msup><mrow/>` + test.raised + `</msup>` + end
		want := in
		if test.want != "" {
			want = open + test.want + end
		}
		if got := SetRaisedMark(in, test.before); got != want {
			t.Errorf("%q: %s\nwant %s", test.before, got, want)
		}
	}
}
