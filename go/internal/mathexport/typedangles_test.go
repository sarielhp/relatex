package mathexport

import (
	"strings"
	"testing"
)

func TestTypedAnglesAreBrackets(t *testing.T) {
	const (
		open, shut = `<mo>&lt;</mo>`, `<mo>&gt;</mo>`
		raised     = `<msup><mo>&gt;</mo><mi>α</mi></msup>`
		x, y, norm = `<mi>x</mi>`, `<mi>y</mi>`, `<mo>‖</mo>`
	)
	for name, one := range map[string]struct {
		row  string
		want int
	}{
		"alone":                      {open + x + shut, 2},
		"with a power":               {norm + open + x + raised + y + norm, 2},
		"two in a row":               {open + x + raised + open + y + raised + `<mi>c</mi>`, 4},
		"behind an equals sign":      {`<mi>X</mi><mo>=</mo>` + open + x + shut + `<mo>⊕</mo>` + y, 2},
		"an inner product":           {open + x + `<mo>,</mo>` + y + shut, 2},
		"behind a letter":            {y + open + x + raised + open + y + raised, 4},
		"behind a letter, one power": {y + open + x + raised + `<mi>c</mi>`, 2},
		"a second without a power":   {y + open + x + shut + open + y + shut, 0},
		"comparisons":                {y + open + x + shut + y, 0},
		"something before":           {y + open + x + shut, 0},
		"something behind":           {open + x + shut + y, 0},
		"a bound":                    {open + x, 0},
		"two bounds":                 {open + `<mn>5</mn><mo>,</mo>` + shut + `<mn>3</mn>`, 0},
		"nothing between":            {open + shut, 0},
		"a comparison in the braces": {open + x + `<mo>=</mo>` + y + shut, 0},
	} {
		root := ParseRaw(`<math><mrow>` + one.row + `</mrow></math>`)
		nameSigns(root)
		if got := strings.Count(root.String(), "-angle-bracket"); got != one.want {
			t.Errorf("%s: %d names, want %d: %s", name, got, one.want, root.String())
		}
	}
}
