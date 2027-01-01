package mathexport

import (
	"strings"
	"testing"
)

func TestRoomOfLeaningLetters(t *testing.T) {
	const after, before = " style='padding-right:0.148em'", " style='padding-left:0.211em'"
	const accent, box = "<mo stretchy='false'>¯</mo>", "<mrow><mover accent='true'><mspace width='6pt'/><mo>¯</mo></mover><mspace width='-6pt'/></mrow>"
	for source, want := range map[string]string{
		"<mi>𝑇</mi><mo>−</mo>":                              "<mi" + after + ">𝑇</mi><mo>−</mo>",
		"<mi>T</mi>":                                        "<mi" + after + ">T</mi>",
		"<msup><mi>𝑇</mi><mn>2</mn></msup>":                 "<msup><mi>𝑇</mi><mn" + before + ">2</mn></msup>",
		"<msubsup><mi>𝑇</mi><mn>1</mn><mn>2</mn></msubsup>": "<msubsup><mi>𝑇</mi><mn>1</mn><mn" + before + ">2</mn></msubsup>",
		"<msup><mover accent='true'><mi>𝑇</mi>" + accent + "</mover><mn>2</mn></msup>": "<msup><mover accent='true'><mi>𝑇</mi>" + accent + "</mover><mn" + before + ">2</mn></msup>",
		"<mover accent='true'><mi>𝑇</mi>" + accent + "</mover>":                        "<mover accent='true'" + after + "><mi>𝑇</mi>" + accent + "</mover>",
		"<msup><mrow>" + box + "<mi>𝑇</mi></mrow><mn>2</mn></msup>":                    "<msup><mrow>" + box + "<mi>𝑇</mi></mrow><mn" + before + ">2</mn></msup>",
		"<msup><mrow><mo>(</mo><mi>𝑇</mi></mrow><mn>2</mn></msup>":                     "<msup><mrow><mo>(</mo><mi" + after + ">𝑇</mi></mrow><mn>2</mn></msup>",
		"<msub><mi>𝑇</mi><mn>1</mn></msub>":                                            "<msub><mi>𝑇</mi><mn>1</mn></msub>",
		"<mi mathvariant='normal'>T</mi><mi>𝐴</mi><mi>𝑇𝑇</mi><mn>2</mn>":               "<mi mathvariant='normal'>T</mi><mi>𝐴</mi><mi>𝑇𝑇</mi><mn>2</mn>",
	} {
		root := ParseRaw("<math>" + source + "</math>")
		leaveItalicRoom(root)
		if got := root.String(); got != "<math>"+want+"</math>" {
			t.Errorf("%s\n got %s\nwant %s", source, got, want)
		}
	}
	if len(leaning) < 200 || leaning["𝑉"] != 214 {
		t.Errorf("%d letters, V %d", len(leaning), leaning["𝑉"])
	}
	page := ProjectPage(ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'><mi>𝑉</mi><mo>(</mo></math>"), map[string]any{}, nil)
	if !strings.Contains(page, "padding-right:0.214em") {
		t.Errorf("page: %s", page)
	}
}
