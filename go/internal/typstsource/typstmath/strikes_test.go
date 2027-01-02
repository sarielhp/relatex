package typstmath

import "testing"

func TestStruckPart(t *testing.T) {
	for notation, want := range map[string]string{
		"updiagonalstrike": `cancel(x)`, "downdiagonalstrike": `cancel(x, inverted: #true)`,
		"updiagonalstrike downdiagonalstrike": `cancel(x, cross: #true)`,
	} {
		formula := `<math xmlns="http://www.w3.org/1998/Math/MathML"><menclose notation="` + notation + `"><mrow><mi>x</mi></mrow></menclose></math>`
		if got := (&MathWriter{}).Convert(formula); got != want {
			t.Errorf("%s: %q, want %q", notation, got, want)
		}
	}
}

// The part under the arrow of \cancelto is struck, and its msup carries the target.
func TestCancelledTo(t *testing.T) {
	formula := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><menclose notation="northeastarrow"><mrow><mi>x</mi></mrow></menclose><mn>0</mn></msup></math>`
	if got := (&MathWriter{}).Convert(formula); got != "cancel(x)^0" {
		t.Errorf("%q", got)
	}
}

// The bar MnSymbol sets as an accent goes through its letter (\hbar, papers6/1008), not above it.
func TestBarredLetter(t *testing.T) {
	barred := func(letter string) string {
		return `<math><mover><mi>` + letter + `</mi><mo stretchy="true">` + shortStroke + `</mo></mover></math>`
	}
	convertMathml(t, barred("ℎ"), "ℏ")
	convertMathml(t, barred("𝜆"), "cancel(lambda, length: #70%, angle: #90deg)")
}
