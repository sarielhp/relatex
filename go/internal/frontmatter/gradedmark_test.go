package frontmatter

import (
	"slices"
	"testing"
)

const gradedHead = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mrow><mn>1</mn><mo lspace="0" rspace="0">,</mo>` +
	`<mn>2</mn></mrow></msup><mo lspace="0" rspace="0.167em">,</mo>`

func TestGradedMarkFormula(t *testing.T) {
	graded := gradedHead + `<mpadded width="98pt"><mrow><mpadded width="0pt"><mtext>Senior Member, IEEE</mtext></mpadded></mrow></mpadded></math>`
	if mark, ok := gradedMark(graded); !ok || mark != "1,2" {
		t.Errorf("graded: %q %v", mark, ok)
	}
	for _, other := range []string{
		gradedHead + `<mtext>Senior Member, IEEE and Bob Smith</mtext></math>`,
		gradedHead + `<mtext>Bob Smith</mtext></math>`,
		`<math><mi>x</mi><msup><mrow/><mn>1</mn></msup><mtext>Senior Member, IEEE</mtext></math>`,
	} {
		if mark, ok := gradedMark(other); ok {
			t.Errorf("not graded: %q from %s", mark, other)
		}
	}
}

func TestGradedMarkItems(t *testing.T) {
	items := []FlowItem{{Type: "text", Text: "Dianati", Style: 1}}
	for at := range 12 {
		items = append(items, FlowItem{Type: "math", Formula: 4, HasFormula: true, Space: map[bool]string{true: " ", false: ""}[at == 10]})
	}
	graded := printingOfTyped(StreamData{Maths: []MathRec{{Formula: 4, MathML: gradedHead + `<mtext>Senior Member, IEEE</mtext></math>`}}})
	if text, marks := withoutMarks(spanText(items, 1, int64(len(items)), graded, true)); text != "Dianati" || !slices.Equal(marks, []string{"1", "2"}) {
		t.Errorf("graded mark items: %q %q", text, marks)
	}
	unknown := printingOfTyped(StreamData{Maths: []MathRec{{Formula: 4, MathML: gradedHead + `<mtext>Bob Smith</mtext></math>`}}})
	if _, marks := withoutMarks(spanText(items, 1, int64(len(items)), unknown, true)); len(marks) != 0 {
		t.Errorf("unknown formula marks: %q", marks)
	}
}
