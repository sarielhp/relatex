package mathexport

import "testing"

// TestEmbeddedLabels: the empty label cells of an alignment's rows without a number are not embedded as labels.
func TestEmbeddedLabels(t *testing.T) {
	const (
		empty = `<mtd intent=":equation-label"><mtext></mtext></mtd>`
		three = `<mtd intent=":equation-label"><mtext>(3)</mtext></mtd>`
		x     = `<mtd><mi>x</mi></mtd>`
		y     = `<mtd><mi>y</mi></mtd>`
	)
	table := func(attributes, rows string) string {
		return `<math><mtable` + attributes + `>` + rows + `</mtable></math>`
	}
	row := func(cells string) string { return `<mtr>` + cells + `</mtr>` }
	for name, test := range map[string]struct{ in, want string }{
		"no row numbered": {table("", row(empty+x)+row(empty+y)), table("", row(x)+row(y))},
		"some numbered":   {table("", row(empty+x)+row(three+y)), table("", row(x)+row(y+three))},
		"all numbered":    {table("", row(three+x)), table("", row(three+x))},
		"no labels":       {table("", row(x+y)), table("", row(x+y))},
		"columns by place": {table(` columnalign="right left"`, row(empty+x)+row(three+y)),
			table(` columnalign="right left" intent=":system-of-equations"`, row(`<mtd><mtext></mtext></mtd>`+x)+row(three+y))},
		"multline": {table(` class="multline"`, row(empty+x)+row(three+y)),
			table(` class="multline" intent=":system-of-equations"`, row(`<mtd><mtext></mtext></mtd>`+x)+row(three+y))},
		"an empty row":  {table("", row(empty)+row(three+y)), table("", row(`<mtd><mtext></mtext></mtd>`)+row(three+y))},
		"no MathML":     {"<math><mi>", "<math><mi>"},
		"nested tables": {table("", row(`<mtd>`+table("", row(empty+x))+`</mtd>`)), table("", row(`<mtd>`+table("", row(x))+`</mtd>`))},
	} {
		if got := Embedded(test.in); got != test.want && got != ParseRaw(test.want).String() {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
}

// TestEmbeddedLetters: the italic h is embedded as the h the HTML writes, not as the Planck constant.
func TestEmbeddedLetters(t *testing.T) {
	for in, want := range map[string]string{
		`<math><msup><mi>𝑡</mi><mi>ℎ</mi></msup></math>`: `<math><msup><mi>𝑡</mi><mi>h</mi></msup></math>`,
		`<math><mi intent="planck">ℎ</mi></math>`:        `<math><mi intent="planck">ℎ</mi></math>`,
		`<math><mtext>ℎ</mtext></math>`:                  `<math><mtext>ℎ</mtext></math>`,
	} {
		if got := Embedded(in); got != want {
			t.Errorf("%s is embedded as %s, want %s", in, got, want)
		}
	}
}

// TestEmbeddedWords: three or more letters side by side are plain letters, one alphabet for a word with an h in it.
func TestEmbeddedWords(t *testing.T) {
	tokens := func(word string) (written string) {
		for _, letter := range word {
			written += "<mi>" + string(letter) + "</mi>"
		}
		return written
	}
	for in, want := range map[string]string{
		tokens("𝑠𝑤𝑖𝑡𝑐ℎ𝑒𝑠"):                                                       tokens("switches"),
		tokens("𝑚𝜔𝑟"):                                                            "<mi>𝑚</mi><mo>\u2062</mo><mi>𝜔</mi><mo>\u2062</mo><mi>𝑟</mi>",
		"<msubsup>" + tokens("𝑎𝑏𝑐") + "</msubsup>":                               `<msubsup intent="_($base,_sub,$low,_super,$high,_end,_super)"><mi arg="base">𝑎</mi><mi arg="low">𝑏</mi><mi arg="high">𝑐</mi></msubsup>`,
		tokens("𝑛ℎ"):                                                             tokens("𝑛h"),
		tokens("𝑛𝑆") + "<mo>+</mo>" + tokens("𝑆𝑛"):                               tokens("𝑛𝑆") + "<mo>+</mo>" + tokens("𝑆𝑛"),
		tokens("𝑙𝑒𝑛𝑔𝑡") + "<msub><mi>ℎ</mi><mi>𝑖</mi></msub>":                    tokens("lengt") + "<msub><mi>h</mi><mi>𝑖</mi></msub>",
		"<msub><mi>𝑎</mi><mn>1</mn></msub>" + tokens("𝑏𝑐"):                       "<msub><mi>𝑎</mi><mn>1</mn></msub>" + tokens("𝑏𝑐"),
		"<msup><mi>𝑥</mi><mrow>" + tokens("𝑚𝑖𝑛") + "</mrow></msup>":              `<msup intent="_($base,_super,$high,_end,_super)"><mi arg="base">𝑥</mi><mrow arg="high"><mrow><mrow intent="_min">` + tokens("min") + "</mrow></mrow></mrow></msup>",
		"<mi>𝖲𝖱𝖶</mi><mi>𝑝𝑦</mi>":                                                `<mi intent="SRW">𝖲𝖱𝖶</mi><mi intent="p-y">py</mi>`,
		`<menclose notation="updiagonalstrike">` + tokens("𝑎𝑏𝑐") + "</menclose>": "<mrow>" + tokens("abc") + "</mrow>",
		tokens("𝑎𝑏") + `<mi mathvariant="normal">d</mi>` + tokens("𝑐"):           tokens("ab") + `<mi mathvariant="normal">d</mi>` + tokens("c"),
	} {
		if got := Embedded("<math>" + in + "</math>"); got != ParseRaw("<math>"+want+"</math>").String() {
			t.Errorf("%s is embedded as %s, want %s", in, got, want)
		}
	}
}

// TestNumberedDisplay: an equation's number is a label cell before the formula, as an alignment's row has it.
func TestNumberedDisplay(t *testing.T) {
	const source = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mo>=</mo><mi>ℎ</mi></math>`
	want := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd intent=":equation-label"><mtext>(4)</mtext></mtd><mtd><mi>x</mi><mo>=</mo><mi>ℎ</mi></mtd></mtr></mtable></math>`
	numbered := Numbered(source, "(4)")
	if numbered != ParseRaw(want).String() {
		t.Errorf("%s, want %s", numbered, want)
	}
	if alt := AltText(ParsePaper(numbered)); alt != "(4) x = h" {
		t.Errorf("text %q", alt)
	}
	if again := Numbered(numbered, "(5)"); again != numbered {
		t.Errorf("a second number: %s", again)
	}
	if got := Numbered("<p>x</p>", "(4)"); got != "<p>x</p>" {
		t.Errorf("no MathML: %s", got)
	}
}

// TestNumberOfTheNextPage: a number that a page break parts from its alignment goes into the last row; an alignment that has
// a number of its own stays as it is.
func TestNumberOfTheNextPage(t *testing.T) {
	row := func(number, content string) string {
		return `<mtr><mtd intent=":equation-label"><mtext>` + number + `</mtext></mtd><mtd><mi>` + content + `</mi></mtd></mtr>`
	}
	table := func(rows string) string { return ParseRaw(`<math><mtable>` + rows + `</mtable></math>`).String() }
	if got, want := Numbered(table(row("", "x")+row("", "y")), "(4)"), table(row("", "x")+row("(4)", "y")); got != want {
		t.Errorf("%s, want %s", got, want)
	}
	if source := table(row("(3)", "x") + row("", "y")); Numbered(source, "(4)") != source {
		t.Error("a second number")
	}
}

// TestEmbeddedElements: a struck part keeps its content and says what the stroke does, in elements Firefox keeps.
func TestEmbeddedElements(t *testing.T) {
	for in, want := range map[string]string{
		`<math><menclose notation="updiagonalstrike"><mrow><mi>q</mi></mrow></menclose><mo>+</mo><mi>r</mi></math>`: `<math><mrow intent="_crossed-out:prefix($speech-s1)"><mrow arg="speech-s1"><mi>q</mi></mrow></mrow><mo>+</mo><mi>r</mi></math>`,
		`<math><mmultiscripts><mi>C</mi><mn>1</mn><none/></mmultiscripts></math>`:                                   `<math><mmultiscripts><mi>C</mi><mn>1</mn><mrow/></mmultiscripts></math>`,
		`<math><msup><mphantom><mi>x</mi></mphantom><mn>2</mn></msup></math>`:                                       `<math><msup><mrow/><mn>2</mn></msup></math>`,
	} {
		if got := Embedded(in); got != ParseRaw(want).String() {
			t.Errorf("%s is embedded as %s, want %s", in, got, want)
		}
	}
}
