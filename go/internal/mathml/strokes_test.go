package mathml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The collector's MathML of one formula: \cancel{x}, \bcancel{x+y+z}, \xcancel{xy} or \cancelto{0}{x}.
func collected(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".mml"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// shippedGlyphs are the line glyphs as TeX ships them for a stroke of these pieces.
func shippedGlyphs(up bool, width, height float64, steps ...[2]float64) []LineGlyph {
	glyphs := []LineGlyph{}
	for _, step := range steps {
		glyphs = append(glyphs, LineGlyph{X: 150 + step[0], Y: -140 + step[1], Width: width, Height: height, Up: up})
	}
	return glyphs
}

var risingStroke = shippedGlyphs(true, 4.98132, 9.96264, [2]float64{0, 0})

func TestReadStrikes(t *testing.T) {
	falling := shippedGlyphs(false, 9.96264, 1.66043, [2]float64{0, 0}, [2]float64{9.96264, -1.66043}, [2]float64{19.92528, -3.32086},
		[2]float64{29.88792, -4.98129}, [2]float64{32.389982, -5.398046})
	wide := shippedGlyphs(true, 9.96264, 7.47198, [2]float64{0, 0})
	fallingRow := shippedGlyphs(false, 9.96264, 2.49066, [2]float64{0, 0}, [2]float64{9.96264, -2.49066}, [2]float64{15.096115, -3.773341})
	for _, test := range []struct {
		name, notation, text string
		glyphs               []LineGlyph
	}{
		{"cancel", StrikeUp, "𝑥", risingStroke},
		{"cancel-centred", StrikeUp, "𝑎", risingStroke},
		{"bcancel", StrikeDown, "𝑥+𝑦+𝑧", falling},
		{"makeroom", StrikeUp, "𝑎=𝑏", wide},
		{"makeroom-falling", StrikeDown, "𝑢+𝑣", fallingRow},
	} {
		root := ParsePaper(collected(t, test.name))
		strikes, all := ReadStrikes(root, test.glyphs)
		if !all || len(strikes) != 1 || len(strikes[0].Glyphs) != len(test.glyphs) {
			t.Fatalf("%s: %d strokes, all %v", test.name, len(strikes), all)
		}
		struck := strikes[0].Element
		if struck.Name != StrikeElement || struck.Attr("notation") != test.notation || len(struck.Elements()) != 1 || struck.Elements()[0].Name != "mrow" {
			t.Errorf("%s: %s %v", test.name, struck.Name, struck.Attrs)
		}
		var text strings.Builder
		root.writeText(&text)
		if strings.TrimSpace(text.String()) != test.text {
			t.Errorf("%s: text %q", test.name, text.String())
		}
	}
}

// TeX ships a superscript before the subscript, MathML writes it after: each stroke has its own glyphs, and the strokes are
// in document order.
func TestReadStrikesOfScripts(t *testing.T) {
	inner := func(name string) string {
		return strings.TrimSuffix(strings.SplitN(collected(t, name), ">", 2)[1], "</math>")
	}
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msubsup><mi>𝑎</mi><mrow>` + inner("cancel") + `</mrow><mrow>` + inner("cancel") + `</mrow></msubsup></math>`)
	strikes, all := ReadStrikes(root, append(append([]LineGlyph{}, risingStroke...), risingStroke...))
	if !all || len(strikes) != 2 || strikes[0].Glyphs[0] != 1 || strikes[1].Glyphs[0] != 0 {
		t.Fatalf("%v, all %v", strikes, all)
	}
}

// Whatever TeX's glyphs do not prove stays as it was, and the caller hears of it.
func TestReadStrikesRefusesAnotherLine(t *testing.T) {
	flat := shippedGlyphs(true, 9.96264, 1.66043, [2]float64{0, 0})
	fallen := shippedGlyphs(false, 4.98132, 9.96264, [2]float64{0, 0})
	for name, test := range map[string]struct {
		formula string
		glyphs  []LineGlyph
		strikes int
	}{
		"another slope":     {collected(t, "cancel"), flat, 0},
		"falling":           {collected(t, "cancel"), fallen, 0},
		"no glyph":          {collected(t, "cancel"), nil, 0},
		"one glyph more":    {collected(t, "cancel"), append(append([]LineGlyph{}, risingStroke...), flat...), 1},
		"an arrow":          {collected(t, "cancelto"), risingStroke, 0},
		"one stroke of two": {collected(t, "xcancel"), risingStroke, 0},
		"beside the middle": {strings.Replace(collected(t, "cancel"), `lspace="0.356330pt"`, `lspace="1.356330pt"`, 1), risingStroke, 0},
		"a part beside the middle": {strings.Replace(collected(t, "makeroom"), `lspace="1.106948pt"`, `lspace="0.106948pt"`, 1),
			shippedGlyphs(true, 9.96264, 7.47198, [2]float64{0, 0}), 0},
		"a moved part": {strings.Replace(collected(t, "cancel"), `voffset="-0.345932pt"`, `voffset="1pt"`, 1), risingStroke, 0},
	} {
		root := ParsePaper(test.formula)
		strikes, all := ReadStrikes(root, test.glyphs)
		if len(strikes) != test.strikes || all != (len(test.glyphs) == 0) {
			t.Errorf("%s: %d strokes, all %v", name, len(strikes), all)
		}
	}
}
