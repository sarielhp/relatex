// suite: unit
package mathml

import (
	"strings"
	"testing"
)

func TestReadTextSize(t *testing.T) {
	glyph := func(text string, size int64) PrintedGlyph { return PrintedGlyph{Text: text, SizeSP: size} }
	for name, test := range map[string]struct {
		source string
		glyphs []PrintedGlyph
		want   int64
	}{
		"a sign":             {`<math><mo>±</mo></math>`, []PrintedGlyph{glyph("±", 7)}, 7},
		"a letter, a script": {`<math><msub><mi>x</mi><mn>2</mn></msub></math>`, []PrintedGlyph{glyph("x", 10), glyph("2", 7)}, 10},
		"a fraction alone":   {`<math><mfrac><mn>1</mn><mn>2</mn></mfrac></math>`, []PrintedGlyph{glyph("1", 7), glyph("2", 7)}, 0},
		"a small style":      {`<math><mstyle scriptlevel="1"><mo>±</mo></mstyle></math>`, []PrintedGlyph{glyph("±", 7)}, 0},
		"a script of a box":  {`<math><msub><mspace width="0pt"/><mo>±</mo></msub></math>`, []PrintedGlyph{glyph("±", 7)}, 0},
		"two sizes":          {`<math><mi>x</mi><mi>y</mi></math>`, []PrintedGlyph{glyph("x", 10), glyph("y", 7)}, 0},
		"nothing printed":    {`<math><mi>x</mi></math>`, nil, 0},
	} {
		if got := ReadTextSize(ParsePaper(strings.Replace(test.source, "<math>", `<math xmlns="http://www.w3.org/1998/Math/MathML">`, 1)), test.glyphs); got != test.want {
			t.Errorf("%s: %d, want %d", name, got, test.want)
		}
	}
}
