package mathexport

import (
	"strings"
	"testing"
)

func letters(word string) string {
	return "<mrow><mi>" + strings.Join(strings.Split(word, ""), "</mi><mo>\u2062</mo><mi>") + "</mi></mrow>"
}

// Heard before: "i raised to the t Planck constant power", "10 raised to the th power".
func TestOrdinalsAreNoPowers(t *testing.T) {
	const th = "_($base,_th)"
	for name, form := range map[string]struct{ base, raised, want string }{
		"letters on a letter":       {"<mi>𝑖</mi>", letters("𝑡ℎ"), th},
		"a word on a number":        {"<mn>10</mn>", "<mi>th</mi>", th},
		"a label on a Greek letter": {"<mi>𝜎</mi>", "<mi>th</mi>", "_($base,_super,$high,_end,_super)"},
		"a capital that counts":     {"<mi>𝑁</mi>", "<mi>th</mi>", th},
		"a capital that does not":   {"<mi>𝑉</mi>", "<mi>th</mi>", "_($base,_super,$high,_end,_super)"},
		"letters on a number":       {"<mn>2</mn>", letters("nd"), "_($base,_nd)"},
		"twelfth":                   {"<mn>12</mn>", letters("nd"), ""},
		"a product on a number":     {"<mn>2</mn>", letters("th"), ""},
		"a word on a bracket alone": {testShut, "<mtext>st</mtext>", ""},
		"a product on a bracket":    {testShut, letters("st"), ""},
		"letters that end no word":  {"<mi>𝑥</mi>", letters("st"), "_($base,_super,$high,_end,_super)"},
		"an exponential":            {"<mi>𝑒</mi>", letters("th"), ""},
		"the number in the text":    {"<mrow></mrow>", letters("th"), "_(_th)"},
		"another word":              {"<mi>𝑖</mi>", "<mi>to</mi>", "_($base,_super,$high,_end,_super)"},
		"a word typed as letters":   {"<mi>𝑝</mi>", letters("obs"), "_($base,_super,$high,_end,_super)"},
		"a longer one":              {"<mi>𝑝</mi>", letters("total"), "_($base,_super,$high,_end,_super)"},
		"indices":                   {"<mi>𝑝</mi>", letters("ijk"), "_($base,_super,$high,_end,_super)"},
		"a word on an e":            {"<mi>𝑒</mi>", letters("obs"), ""},
	} {
		if got := namesIn("<msup>" + form.base + form.raised + "</msup>"); got != form.want {
			t.Errorf("%s: %q, want %q", name, got, form.want)
		}
	}
}

// 2^{nd}=16 is a power; the ending in one upright word is one everywhere.
func TestAPowerInAnEquationIsNoOrdinal(t *testing.T) {
	for raised, want := range map[string]bool{letters("nd"): false, "<mi>nd</mi>": true} {
		root := ParseRaw("<math><mrow><msup><mn>2</mn>" + raised + "</msup><mo>=</mo><mn>16</mn></mrow></math>")
		heardWhole(root)
		if got := strings.Contains(root.String(), "_nd)"); got != want {
			t.Errorf("%s: %v in %s", raised, got, root.String())
		}
	}
}

// Heard before: "x sub m a x end sub".
func TestShortWordsInScripts(t *testing.T) {
	for word, want := range map[string]bool{"max": true, "min": true, "𝑠𝑢𝑏": true, "ijk": false, "nij": false, "abc": false, "xy": false} {
		root := ParseRaw("<math><mrow><msub><mi>x</mi>" + letters(word) + "</msub></mrow></math>")
		heardWhole(root)
		if got := strings.Contains(root.String(), "intent='_"); got != want {
			t.Errorf("%s: %v in %s", word, got, root.String())
		}
	}
	root := ParseRaw("<math>" + letters("max") + "</math>")
	if heardWhole(root); strings.Contains(root.String(), "intent") {
		t.Errorf("three letters on the line are a product: %s", root.String())
	}
}

// Heard with a name on the closing bracket: "close paren st", and nothing of what the brackets hold.
func TestTheOrdinalOfABracket(t *testing.T) {
	const inside = `<mi>𝑛</mi><mo>+</mo><mn>1</mn>`
	for form, want := range map[string]string{
		testOpen + inside + `<msup>` + testShut + `<mi>st</mi></msup>`:      "_(_open,_paren,$body,_close,_paren,_st)",
		testOpen + inside + `<msup>` + testShut + letters("st") + `</msup>`: "",
		inside + `<msup>` + testShut + `<mi>st</mi></msup>`:                 "",
		`<mo>(</mo>` + inside + `<msup>` + testShut + `<mi>st</mi></msup>`:  "", // brackets that stretch
	} {
		root := ParseRaw("<math><mrow>" + form + "</mrow></math>")
		heardWhole(root)
		got := ""
		for _, node := range withSelf(root) {
			if strings.HasSuffix(node.Get("intent"), "_st)") {
				got = node.Get("intent")
			}
		}
		if got != want {
			t.Errorf("%s: %q, want %q", form, got, want)
		}
	}
}

// k_{_B}, heard before as "k sub sub cap b, end sub".
func TestAScriptOnNothingInAScript(t *testing.T) {
	const foot = "<msub><mrow></mrow><mi>B</mi></msub>"
	for form, want := range map[string]string{
		"<msub><mi>𝑘</mi>" + foot + "</msub>":                                  "_($low)",
		"<msup><mi>𝑘</mi><mrow>" + foot + "</mrow></msup>":                     "_($low)",
		"<msub><mi>𝑘</mi><mrow><mi>a</mi><mo>+</mo>" + foot + "</mrow></msub>": "",
		"<mrow>" + foot + "<mi>F</mi></mrow>":                                  "",
	} {
		if got := namesIn(form); got != want {
			t.Errorf("%s: %q, want %q", form, got, want)
		}
	}
}
