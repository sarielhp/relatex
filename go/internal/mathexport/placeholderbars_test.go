package mathexport

import (
	"strings"
	"testing"
)

// Orca said "math" for a whole formula with (τ|⋅|^s) in it (papers3/0765).
func TestTheLengthOfAnOpenPlaceHasARow(t *testing.T) {
	const (
		bar, dot = `<mo stretchy="false">|</mo>`, `<mo lspace="0" rspace="0">⋅</mo>`
		x, power = `<mi>𝑥</mi>`, `<msup>` + bar + `<mi>𝑠</mi></msup>`
		inRow    = `<mrow><mo stretchy='false'>|</mo><mo lspace='0' rspace='0'>⋅</mo>`
	)
	for name, test := range map[string]struct {
		body string
		rows int
	}{
		"behind a letter, with a power": {x + bar + dot + power, 1},
		"two of them":                   {x + bar + dot + power + `<mo>×</mo>` + bar + dot + bar + x, 2},
		"in brackets":                   {testOpen + x + bar + dot + power + testShut, 1},
		"alone":                         {bar + dot + power, 0},
		"a list of open places":         {testOpen + dot + bar + dot + bar + dot + testShut, 0},
		"a condition":                   {`<mi>𝑝</mi>` + testOpen + dot + bar + x + testShut, 0},
		"a product of lengths":          {bar + x + bar + dot + bar + x + bar, 0},
		"behind a length":               {bar + x + bar + x + bar + dot + power, 1},
		"bars that grow":                {x + `<mo>|</mo>` + dot + `<mo>|</mo>`, 0},
	} {
		root := ParseRaw(`<math><mrow>` + test.body + `</mrow></math>`)
		if changed := placeholderLengths(root.Elements()[0]); changed != (test.rows > 0) || strings.Count(strings.TrimPrefix(root.String(), "<math><mrow>"), inRow) != test.rows {
			t.Errorf("%s: %v, %s", name, changed, root)
		}
	}
	// A length beside it has its row still.
	root := ParseRaw(`<math><mrow>` + x + bar + dot + power + `<mo>+</mo>` + bar + x + bar + x + `</mrow></math>`)
	heardWhole(root)
	if strings.Count(root.String(), "<mrow><mo stretchy='false'>|") != 2 {
		t.Errorf("no rows for both: %s", root)
	}
}
