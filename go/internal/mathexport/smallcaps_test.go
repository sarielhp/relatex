package mathexport

import (
	"strings"
	"testing"
)

// An mtext the document marked small caps (SmallCapsClass, from the glyphs' font) keeps its class
// and text in the projection and gains no style attribute: the page stylesheet renders the class
// (mathml.SmallCapsCSS), so the MathML a browser reads equals the document's (browser_rendering).
func TestProjectSmallCapsMTextKeepsItsAttributes(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mrow/><mrow><mtext class="smallcaps">char</mtext></mrow></msub></math>`
	got := Project(ParsePaper(source))
	if !(strings.Contains(got, `class="smallcaps"`) || strings.Contains(got, `class='smallcaps'`)) || !strings.Contains(got, ">char<") {
		t.Errorf("Project = %q, want the marked mtext kept", got)
	}
	if strings.Contains(got, "font-variant") || strings.Contains(got, "style=") {
		t.Errorf("Project = %q, want no inline style", got)
	}
}
