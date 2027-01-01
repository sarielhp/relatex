package reading

import "testing"

// A number TeX set inside its display is declared when nothing takes it out (papers6/1315).
func TestNumberInsideItsFormula(t *testing.T) {
	const open = `<math display="block"><mrow><mi>x</mi>`
	payloads := map[string]string{
		"1": open + `<mfrac><mi>y</mi><mtext>(1)</mtext></mfrac></mrow></math>`,
		"2": open + `<mtext>(2)</mtext></mrow></math>`,
		"3": `<math display="block"><mtable><mtr><mtd intent=":equation-label"><mtext>(3)</mtext></mtd></mtr></mtable></math>`,
		"4": `<math display="block"><mtable><mtr><mtd intent=":equation-label"><mtext></mtext></mtd><mtd><mi>x</mi><mtext>(4)</mtext></mtd></mtr></mtable></math>`,
		"5": `<math display="block"><mtext>(5)</mtext></math>`,
	}
	evidence := &Evidence{payloads: payloads, taggedFormulas: map[string]int64{"1": 1, "3": 3, "4": 4, "5": 5}}
	for formula, want := range map[string]bool{"1": true, "2": false, "3": false, "4": true, "5": false} {
		if got := evidence.numberInside(formula); got != want {
			t.Errorf("formula %s: %v, want %v", formula, got, want)
		}
	}
}
