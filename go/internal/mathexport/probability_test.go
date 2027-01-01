package mathexport

import (
	"strings"
	"testing"
)

// Heard before by MathCAT 0.7.7: "epsilon varies with script N", "P sub Y divides X", "E the set X", "pr, Z is equal to 1 divides C".
func TestProbabilityIsNamedByItsPlace(t *testing.T) {
	const open, end = `<math xmlns="http://www.w3.org/1998/Math/MathML">`, `</math>`
	const tilde, drawn, about = `<mo>∼</mo>`, `<mo intent="is-distributed-as">∼</mo>`, `<mo intent="is-about">∼</mo>`
	const bar, given = `<mo stretchy="false">|</mo>`, `<mo intent="given" stretchy="false">|</mo>`
	const left, right = `<mo stretchy="false">{</mo>`, `<mo stretchy="false">}</mo>`
	const square = bar + `<mi>X</mi><msup>` + bar + `<mn>2</mn></msup>`
	two := `<mo>(</mo><mn>0</mn><mo>,</mo><mn>1</mn><mo>)</mo>`
	index := func(base, row string) string { return `<msub><mi>` + base + `</mi><mrow>` + row + `</mrow></msub>` }
	braced := func(inner string) string {
		return `<mrow intent="_(_open-brace,$braced,_close-brace)">` + left + `<mrow arg="braced">` + inner + `</mrow>` + right + `</mrow>`
	}
	for name, form := range map[string][2]string{
		"a normal distribution":        {`<mi>ϵ</mi>` + tilde + `<mi>𝒩</mi>` + two, `<mi>ϵ</mi>` + drawn + `<mi>𝒩</mi>` + two},
		"with a plain letter":          {`<mi>X</mi>` + tilde + `<mi>N</mi>` + two, `<mi>X</mi>` + drawn + `<mi>N</mi>` + two},
		"with a word":                  {`<mi>Y</mi>` + tilde + `<mi>Bin</mi><mo>(</mo><mi>n</mi><mo>)</mo>`, `<mi>Y</mi>` + drawn + `<mi>Bin</mi><mo>(</mo><mi>n</mi><mo>)</mo>`},
		"with a word in a box":         {`<mi>Y</mi>` + tilde + `<msup><mpadded width="9pt"><mrow><mspace width="0pt"/><mtext>Gamma</mtext></mrow></mpadded><mn>2</mn></msup>` + two, `<mi>Y</mi>` + drawn + `<msup><mpadded width="9pt"><mrow><mspace width="0pt"/><mtext>Gamma</mtext></mrow></mpadded><mn>2</mn></msup>` + two},
		"a function that grows alike":  {`<mi>f</mi>` + tilde + `<mi>N</mi><mo>(</mo><mi>t</mi><mo>)</mo>`, ""},
		"a relation":                   {`<mi>x</mi>` + tilde + `<mi>y</mi>`, ""},
		"a size":                       {`<mi>λ</mi>` + tilde + `<msup><mn>10</mn><mn>4</mn></msup>`, `<mi>λ</mi>` + about + `<msup><mn>10</mn><mn>4</mn></msup>`},
		"related to one":               {`<mi>x</mi>` + tilde + `<mn>1</mn>`, ""},
		"drawn from, below an E":       {index("𝔼", `<mi>x</mi>`+tilde+`<mi>μ</mi>`), index("𝔼", `<mi>x</mi>`+drawn+`<mi>μ</mi>`)},
		"neighbours below an E":        {index("𝔼", `<mi>i</mi>`+tilde+`<mi>j</mi>`), ""},
		"below a sum":                  {`<munder><mo>∑</mo><mrow><mi>x</mi>` + tilde + `<mi>μ</mi></mrow></munder>`, ""},
		"a condition in an index":      {index("P", `<mi>Y</mi>`+bar+`<mi>X</mi>`), index("P", `<mi>Y</mi>`+given+`<mi>X</mi>`)},
		"of a channel":                 {index("𝒲", `<mi>Y</mi>`+bar+`<mi>X</mi>`), index("𝒲", `<mi>Y</mi>`+given+`<mi>X</mi>`)},
		"with an equation":             {index("S", `<mi>z</mi>`+bar+`<mi>c</mi><mo>=</mo><mi>s</mi>`), index("S", `<mi>z</mi>`+given+`<mi>c</mi><mo>=</mo><mi>s</mi>`)},
		"a step of time":               {index("x", `<mi>t</mi>`+bar+`<mi>t</mi><mo>−</mo><mn>1</mn>`), index("x", `<mi>t</mi>`+given+`<mi>t</mi><mo>−</mo><mn>1</mn>`)},
		"a place over a place":         {index("e", `<mi>w</mi>`+bar+`<mi>v</mi>`), ""},
		"a field over a field":         {index("f", `<mi>L</mi>`+bar+`<mi>K</mi>`), ""},
		"a divisor below a sum":        {`<msub><mo>∑</mo><mrow><mi>d</mi>` + bar + `<mi>n</mi></mrow></msub>`, ""},
		"a length in an index":         {index("P", bar+`<mi>x</mi>`+bar), ""},
		"a word before a condition":    {`<mtext>pr</mtext><mo>(</mo><mi>Z</mi><mo>=</mo><mn>1</mn>` + bar + `<mi>C</mi><mo>)</mo>`, `<mtext>pr</mtext><mo>(</mo><mi>Z</mi><mo>=</mo><mn>1</mn>` + given + `<mi>C</mi><mo>)</mo>`},
		"another word":                 {`<mtext>if</mtext><mo>(</mo><mi>d</mi>` + bar + `<mi>n</mi><mo>)</mo>`, ""},
		"the braces of an E":           {`<mi>E</mi>` + left + `<mi>X</mi>` + right, `<mi>E</mi>` + braced(`<mi>X</mi>`)},
		"a condition in these":         {`<mi>E</mi>` + left + `<mi>X</mi>` + bar + `<mi>C</mi>` + right, `<mi>E</mi>` + braced(`<mi>X</mi>`+given+`<mi>C</mi>`)},
		"one in another":               {`<mi>E</mi>` + left + `<mi>E</mi>` + left + `<mi>X</mi>` + right + right, `<mi>E</mi>` + braced(`<mi>E</mi>`+braced(`<mi>X</mi>`))},
		"braces of a set":              {`<mi>S</mi>` + left + `<mi>X</mi>` + right, ""},
		"a condition beside a length":  {`<mi>E</mi>` + left + square + bar + `<mi>Y</mi>` + right, `<mi>E</mi>` + braced(`<mrow>`+square+`</mrow>`+given+`<mi>Y</mi>`)},
		"a length as a condition":      {`<mi>E</mi><mo>[</mo><mi>X</mi>` + bar + bar + `<mi>Y</mi>` + bar + `<mo>=</mo><mn>1</mn><mo>]</mo>`, `<mi>E</mi><mo>[</mo><mi>X</mi>` + given + `<mrow>` + bar + `<mi>Y</mi>` + bar + `</mrow><mo>=</mo><mn>1</mn><mo>]</mo>`},
		"a condition for any argument": {`<mi>P</mi><mo>(</mo><mo>⋅</mo>` + bar + `<mi>x</mi><mo>)</mo>`, `<mi>P</mi><mo>(</mo><mo intent="dot">⋅</mo>` + given + `<mi>x</mi><mo>)</mo>`},
		"a set in an index":            {index("P", `<mo>{</mo><mi>x</mi>`+bar+`<mi>x</mi><mo>&gt;</mo><mn>0</mn><mo>}</mo>`), index("P", `<mo>{</mo><mi>x</mi>`+bar+`<mrow><mi>x</mi><mo>&gt;</mo><mn>0</mn></mrow><mo>}</mo>`)},
		"a family of sets":             {`<mi>𝒫</mi>` + left + `<mn>1</mn>` + right, ""},
		"a projection":                 {`<mi>P</mi>` + left + `<mi>x</mi>` + bar + `<mi>x</mi><mo>∈</mo><mi>S</mi>` + right, `<mi>P</mi>` + left + `<mi>x</mi>` + bar + `<mrow><mi>x</mi><mo>∈</mo><mi>S</mi></mrow>` + right},
		"a class of maps":              {`<mi>γ</mi>` + tilde + `<msub><mn>1</mn><mi>M</mi></msub>`, ""},
		"alike for large n":            {`<mi>a</mi>` + tilde + `<msup><mn>4</mn><mi>n</mi></msup>`, ""},
		"a group":                      {`<mi>G</mi>` + tilde + `<mi>U</mi><mo>(</mo><mi>p</mi><mo>,</mo><mi>q</mi><mo>)</mo>`, ""},
		"a restriction":                {index("f", `<mi>X</mi>`+bar+`<mi>U</mi>`), ""},
		"a field over a field again":   {index("Q", `<mi>L</mi>`+bar+`<mi>K</mi>`), ""},
		"a divisor with a condition":   {index("S", `<mi>d</mi>`+bar+`<mi>n</mi><mo>,</mo><mi>k</mi><mo>=</mo><mn>1</mn>`), ""},
		"a range of times":             {index("s", `<mn>3</mn><mo>:</mo><mi>T</mi>`+bar+`<mn>1</mn><mo>:</mo><mi>T</mi>`), index("s", `<mn>3</mn><mo>:</mo><mi>T</mi>`+given+`<mn>1</mn><mo>:</mo><mi>T</mi>`)},
		"two events":                   {index("P", `<mi>A</mi>`+tilde+`<mi>B</mi>`), ""},
		"two lines below an E":         {index("E", `<mtable><mtr><mtd><mi>x</mi>`+tilde+`<mi>μ</mi></mtd></mtr></mtable>`), index("E", `<mtable><mtr><mtd><mi>x</mi>`+drawn+`<mi>μ</mi></mtd></mtr></mtable>`)},
		"braces that stretch":          {`<mi>E</mi><mo>{</mo><mi>X</mi><mo>}</mo>`, ""},
	} {
		root := ParseRaw(open + form[0] + end)
		changed := heardWhole(root)
		want := form[1]
		if want == "" { // no probability: a tilde there is the plain relation
			want = strings.ReplaceAll(form[0], tilde, `<mo intent="is-similar-to">∼</mo>`)
		}
		if got := root.String(); got != ParseRaw(open+want+end).String() || changed != (want != form[0]) {
			t.Errorf("%s: %s, changed %v", name, got, changed)
		}
		if heardWhole(root) {
			t.Errorf("%s: changed again at the second time", name)
		}
	}
}

// A row made around pieces of a formula that may be broken is a broken row too.
func TestLinesEndInMadeRows(t *testing.T) {
	const minus = `<mo class="break" lspace="0.222em" rspace="0.222em" style="--before:0.222em;--after:0.222em">−</mo>`
	const bar = `<mo lspace="0" rspace="0" stretchy="false">|</mo>`
	root := ParseRaw(`<math class="breaks"><mrow class="breaks"><mi>a</mi>` + minus + bar + `<mi>x</mi>` + minus + `<mi>y</mi><msup>` + bar + `<mn>2</mn></msup></mrow></math>`)
	heardWhole(root)
	want := `<mrow class="breaks">` + bar + `<mi>x</mi>`
	if got := root.String(); !strings.Contains(strings.ReplaceAll(got, "'", `"`), want) {
		t.Errorf("no broken row around the length: %s", got)
	}
	const left, right = `<mo lspace="0" rspace="0" stretchy="false">{</mo>`, `<mo lspace="0" rspace="0" stretchy="false">}</mo>`
	braces := ParseRaw(`<math class="breaks"><mrow class="breaks"><mi>E</mi>` + left + `<mi>X</mi>` + minus + `<mi>Y</mi>` + right + `</mrow></math>`)
	heardWhole(braces)
	if got := braces.String(); strings.Count(got, breaksClass) != 4 {
		t.Errorf("no broken rows for the braces and what they hold: %s", got)
	}
	marked := ParseRaw(`<math class="breaks"><mstyle class="breaks"><mrow><mspace width="30pt"/><mrow class="breaks"><mi>X</mi>` + minus + `<mi>Y</mi></mrow></mrow></mstyle></math>`)
	breakInGroups(marked)
	if got := marked.String(); strings.Count(got, breaksClass) != 4 {
		t.Errorf("no broken row around one that is marked: %s", got)
	}
}
