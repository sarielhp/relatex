package layout

import (
	"fmt"
	"testing"

	"github.com/sarielhp/relatex/internal/nativetrace"
)

// "Rafii" set with an "fi" ligature (papers4/1123): MuPDF drops the second "i" as an overstrike of
// the ligature's continuation and leaves a synthetic space in its advance box.
func TestOverstruckGlyphIsRecovered(t *testing.T) {
	char := func(c string, x0, x1 float64, flags string) string {
		quad := fmt.Sprintf("%g 0 %g 0 %g 10 %g 10", x0, x1, x0, x1)
		return fmt.Sprintf(`<char c="%s" quad="%s" x="%g" y="8" flags="%s"/>`, c, quad, x0, flags)
	}
	structured := func(spaceFlags string) *nativetrace.Node {
		return nativetrace.Parse([]byte(`<document><page><block><line><font name="Times" size="8">` +
			char("f", 0, 4, "16") + char("i", 4, 4, "24") + char(" ", 4, 6, spaceFlags) +
			`</font></line></block></page></document>`)).Descendants("page")[0]
	}
	painted := func(text string, x, advance float64) *PaintGlyph {
		return &PaintGlyph{Text: text, Font: "ABCDEF+Times", Baseline: [2]float64{x, 8.0}, Advance: [2]float64{advance, 0.0}}
	}
	paints := []*PaintGlyph{painted("fi", 0, 4), painted("i", 4, 2)}
	page := structured("20")
	glyphs := glyphsFor(page, 1)
	recoverOverstruck(glyphs, charFlags(page), paints)
	if glyphs[2].Text != "i" || glyphs[1].Text != "i" || glyphs[0].Text != "f" {
		t.Fatalf("recovered %q %q %q", glyphs[0].Text, glyphs[1].Text, glyphs[2].Text)
	}
	// A space MuPDF did not synthesize, or one the paint does not fill exactly, stays a space.
	for name, check := range map[string]func() []*Glyph{
		"real space": func() []*Glyph {
			spaced := structured("16")
			list := glyphsFor(spaced, 1)
			recoverOverstruck(list, charFlags(spaced), paints)
			return list
		},
		"short paint": func() []*Glyph {
			list := glyphsFor(page, 1)
			recoverOverstruck(list, charFlags(page), []*PaintGlyph{painted("fi", 0, 4), painted("i", 4, 1.5)})
			return list
		},
	} {
		if text := check()[2].Text; text != " " {
			t.Errorf("%s: text %q", name, text)
		}
	}
}
