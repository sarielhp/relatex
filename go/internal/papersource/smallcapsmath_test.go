package papersource

import (
	"strings"
	"testing"
)

// The mtext keeps the source spelling (the math and floats checks judge it against TeX's
// glyphs); the small-caps marking is only the class on the mtext (markSmallCapsMath).
func TestAnnotateSmallCapsMathMLMarksClassKeepsText(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mrow/><mrow><mtext>InTa</mtext></mrow></msub></math>`
	got, changed := annotateSmallCapsMathML(source, []smallCapsRun{{text: "InTa", fontID: 70}})
	if !changed {
		t.Fatal("annotateSmallCapsMathML reported no change")
	}
	if !strings.Contains(got, `class="smallcaps"`) || !strings.Contains(got, ">InTa<") {
		t.Errorf("annotated MathML = %s, want InTa in a smallcaps mtext", got)
	}
}

func TestAnnotateSmallCapsMathMLWithoutMatchingRunIsUnchanged(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mtext>other</mtext></math>`
	got, changed := annotateSmallCapsMathML(source, []smallCapsRun{{text: "char", fontID: 70}})
	if changed || got != source {
		t.Errorf("annotateSmallCapsMathML = %q, %v, want the source unchanged", got, changed)
	}
}
