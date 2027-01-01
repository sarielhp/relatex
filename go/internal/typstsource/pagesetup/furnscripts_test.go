package pagesetup

import "testing"

// A head's formula keeps its scripts where the glyphs record their baselines, and is not printed where one
// does not.
func TestFurnMarkScripts(t *testing.T) {
	glyph := func(text string, size, baseline float64) layoutGlyphLink {
		return layoutGlyphLink{text: text, size: size, baseline: baseline, baselineOK: true}
	}
	line := []furnWord{{text: "ON", size: 10, glyphs: []layoutGlyphLink{glyph("O", 10, 50), glyph("N", 10, 50)}},
		{text: "H2", size: 10, x0: 20, x1: 32, glyphs: []layoutGlyphLink{glyph("H", 10, 50), glyph("2", 7, 46.4)}},
		{text: "b", size: 7, x0: 27, x1: 31, glyphs: []layoutGlyphLink{glyph("b", 7, 51.5)}}}
	marked, ok := furnMarkScripts(line)
	if !ok {
		t.Fatal("scripts not read")
	}
	if got, want := furnScriptMarkup.Replace(marked[1].text), "H#sub[b];#super[2];"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if len(marked) != 2 {
		t.Errorf("stacked subscript not joined: %d words", len(marked))
	}
	line[1].glyphs[1].baselineOK = false
	if _, ok := furnMarkScripts(line); ok {
		t.Error("a glyph without a baseline must not be read")
	}
}
