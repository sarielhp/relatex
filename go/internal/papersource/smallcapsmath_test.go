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

// A word TeX could hyphenate is in two pieces: both are marked, and a run that is only the beginning of the pieces marks none.
func TestAnnotateSmallCapsMathMLMarksAWordInPieces(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>ApplyRota</mtext><mtext>tions</mtext></math>`
	if got, _ := annotateSmallCapsMathML(source, []smallCapsRun{{text: "ApplyRotations", fontID: 70}}); strings.Count(got, `class="smallcaps"`) != 2 {
		t.Errorf("annotated MathML = %s, want both pieces marked", got)
	}
	for _, other := range []string{"ApplyRotat", "ApplyRotationsX", "Rotations"} {
		if got, changed := annotateSmallCapsMathML(source, []smallCapsRun{{text: other, fontID: 70}}); changed {
			t.Errorf("%s marked %s", other, got)
		}
	}
}
