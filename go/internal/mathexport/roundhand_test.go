package mathexport

// suite: unit

import (
	"slices"
	"strings"
	"testing"
)

func TestSubscriptsOfRoundhandLetters(t *testing.T) {
	const letter, near = "<mi class='roundhand'>𝒴</mi>", " style='margin-left:-0.357em'"
	const over = "<mover accent='true'>" + letter + "<mo>^</mo></mover>"
	for source, want := range map[string]string{
		"<msub>" + letter + "<mn>0</mn></msub>":                 "<msub>" + letter + "<mn" + near + ">0</mn></msub>",
		"<msubsup>" + letter + "<mn>0</mn><mn>2</mn></msubsup>": "<msubsup>" + letter + "<mn" + near + ">0</mn><mn>2</mn></msubsup>",
		"<msub>" + over + "<mn>0</mn></msub>":                   "<msub>" + over + "<mn" + near + ">0</mn></msub>",
		"<msub><mi>𝒴</mi><mn>0</mn></msub>":                     "<msub><mi>𝒴</mi><mn style='margin-left:-0.112em'>0</mn></msub>",
		"<msub><mi>𝒪</mi><mn>0</mn></msub>":                     "<msub><mi>𝒪</mi><mn>0</mn></msub>",
		"<msup>" + letter + "<mn>2</mn></msup>":                 "<msup>" + letter + "<mn>2</mn></msup>",
		"<msub><mi>x</mi>" + letter + "</msub>":                 "<msub><mi>x</mi>" + letter + "</msub>",
	} {
		root := ParseRaw("<math>" + source + "</math>")
		tuckSubscripts(root)
		if got := root.String(); got != "<math>"+want+"</math>" {
			t.Errorf("%s\n got %s\nwant %s", source, got, want)
		}
	}
	if len(tucks) != 52 || tucks["𝓨"] != 250 {
		t.Errorf("%d letters, bold Y %d", len(tucks), tucks["𝓨"])
	}
}

func TestTheRoundhandFontIsLinkedWhereItIsUsed(t *testing.T) {
	document := func(mathml string) map[string]any {
		return map[string]any{"nodes": map[string]any{"a": map[string]any{"type": "math", "mathml": mathml}}}
	}
	used, plain := document(`<math><mi class="roundhand">𝒴</mi></math>`), document("<math><mi>𝒴</mi></math>")
	root := "../../.."
	if names := PageFonts(used); !slices.Equal(names, []string{FormulaFile, RoundhandFile}) {
		t.Errorf("fonts: %v", names)
	}
	if css := PageFontsCSS(used, root); !strings.Contains(css, `font-family:'L2D Math Script';src:url("fonts/math-script.otf")`) {
		t.Errorf("no face: %s", css)
	}
	if names, css := PageFonts(plain), PageFontsCSS(plain, root); len(names) != 1 || strings.Contains(css, RoundhandFamily) {
		t.Errorf("a page without the letters: %v %s", names, css)
	}
}
