package mathexport

import (
	"strings"
	"testing"
)

// Two signs pushed together are one double-struck letter in a row of its own that says so; they stay as printed.
func TestStruckLettersMadeByHand(t *testing.T) {
	back := func(width string) string { return `<mspace width="-` + width + `"/>` }
	pulled := func(width string) string { return "<mspace style='margin-inline-start:-" + width + "' width='0pt'/>" }
	for _, test := range []struct{ name, body, want string }{
		{`I\!B`, `<mi>𝐼</mi>` + back("0.167em") + `<mi>𝐵</mi>`,
			"<mrow intent='double-struck-B'><mi>𝐼</mi>" + pulled("0.167em") + "<mi>𝐵</mi></mrow>"},
		{`I\!\!R^2`, `<mi>𝐼</mi>` + back("0.167em") + back("0.167em") + `<msup><mi>𝑅</mi><mn>2</mn></msup>`,
			"<mrow intent='$speech-d1'><mi>𝐼</mi>" + pulled("0.167em") + pulled("0.167em") +
				"<msup arg='speech-d1'><mi intent='double-struck-R'>𝑅</mi><mn>2</mn></msup></mrow>"},
		{`1\hskip-2.5pt{\rm l}`, `<mn>1</mn>` + back("2.5pt") + `<mi mathvariant="normal">l</mi>`,
			"<mrow intent='double-struck-1'><mn>1</mn>" + pulled("2.5pt") + "<mi mathvariant='normal'>l</mi></mrow>"},
		{`1\!\!1_A`, `<mn>1</mn>` + back("0.334em") + `<msub><mn>1</mn><mi>𝐴</mi></msub>`,
			"<mrow intent='$speech-d1'><mn>1</mn>" + pulled("0.334em") + "<msub arg='speech-d1'><mn intent='indicator'>1</mn><mi>𝐴</mi></msub></mrow>"},
		{`{1\!\!1}_A`, `<msub><mrow><mn>1</mn>` + back("0.334em") + `<mn>1</mn></mrow><mi>𝐴</mi></msub>`,
			"<msub><mrow><mrow intent='indicator'><mn>1</mn>" + pulled("0.334em") + "<mn>1</mn></mrow></mrow><mi>𝐴</mi></msub>"},
		{`the abbreviation I\!P\!R`, `<mi>𝐼</mi>` + back("0.167em") + `<mi>𝑃</mi>` + back("0.167em") + `<mi>𝑅</mi>`,
			"<mi>𝐼</mi>" + pulled("0.167em") + "<mi>𝑃</mi>" + pulled("0.167em") + "<mi>𝑅</mi>"},
		{`I\!R\!(`, `<mi>𝐼</mi>` + back("0.167em") + `<mi>𝑅</mi>` + back("0.167em") + `<mo>+</mo>`,
			"<mrow intent='double-struck-R'><mi>𝐼</mi>" + pulled("0.167em") + "<mi>𝑅</mi></mrow>" + pulled("0.167em") + "<mo>+</mo>"},
		{`I\!B(u)`, `<mi>𝐼</mi>` + back("0.167em") + `<mi>𝐵</mi><mo lspace="0" rspace="0" stretchy="false">(</mo><mi>𝑢</mi><mo lspace="0" rspace="0" stretchy="false">)</mo>`,
			"<mrow intent='double-struck-B'><mi>𝐼</mi>" + pulled("0.167em") + "<mi>𝐵</mi></mrow><mo>\u2061</mo>" +
				"<mrow><mo lspace='0' rspace='0' stretchy='false'>(</mo><mi>𝑢</mi><mo lspace='0' rspace='0' stretchy='false'>)</mo></mrow>"},
		{`V=I\!R`, `<mi>𝑉</mi><mo>=</mo><mi>𝐼</mi>` + back("0.167em") + `<mi>𝑅</mi>`, "<mi>𝑉</mi><mo>=</mo><mi>𝐼</mi>" + pulled("0.167em") + "<mi>𝑅</mi>"},
		{`x\in I\!R`, `<mi>𝑥</mi><mo>∈</mo><mi>𝐼</mi>` + back("0.167em") + `<mi>𝑅</mi>`,
			"<mi>𝑥</mi><mo>∈</mo><mrow intent='double-struck-R'><mi>𝐼</mi>" + pulled("0.167em") + "<mi>𝑅</mi></mrow>"},
		{"a small correction", `<mi>𝐼</mi>` + back("0.05em") + `<mi>𝑅</mi>`, "<mi>𝐼</mi>" + pulled("0.05em") + "<mi>𝑅</mi>"},
		{"a letter without a stem", `<mi>𝐼</mi>` + back("0.167em") + `<mi>𝑆</mi>`, "<mi>𝐼</mi>" + pulled("0.167em") + "<mi>𝑆</mi>"},
	} {
		if got := project(t, test.body); got != test.want {
			t.Errorf("%s:\n got %s\nwant %s", test.name, got, test.want)
		}
	}
}

// The tagged PDF embeds the document's own formula, with its negative width, and the same names.
func TestStruckLettersInTheTaggedPDF(t *testing.T) {
	formula := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝐼</mi><mspace width="-0.167em"/><msup><mi>𝑅</mi><mn>2</mn></msup></math>`
	want := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow intent="$speech-d1"><mi>𝐼</mi><mspace width="-0.167em"/>` +
		`<msup arg="speech-d1"><mi intent="double-struck-R">𝑅</mi><mn>2</mn></msup></mrow></math>`
	if got := strings.ReplaceAll(Embedded(formula), "'", `"`); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}
