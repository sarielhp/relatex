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

// The arrow of \cancelto has its line and its head: without either the page does not show it.
func TestTheInventorySeesTheArrow(t *testing.T) {
	const formula = `<p><math xmlns="http://www.w3.org/1998/Math/MathML"><msup><menclose notation="northeastarrow"><mrow><mi>x</mi></mrow></menclose><mn>0</mn></msup></math></p>`
	for name, test := range map[string]struct {
		style string
		want  bool
	}{
		"drawn":          {mathml.StrikeCSS, true},
		"not drawn":      {"", false},
		"no head":        {mathml.StrikeCSS + "menclose{background-image:var(--rise)!important}", false},
		"head elsewhere": {mathml.StrikeCSS + "menclose{background-position:left bottom,left top!important}", false},
	} {
		results := longPage(t, `<style>`+test.style+`</style>`+formula, script(repositoryRoot(t), "browser_inventory.js"))
		strokes := asListVal(asMap(results[0])["strokes"])
		if len(strokes) != 1 || truthy(strokes[0]) != test.want {
			t.Errorf("%s: %v", name, strokes)
		}
	}
}
