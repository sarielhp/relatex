package mathexport

import (
	"strings"
	"testing"
)

// papers3/0639 has "$\leq$ 13B", papers3/0817 the tile 59B and papers5/1347 the state ψ(2S), heard as bytes and siemens.
func TestALetterDirectlyAtANumberIsNoUnit(t *testing.T) {
	for source, want := range map[string]string{
		`<mrow><mo>≤</mo><mn>13</mn><mi mathvariant="normal">B</mi></mrow>`:                                     "B",
		`<mrow><mo>(</mo><mn>2</mn><mtext>S</mtext><mo>)</mo></mrow>`:                                           "S",
		`<mrow><mrow><mn>7</mn></mrow><mrow><mi mathvariant="normal">M</mi></mrow></mrow>`:                      "M",
		`<mrow><mn>7</mn><mo>&#x2062;</mo><mi mathvariant="normal">B</mi></mrow>`:                               "B",
		`<mrow><mn>7</mn><mspace width="0.167em"/><mi mathvariant="normal">B</mi></mrow>`:                       "",
		`<mrow><mn>6</mn><mi mathvariant="normal">K</mi></mrow>`:                                                "",
		`<mrow><mn>0.45</mn><mtext>V</mtext></mrow>`:                                                            "",
		`<mrow><mi>𝑎</mi><mi mathvariant="normal">B</mi></mrow>`:                                                "",
		`<mrow><mn>2</mn><mi>S</mi></mrow>`:                                                                     "",
		`<mrow><mn>2</mn><msub><mi mathvariant="normal">B</mi><mn>1</mn></msub></mrow>`:                         "",
		`<msup><mn>2</mn><mi mathvariant="normal">B</mi></msup>`:                                                "",
		`<mfrac><mn>2</mn><mi mathvariant="normal">B</mi></mfrac>`:                                              "",
		`<mtable><mtr><mtd><mn>2</mn></mtd><mtd><mi mathvariant="normal">B</mi></mtd></mtr></mtable>`:           "",
		`<mtable><mtr><mtd><mn>2</mn><mi mathvariant="normal">B</mi></mtd><mtd><mn>1</mn></mtd></mtr></mtable>`: "B",
	} {
		root := ParseRaw("<math>" + source + "</math>")
		heardWhole(root)
		named := strings.Count(root.String(), "intent=")
		if want == "" && named != 0 || want != "" && (named != 1 || !strings.Contains(root.String(), "intent='"+want+"'")) {
			t.Errorf("%s: %s", source, root.String())
		}
	}
}
