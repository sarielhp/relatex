package mathexport

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

func colouredPage(source string, colors []mathml.Ink) string {
	root := ParsePaper(source)
	SetInks(root, colors)
	return ProjectPageMeanings(root, map[string]any{}, nil, "", nil, func(ink string) string {
		if ink == "#ffffff" {
			return ""
		}
		return "var(--ink-" + strings.TrimPrefix(ink, "#") + ")"
	})
}

func TestShowInksColoursPartsAndKeepsTheReading(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mi mathvariant="normal">s</mi><mi mathvariant="normal">i</mi>` +
		`<mi mathvariant="normal">n</mi><mi>y</mi></math>`
	black := colouredPage(source, nil)
	if strings.Contains(black, "style") {
		t.Fatalf("a black formula has a colour: %s", black)
	}
	red := colouredPage(source, []mathml.Ink{{Path: "/math/mi[2]", Color: "#ff0000"}, {Path: "/math/mi[3]", Color: "#ff0000"},
		{Path: "/math/mi[4]", Color: "#ff0000"}})
	if want := strings.Replace(black, "<mi>sin</mi>", "<mi style='color:var(--ink-ff0000)'>sin</mi>", 1); red != want || red == black {
		t.Errorf("%s\nwant %s", red, want)
	}
	if hidden := colouredPage(source, []mathml.Ink{{Path: "/math", Color: "#ffffff"}}); hidden != black {
		t.Errorf("a hidden ink is shown: %s", hidden)
	}
}

func TestShowInksPaintsAColouredRule(t *testing.T) {
	got := colouredPage(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mspace width="1em" height="1ex" mathbackground="#000000"/><mi>x</mi></math>`, []mathml.Ink{{Path: "/math", Color: "#ff0000"}})
	if !strings.Contains(got, "background-color:currentColor") || !strings.Contains(got, "<math style='color:var(--ink-ff0000)'") {
		t.Errorf("%s", got)
	}
}

func TestCutInk(t *testing.T) {
	if rest, ink := CutInk("text-align:left;color:#ff0000"); rest != "text-align:left" || ink != "#ff0000" {
		t.Errorf("%q %q", rest, ink)
	}
}

func TestAWordOfSeveralColoursHasOneInk(t *testing.T) {
	const start = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	piece := func(offset, text string) string {
		return `<mpadded width="0.0pt" height="0.0pt" depth="0.0pt" lspace="` + offset + `pt"><mtext>` + text + `</mtext></mpadded>`
	}
	red := func(path string) []mathml.Ink { return []mathml.Ink{{Path: path, Color: "#ff0000"}} }
	for name, test := range map[string]struct {
		source string
		inks   []mathml.Ink
		mixed  bool
	}{
		"operator name": {start + `<mi mathvariant="normal">r</mi><mi mathvariant="normal">k</mi></math>`, red("/math/mi[1]"), true},
		"decimal":       {start + `<mn>0</mn><mo>.</mo><mn>5</mn></math>`, red("/math/mn[2]"), true},
		"text": {start + `<mpadded width="50.0pt"><mrow>` + piece("0.0", "See [") + piece("21.0", "29") + `</mrow></mpadded></math>`,
			red("/math/mpadded[1]/mrow[1]/mpadded[2]"), true},
		"letters":    {start + `<mi>a</mi><mi>b</mi></math>`, red("/math/mi[1]"), false},
		"whole word": {start + `<mi mathvariant="normal">r</mi><mi mathvariant="normal">k</mi><mi>x</mi></math>`, []mathml.Ink{{Path: "/math/mi[1]", Color: "#ff0000"}, {Path: "/math/mi[2]", Color: "#ff0000"}}, false},
	} {
		inks, mixed := OneInkPerToken(test.source, test.inks, 655360)
		if mixed != test.mixed || mixed && len(inks) != 0 || !mixed && !slices.Equal(inks, test.inks) {
			t.Errorf("%s: %v %v", name, inks, mixed)
		}
	}
}

// The line under red words, as wide as their box, is drawn by the box as a black one is; under words of two colours it is a sign of its own.
func TestTheLineUnderColouredWordsIsDrawnByTheirBox(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mpadded width="52.5pt" height="7.8pt" depth="4.7pt">` +
		`<mpadded width="0.0pt" height="0.0pt" depth="0.0pt" lspace="0.0pt" voffset="0.0pt"><mtext>important</mtext></mpadded>` +
		`<mpadded width="0.0pt" height="0.0pt" depth="0.0pt" lspace="0.0pt" voffset="-4.2pt"><mspace width="52.5pt" height="0.4pt" depth="0.0pt" mathbackground="#000000"/></mpadded></mpadded></math>`
	line := mathml.Ink{Path: "/math/mpadded[1]/mpadded[2]", Color: "#ff0000"}
	if page := colouredPage(source, []mathml.Ink{{Path: "/math", Color: "#ff0000"}}); !strings.Contains(page, "linear-gradient(currentColor,currentColor) left") {
		t.Errorf("the box does not draw its line: %s", page)
	}
	if page := colouredPage(source, []mathml.Ink{line}); strings.Contains(page, "linear-gradient") {
		t.Errorf("a black box draws a red line: %s", page)
	}
}

// A painted cell has the printed ink on the printed ground in every theme; the letters beside it keep the page's.
func TestGroundsOfCellsCarryTheirInk(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr></mtable></math>`
	page := func(colors ...mathml.Ink) string {
		root := ParsePaper(source)
		SetInks(root, colors)
		SetGrounds(root, []mathml.Ink{{Path: "/math/mtable[1]/mtr[1]/mtd[2]", Color: "#00ffff"}})
		return ProjectPageMeanings(root, map[string]any{}, nil, "", nil, func(ink string) string { return "var(--ink-" + strings.TrimPrefix(ink, "#") + ")" })
	}
	if black := page(); strings.Count(black, "color:") != 2 || !strings.Contains(black, "background-color:#00ffff;color:#000000") {
		t.Errorf("a black formula: %s", black)
	}
	if red := page(mathml.Ink{Path: "/math", Color: "#ff0000"}); !strings.Contains(red, "background-color:#00ffff;color:#ff0000") ||
		!strings.Contains(red, "color:var(--ink-ff0000)") {
		t.Errorf("a red formula: %s", red)
	}
	if one := page(mathml.Ink{Path: "/math/mtable[1]/mtr[1]/mtd[2]", Color: "#ff0000"}); strings.Contains(one, "var(") ||
		!strings.Contains(one, "background-color:#00ffff;color:#ff0000") {
		t.Errorf("a red letter on the ground: %s", one)
	}
}

// White letters on a painted cell are shown, while white ones on the page's paper are hidden (the text's colour).
func TestNoInkIsHiddenOnAGround(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr></mtable></math>`)
	SetInks(root, []mathml.Ink{{Path: "/math", Color: "#ffffff"}})
	SetGrounds(root, []mathml.Ink{{Path: "/math/mtable[1]/mtr[1]/mtd[1]", Color: "#000000"}})
	page := ProjectPageMeanings(root, map[string]any{}, nil, "", nil, func(ink string) string {
		if ink == "#ffffff" {
			return ""
		}
		return "var(--ink)"
	})
	if !strings.Contains(page, "background-color:#000000;color:#ffffff") || strings.Count(page, "#ffffff") != 1 {
		t.Error(page)
	}
}
