package mathexport

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathintent"
)

// TestSpeechHint (decision 122): the author's hint gives \Im the intent of an operator applied to
// its argument; without one the page is unchanged.
func TestSpeechHint(t *testing.T) {
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `\Im f`}}
	math := speechMath + `<mi>Im</mi><mi>f</mi></math>`
	got := ProjectFormula(ParsePaper(math), node, mathintent.Macros{}, mathintent.Speech{"Im": "image"})
	want := "<mrow intent='image($a1)'><mi>Im</mi><mi arg='a1'>f</mi></mrow>"
	if !strings.Contains(got, want) {
		t.Fatalf("hinted formula:\n got %s\nwant %s", got, want)
	}
	if plain := ProjectFormula(ParsePaper(math), node, mathintent.Macros{}); strings.Contains(plain, "intent") {
		t.Errorf("no hint changed the page: %s", plain)
	}
}

// TestSpeechHintWrappedOperator: the collector writes \mathrm{Im} as an mrow of one mi, so the
// operator the hint wraps is that row, and its argument is the next sibling of the row.
func TestSpeechHintWrappedOperator(t *testing.T) {
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `\mathrm{Im} f`}}
	math := speechMath + `<mrow><mi>Im</mi></mrow><mspace width='0.167em'/><mi>f</mi></math>`
	got := ProjectFormula(ParsePaper(math), node, mathintent.Macros{}, mathintent.Speech{"Im": "image"})
	want := "<mrow intent='image($a1)'><mrow><mi>Im</mi></mrow><mspace width='0.167em'/><mi arg='a1'>f</mi></mrow>"
	if !strings.Contains(got, want) {
		t.Fatalf("hinted wrapped operator:\n got %s\nwant %s", got, want)
	}
}

// TestSpeechHintFromDocument: MacrosOf carries the document's hints into every ProjectFormula call,
// as the conversion does (document.json math_speech).
func TestSpeechHintFromDocument(t *testing.T) {
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `\Im f`}}
	macros := mathintent.MacrosOf(map[string]any{"math_speech": map[string]any{"Im": "image"}})
	got := ProjectFormula(ParsePaper(speechMath+`<mi>Im</mi><mi>f</mi></math>`), node, macros)
	if !strings.Contains(got, "intent='image($a1)'") {
		t.Fatalf("document hint: %s", got)
	}
}

// TestSpeechHintMathCAT: MathCAT reads the hinted formula "image of f", not "imaginary".
func TestSpeechHintMathCAT(t *testing.T) {
	mathcat := "../../../tools/mathcat"
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `\Im f`}}
	math := speechMath + `<mi>Im</mi><mi>f</mi></math>`
	projected := ProjectFormula(ParsePaper(math), node, mathintent.Macros{}, mathintent.Speech{"Im": "image"})
	boxed := speechMath + "<mpadded><mrow><mpadded><mtext>tr</mtext></mpadded></mrow></mpadded><mi>A</mi></math>"
	trace := ProjectFormulaTyped(ParsePaper(boxed), `\operatorname{tr} A`, "", nil, mathintent.Speech{"tr": "trace"})
	degree := ProjectFormulaTyped(ParsePaper(speechMath+"<mi>deg</mi><mi>v</mi></math>"), `\deg v`, "", nil,
		mathintent.Speech{"deg": "vertex degree"})
	input, err := json.Marshal([]string{projected, trace, degree})
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(mathcat)
	command.Stdin = strings.NewReader(string(input))
	out, err := command.Output()
	if err != nil {
		t.Skipf("tools/mathcat is not installed: %v", err)
	}
	var speech []string
	if err := json.Unmarshal(out, &speech); err != nil || len(speech) != 3 {
		t.Fatalf("MathCAT output %q: %v", out, err)
	}
	if !strings.Contains(speech[0], "image of f") || strings.Contains(speech[0], "imaginary") {
		t.Errorf("MathCAT says %q", speech[0])
	}
	t.Logf("MathCAT: %q", speech)
	if !strings.Contains(speech[1], "trace of") || !strings.Contains(speech[2], "vertex degree of v") {
		t.Errorf("MathCAT says %q", speech[1:])
	}
}

// TestSpeechHintNeedsArgument: a hinted operator with nothing to apply to keeps its plain reading.
func TestSpeechHintNeedsArgument(t *testing.T) {
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `\Im`}}
	math := speechMath + `<mi>Im</mi></math>`
	got := ProjectFormula(ParsePaper(math), node, mathintent.Macros{}, mathintent.Speech{"Im": "image"})
	if strings.Contains(got, "image(") {
		t.Errorf("a hint without an argument set an intent: %s", got)
	}
}

// TestSpeechHintWords: a spoken name of several words joins with hyphens, and words that cannot
// name an intent concept set none.
func TestSpeechHintWords(t *testing.T) {
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `\Im f`}}
	math := speechMath + `<mi>Im</mi><mi>f</mi></math>`
	got := ProjectFormula(ParsePaper(math), node, mathintent.Macros{}, mathintent.Speech{"Im": "image  set"})
	if !strings.Contains(got, "intent='image-set($a1)'") {
		t.Errorf("two-word hint: %s", got)
	}
	bad := ProjectFormula(ParsePaper(math), node, mathintent.Macros{}, mathintent.Speech{"Im": "image (of)"})
	if strings.Contains(bad, "intent") {
		t.Errorf("a hint that cannot name an intent set one: %s", bad)
	}
}

func TestSpeechHintPreservesOperands(t *testing.T) {
	for _, sample := range []struct{ tex, body string }{
		{`\frac{\Im}{f}`, "<mfrac><mi>Im</mi><mi>f</mi></mfrac>"},
		{`\sqrt[f]{\Im}`, "<mroot><mi>Im</mi><mi>f</mi></mroot>"},
		{`x_{\Im} y`, "<msub><mi>x</mi><mi>Im</mi></msub><mi>y</mi>"},
		{`x^{\mathrm{Im}} y`, "<msup><mi>x</mi><mrow><mi>Im</mi></mrow></msup><mi>y</mi>"},
		{`\Im (f]`, "<mi>Im</mi><mo>(</mo><mi>f</mi><mo>]</mo>"},
		{`\Im \left(f\right)`, "<mi>Im</mi><mrow><mo stretchy='true'>(</mo></mrow><mi>f</mi><mo>)</mo>"},
		{`\Im, f`, "<mi>Im</mi><mo>&#x2063;</mo><mi>f</mi>"},
	} {
		math := ParsePaper(speechMath + sample.body + "</math>")
		got := ProjectFormulaTyped(math, sample.tex, "", nil, mathintent.Speech{"Im": "image"})
		if plain := ProjectFormulaTyped(math, sample.tex, "", nil); got != plain {
			t.Errorf("hint on %s changed structure: %s", sample.tex, got)
		}
	}
}

func TestSpeechHintsUseDocumentOrder(t *testing.T) {
	math := ParsePaper(speechMath + "<mfrac><mrow><mi>Re</mi><mi>g</mi></mrow><mrow><mi>Im</mi><mi>f</mi></mrow></mfrac></math>")
	hints := mathintent.Speech{"Im": "image", "Re": "real part"}
	for range 32 {
		got := ProjectFormulaTyped(math, `\frac{\Re g}{\Im f}`, "", nil, hints)
		if !strings.Contains(got, "real-part($a1)") || !strings.Contains(got, "image($a2)") {
			t.Fatalf("expected numerator before denominator: %s", got)
		}
	}
}

func TestSpeechHintOnStandardSymbols(t *testing.T) {
	hints := mathintent.Speech{"Im": "image", "Re": "real part"}
	for _, sample := range []struct {
		tex, body         string
		images, realParts int
	}{
		{`\Re g + \Im f`, "<mi>ℛ</mi><mi>g</mi><mo>+</mo><mi>ℐ</mi><mi>f</mi>", 1, 1},
		{`\Im f + \Im g`, "<mi>ℑ</mi><mi>f</mi><mo>+</mo><mi>ℑ</mi><mi>g</mi>", 2, 0},
		{`\Re g`, "<mi>ℜ</mi><mi>g</mi>", 0, 1},
		{`\Re2`, "<mi>ℜ</mi><mn>2</mn>", 0, 1},
		{`\Re^2 f`, "<msup><mi>ℜ</mi><mn>2</mn></msup><mi>f</mi>", 0, 0},
		{`\Re\Im f`, "<mi>ℜ</mi><mi>ℑ</mi><mi>f</mi>", 1, 0},
		{`\pick{\Im}{\mathcal I} f`, "<mi>ℐ</mi><mi>f</mi>", 0, 0},
		{`\mathcal I f + \mathfrak R g`, "<mi>ℐ</mi><mi>f</mi><mo>+</mo><mi>ℜ</mi><mi>g</mi>", 0, 0},
		{`\Im f + \mathcal I g`, "<mi>ℐ</mi><mi>f</mi><mo>+</mo><mi>ℐ</mi><mi>g</mi>", 0, 0},
		{`\Im f + \mathfrak I g`, "<mi>ℐ</mi><mi>f</mi><mo>+</mo><mi>ℑ</mi><mi>g</mi>", 0, 0},
		{`\Image f % \Im`, "<mi>ℐ</mi><mi>f</mi>", 0, 0},
		{`\Im f`, "<mi>ℛ</mi><mi>f</mi>", 0, 0},
		{`\Im {}`, "<mi>ℐ</mi><mrow/>", 0, 0},
		{`\Im \times f`, "<mi>ℐ</mi><mo>&#x2062;</mo><mi>f</mi>", 0, 0},
		{`\Im \phantom{f}`, "<mi>Im</mi><mphantom><mi>f</mi></mphantom>", 0, 0},
	} {
		math := ParsePaper(speechMath + sample.body + "</math>")
		macros := mathintent.Macros{"pick": {Parameters: 2, Body: "#2"}}
		got := ProjectFormulaTyped(math, sample.tex, "", macros, hints)
		if sample.images+sample.realParts == 0 && got != ProjectFormulaTyped(math, sample.tex, "", nil) {
			t.Errorf("unused hint changed %s: %s", sample.tex, got)
		}
		if strings.Count(got, "image($") != sample.images || strings.Count(got, "real-part($") != sample.realParts {
			t.Errorf("unexpected speech for %s: %s", sample.tex, got)
		}
	}
}

func TestSpeechHintCountsOnlyVisibleOperators(t *testing.T) {
	macros := mathintent.MacrosOf(map[string]any{"math_speech": map[string]any{"Im": "image"}})
	for _, hidden := range []string{"<mi>Im</mi><mi>f</mi>", "<mrow><mi>Im</mi><mi>f</mi></mrow>"} {
		phantom := "<mphantom>" + hidden + "</mphantom>"
		only := ParsePaper(speechMath + phantom + "</math>")
		if got := AppliedSpeechHints(only, `\phantom{\Im f}`, macros); len(got) > 0 {
			t.Errorf("invisible hint counted: %v", got)
		}
		both := ParsePaper(speechMath + phantom + "<mi>Im</mi><mi>x</mi></math>")
		got := ProjectFormulaTyped(both, `\phantom{\Im f}\Im x`, "", macros)
		if strings.Count(got, "image($") != 1 || !strings.Contains(got, "<mi arg='a1'>x</mi>") {
			t.Errorf("visible application lost or displaced: %s", got)
		}
	}
}

func TestSpeechHintAppliedBoxedOperator(t *testing.T) {
	const name = `<mpadded width="18pt"><mrow><mpadded width="0pt"><mtext>tr</mtext></mpadded></mrow></mpadded>`
	const tex = `\operatorname{tr} A`
	hints := mathintent.Speech{"tr": "trace"}
	math := ParsePaper(speechMath + name + "<mi>A</mi></math>")
	got := ProjectFormulaTyped(math, tex, "", nil, hints)
	for _, want := range []string{"trace($a1)", "<mtext>tr</mtext>", "<mo>\u2061</mo><mi arg='a1'>A</mi>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q from %s", want, got)
		}
	}
	for _, body := range []string{
		"<mpadded><mtext>tr</mtext><mi>A</mi></mpadded>",
		name + "<mo>\u2062</mo><mi>A</mi>", "<mtext>tr</mtext><mi>A</mi>", "<mfrac>" + name + "<mi>A</mi></mfrac>",
		"<mphantom><mrow>" + name + "<mi>A</mi></mrow></mphantom>",
		"<msup>" + name + "<mn>2</mn></msup><mi>A</mi>", name + "<mo>+</mo><mi>A</mi>",
	} {
		root := ParsePaper(speechMath + body + "</math>")
		if got := ProjectFormulaTyped(root, tex, "", nil, hints); got != ProjectFormulaTyped(root, tex, "", nil) {
			t.Errorf("changed ineligible operator: %s", got)
		}
	}
}

func TestSpeechHintKeepsDefaultLiteralOnToken(t *testing.T) {
	math := ParsePaper(speechMath + "<mi>deg</mi><mi>v</mi></math>")
	got := ProjectFormulaTyped(math, `\deg v`, "", nil, mathintent.Speech{"deg": "vertex degree"})
	if !strings.Contains(got, "<mrow intent='vertex-degree($a1)'><mi intent='degree'>deg</mi>") {
		t.Errorf("default operator literal lost: %s", got)
	}
}
