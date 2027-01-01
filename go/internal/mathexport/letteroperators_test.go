package mathexport

import (
	"strings"
	"testing"
)

func TestALargeOperatorRecordedAsALetter(t *testing.T) {
	const operator = "<mo lspace='0' movablelimits='false' rspace='0'>"
	for content, want := range map[string]string{
		"<mi>∫</mi>": operator + "∫</mo>",
		"<munder><mi mathvariant='normal'>∑</mi><mi>i</mi></munder>": operator + "∑</mo>",
		"<mi>S</mi>":  "",
		"<mi>∑x</mi>": "",
	} {
		root := ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML' display='block'>" + content + "</math>")
		for _, page := range []string{Project(root), ProjectPage(root, map[string]any{}, nil)} {
			if want == "" && strings.Contains(page, "<mo") || !strings.Contains(page, want) {
				t.Errorf("%s: %s", content, page)
			}
		}
	}
}
