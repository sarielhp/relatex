// suite: unit
package assets

import "testing"

func TestAPictureLargerThanItsBoxIsShownWhole(t *testing.T) {
	number := func(value float64) svgNumber { return svgNumber{f: value, isFloat: true} }
	placed := func(width, height, shift float64) decodedPlacement {
		return decodedPlacement{
			sourceBoxBP: [4]svgNumber{number(0), number(0), number(width), number(height)},
			matrix:      [6]float64{0.5, 0, 0, 0.5, 0, shift}, widthSP: 100 * 65781.76, heightSP: 80 * 65781.76,
		}
	}
	clipped := placed(210, 170, -5)
	clipped.clip = true
	for _, test := range []struct {
		name  string
		mime  string
		place decodedPlacement
		want  string
	}{
		{"beyond the right and the top", "application/pdf", placed(210, 170, -5), "0 -5 105 85"},
		{"as large as its box", "application/pdf", placed(200, 160, 0), "own"},
		{"far beyond", "application/pdf", placed(400, 170, -5), "own"},
		{"clipped", "application/pdf", clipped, "own"},
		{"a bitmap", "image/png", placed(210, 170, -5), "own"},
	} {
		builder := &Derivatives{mime: test.mime}
		got := builder.shownPart(test.place, []string{"own", "own"})
		if want := test.want; got != want && !(want == "own" && got == "0 0 own own") {
			t.Errorf("%s: %q, want %q", test.name, got, want)
		}
	}
}
