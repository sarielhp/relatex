package typstmath

import (
	"bytes"
	"testing"
)

// M8 (case 20261217-m2-math-tokens): \imath and \jmath, recorded as the italic dotless
// letters U+1D6A4 and U+1D6A5, print as Typst's dotless.i and dotless.j, in scripts and
// under accents; the plain dotless letters and multi-letter identifiers print as before.
func TestDotlessLettersPrintTypstDotless(t *testing.T) {
	convertMathml(t, mathOpen+`<mi>𝚤</mi><mo lspace="0" rspace="0.167em">,</mo><msub><mi>𝚤</mi><mi>𝑘</mi></msub></math>`, `dotless.i , dotless.i_k`)
	convertMathml(t, mathOpen+`<mover><mi>𝚤</mi><mo>→</mo></mover></math>`, `arrow(dotless.i)`)
	convertMathml(t, mathOpen+`<msub><mi>𝑢</mi><mrow><mi>𝑛</mi><mo lspace="0" rspace="0">−</mo><mi>𝚤</mi><mi>𝜔</mi></mrow></msub></math>`, `u_(n - dotless.i omega)`)
	convertMathml(t, mathOpen+`<msup><mi>𝚥</mi><mn>2</mn></msup></math>`, `dotless.j^2`)
	convertMathml(t, mathOpen+`<mi mathvariant="bold">𝚤</mi></math>`, `bold(dotless.i)`)
	// Unchanged: the plain letters, text, and unstyled multi-letter identifiers.
	// Mixed-variant runs (M21: 𝐱𝚤) split across variant boundaries so the trailing
	// dotless letter is not absorbed into bold("x𝚤").
	convertMathml(t, mathOpen+`<mi>ı</mi><mi>ȷ</mi></math>`, `ı ȷ`)
	convertMathml(t, mathOpen+`<mtext>ı</mtext></math>`, `"ı"`)
	convertMathml(t, mathOpen+`<mi>𝑥𝚤</mi></math>`, `"x𝚤"`)
	convertMathml(t, mathOpen+`<mi>𝐱𝚤</mi></math>`, `bold(upright(x)) dotless.i`)
}

// What Typst makes of dotless.i (Typst 0.15.1): it draws the dotless glyph, the same drawing
// as the italic dotless letter itself and not the dotted i, but its text is the dotted italic
// 𝑖 (U+1D456): Typst sets dotless.i as italic i with the font's dotless form, and the PDF
// maps the glyph back to 𝑖. The Typst math check reads that text, so the case's dotless
// letters still differ there; this test pins both facts so a Typst change shows here.
func TestDotlessLetterDrawingAndText(t *testing.T) {
	dotless := compiledPNG(t, `dotless.i`)
	if !bytes.Equal(dotless, compiledPNG(t, `𝚤`)) {
		t.Error("dotless.i draws other than the italic dotless letter")
	}
	if bytes.Equal(dotless, compiledPNG(t, `i`)) {
		t.Error("dotless.i draws the dotted i")
	}
	printed := compiledMath(t, `dotless.i`, `dotless.j`)
	if printed[0] != "𝑖" || printed[1] != "𝑗" {
		t.Errorf("dotless.i, dotless.j print %q, want the dotted italic 𝑖, 𝑗 (Typst's text for them)", printed)
	}
}

// The words of a formula keep the font the page prints them in.
func TestStyledWords(t *testing.T) {
	for class, want := range map[string]string{"bold": `bold("SHM")`, "sans": `sans("SHM")`, "bold mono": `bold(mono("SHM"))`, "smallcaps": `"SHM"`} {
		convertMathml(t, mathOpen+`<mtext class="`+class+`">SHM</mtext></math>`, want)
	}
}
