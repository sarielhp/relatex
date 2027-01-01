package browser

import (
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

// A struck part whose stroke the page does not draw is no struck part: Chromium draws nothing for menclose by itself.
func TestTheInventorySeesEachStroke(t *testing.T) {
	const formula = `<p><math xmlns="http://www.w3.org/1998/Math/MathML"><menclose notation="updiagonalstrike"><mrow><mi>x</mi></mrow></menclose>` +
		`<menclose notation="updiagonalstrike downdiagonalstrike"><mrow><mi>y</mi></mrow></menclose></math></p>`
	for name, test := range map[string]struct {
		style string
		want  bool
	}{
		"drawn":     {mathml.StrikeCSS, true},
		"not drawn": {"", false},
		"hidden":    {mathml.StrikeCSS + "menclose{background-image:none!important}", false},
		"invisible": {mathml.StrikeCSS + "menclose{--stroke:transparent,transparent!important}", false},
	} {
		results := longPage(t, `<style>`+test.style+`</style>`+formula, script(repositoryRoot(t), "browser_inventory.js"))
		strokes := asListVal(asMap(results[0])["strokes"])
		if len(strokes) != 2 || truthy(strokes[0]) != test.want || truthy(strokes[1]) != test.want {
			t.Errorf("%s: %v", name, strokes)
		}
	}
}
