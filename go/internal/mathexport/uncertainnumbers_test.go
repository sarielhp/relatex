package mathexport

import "testing"

// papers6/0965 has 74 such numbers; "0.41 times 12" is another number.
func TestUncertainNumbersAreSaidAsPrinted(t *testing.T) {
	const named = "_($value,_open,_paren,$digits,_close,_paren)"
	number := func(value, digits string) string {
		return `<mn>` + value + `</mn><mrow><mo stretchy="false">(</mo><mn>` + digits + `</mn><mo stretchy="false">)</mo></mrow>`
	}
	for source, want := range map[string]string{
		number("0.41", "12"):    named,
		number("1.86966", "5"):  named,
		number("4,198.25", "7"): named,
		`<mn>0.41</mn><mo>(</mo><mn>12</mn><mo>)</mo><mo>+</mo>` + number("0.5", "1"): named + " " + named,
		number("0.4", "12"):   "",
		number("12", "3"):     "",
		number("0.41", "1.2"): "",
		`<mi>𝑥</mi><mrow><mo>(</mo><mn>12</mn><mo>)</mo></mrow>`:              "",
		`<mn>0.41</mn><mrow><mo>(</mo><mn>12</mn><mo>+</mo><mo>)</mo></mrow>`: "",
		`<mn>0.41</mn><mo>(</mo><mn>12</mn><msup><mo>)</mo><mn>2</mn></msup>`: "",
	} {
		if got := namesIn(source); got != want {
			t.Errorf("%s: %q, want %q", source, got, want)
		}
	}
}
