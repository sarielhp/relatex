package mathexport

import "testing"

// A row of texts and one sign is a sign to the browser, which puts the room of the sign at the ends of the row: it becomes margins. A row
// with a letter, and a sign without room, stay.
func TestTheOnlySignOfARowOfWordsKeepsItsRoom(t *testing.T) {
	const sign, moved = `<mo lspace="0.278em" rspace="0.278em">=</mo>`, `<mo lspace="0" rspace="0" style="margin-inline:0.278em 0.278em">=</mo>`
	const plain, boxed = `<mtext>area</mtext>`, `<mpadded width="9pt"><mspace width="0pt"/><mrow><mtext>width</mtext></mrow></mpadded>`
	for name, test := range map[string]struct{ row, want string }{
		"two texts":             {plain + sign + boxed, plain + moved + boxed},
		"a sign with a script":  {plain + `<msub>` + sign + `<mi>R</mi></msub>` + plain, plain + `<msub style="margin-inline:0.278em 0.278em"><mo lspace="0" rspace="0">=</mo><mi>R</mi></msub>` + plain},
		"a letter":              {plain + sign + `<mi>x</mi>`, plain + sign + `<mi>x</mi>`},
		"two signs":             {plain + sign + plain + sign, plain + sign + plain + sign},
		"alone":                 {sign, sign},
		"a sign without a room": {plain + `<mo lspace="0" rspace="0">,</mo>` + plain, plain + `<mo lspace="0" rspace="0">,</mo>` + plain},
	} {
		root, want := ParseRaw(`<math><mrow>`+test.row+`</mrow></math>`), ParseRaw(`<math><mrow>`+test.want+`</mrow></math>`)
		roomBetweenWords(root)
		if root.String() != want.String() {
			t.Errorf("%s: %s", name, root.String())
		}
	}
}
