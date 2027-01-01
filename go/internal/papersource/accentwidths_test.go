package papersource

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// TestMarkWideAccents: only the accents TeX printed wide are marked, paired in order, and the earlier form is kept.
func TestMarkWideAccents(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>x</mi><mo>^</mo></mover><mover><mi>y</mi><mo>^</mo></mover></math>`
	node := &paperdoc.Node{Type: "math", MathML: new(source)}
	markWideAccents(node, map[string][]bool{"hat": {false, true}})
	if strings.Count(*node.MathML, `stretchy="true"`) != 1 || !strings.Contains(*node.MathML, `<mi>y</mi><mo stretchy="true">`) {
		t.Errorf("marked %s", *node.MathML)
	}
	if node.MathMLFormer != source {
		t.Errorf("former %s", node.MathMLFormer)
	}
	narrow := &paperdoc.Node{Type: "math", MathML: new(source)}
	markWideAccents(narrow, map[string][]bool{"hat": {false, false}})
	if *narrow.MathML != source || narrow.MathMLFormer != "" {
		t.Errorf("narrow accents changed: %s", *narrow.MathML)
	}
}

// TestDisplayAccentWidths: the lines of a display are read together, so its accents pair with all its glyphs.
func TestDisplayAccentWidths(t *testing.T) {
	printed := printedAccents{1: {"hat": {false}}, 2: {"hat": {true}}}
	lines := displayLines([]MathOccurrence{{ID: "a", Formula: 1}, {ID: "b", Formula: 2}}, map[string]string{"b": "a"})
	if got := printed.display(lines["a"])["hat"]; len(got) != 2 || got[0] || !got[1] {
		t.Errorf("widths %v", got)
	}
	if printed.display([]int64{1}) != nil {
		t.Error("a display without a wide accent")
	}
}

// The tilde of mathptmx is the sign of a wide one in the formula and narrow in print; its wide one is the other way round.
func TestNarrowTildesOfTheTimesFonts(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>x</mi><mo>~</mo></mover><mover><mi>y</mi><mo>˜</mo></mover></math>`
	node := &paperdoc.Node{Type: "math", MathML: new(source)}
	markWideAccents(node, map[string][]bool{"tilde": {false, true}})
	if !strings.Contains(*node.MathML, `<mi>x</mi><mo>˜</mo>`) || !strings.Contains(*node.MathML, `<mi>y</mi><mo stretchy="true">˜</mo>`) || node.MathMLFormer != source {
		t.Errorf("marked %s", *node.MathML)
	}
	wide := &paperdoc.Node{Type: "math", MathML: new(source)}
	markWideAccents(wide, map[string][]bool{"tilde": {true, true}})
	if !strings.Contains(*wide.MathML, `<mi>x</mi><mo stretchy="true">~</mo>`) {
		t.Errorf("wide %s", *wide.MathML)
	}
	for font, want := range map[string]bool{"zptmcm7v": true, "zptmcm7t": false, "zptmcmr": false, "cmex10": true, "msbm10": true} {
		if extensionFont.MatchString(font) != want {
			t.Errorf("%s holds wide accents: %v", font, !want)
		}
	}
}

// An arrow of shafts and a head is wide, a head alone narrow; an arrow between two letters is no accent.
func TestArrowsOfAMathFont(t *testing.T) {
	var page glyphMapPage
	record := `{"page":1,"fonts":{"7":{"name":"Libertinus Math Regular"}},"glyphs":{"text":["⃖","⃖","⃗","e","⃗","v","→","⃖","⃗"],
		"font":[7,7,7,7,7,7,7,7,7],"formula":[1,1,1,1,1,1,1,2,3]}}`
	if err := json.Unmarshal([]byte(record), &page); err != nil {
		t.Fatal(err)
	}
	printed := printedAccents{}
	printed.addPage(page)
	if got := printed[1][arrowClass]; !slices.Equal(got, []bool{true, false}) {
		t.Errorf("formula 1: %v", got)
	}
	if got := printed[3][arrowClass]; !slices.Equal(got, []bool{false}) {
		t.Errorf("a shaft of another formula: %v", got)
	}
}

// The wide accents of a font for mathematics have codes of the font's own, the accent of natural width that of its character; the pieces of
// one long arrow are one accent, two over each other are two (books/0004).
func TestWideFormsOfAMathFont(t *testing.T) {
	var page glyphMapPage
	record := `{"page":1,"fonts":{"7":{"name":"LatinModernMath-Regular"}},"glyphs":{"text":["̂","x","̂","A","⃗","⃗","⃗","⃗","⃗","A"],
		"font":[7,7,7,7,7,7,7,7,7,7],"formula":[1,1,1,1,1,1,1,1,1,1],"char":[770,120,984623,65,984251,984252,984253,984251,984253,65],
		"dy":[5,0,-3,3,-3,0,0,-4,0,7]}}`
	if err := json.Unmarshal([]byte(record), &page); err != nil {
		t.Fatal(err)
	}
	printed := printedAccents{}
	printed.addPage(page)
	if got := printed[1]["hat"]; !slices.Equal(got, []bool{false, true}) {
		t.Errorf("hats %v", got)
	}
	if got := printed[1][arrowClass]; !slices.Equal(got, []bool{true, true}) {
		t.Errorf("arrows %v", got)
	}
}
