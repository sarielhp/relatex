package mathml

import (
	"slices"
	"strings"
	"testing"
)

// The glyphs TeX shipped for \cancelto (testdata/arrow-*.mml): by default and with makeroom ("roomy"), over a wide and
// over two tall parts.
var wideArrow = []LineGlyph{
	{X: 292.670765, Y: -148.044123, Width: 9.96264, Height: 2.49066, Up: true, Code: 24},
	{X: 302.633405, Y: -145.553463, Width: 9.96264, Height: 2.49066, Up: true, Code: 24},
	{X: 311.798042, Y: -143.264561, Width: 9.96264, Height: 2.49066, Up: true, Code: 24},
	{X: 311.798042, Y: -143.264561, Width: 9.96264, Height: 2.49066, Up: true, Code: 58},
}

var roomyArrow = []LineGlyph{
	{X: 288.038128, Y: -148.044123, Width: 9.96264, Height: 2.49066, Up: true, Code: 24},
	{X: 298.000768, Y: -145.553463, Width: 9.96264, Height: 2.49066, Up: true, Code: 24},
	{X: 307.165406, Y: -143.264561, Width: 9.96264, Height: 2.49066, Up: true, Code: 24},
	{X: 307.165406, Y: -143.264561, Width: 9.96264, Height: 2.49066, Up: true, Code: 58},
}

var tallArrows = []LineGlyph{
	{X: 288.185266, Y: -294.259837, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 290.675926, Y: -284.297197, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 293.166586, Y: -274.334557, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 295.657246, Y: -264.371917, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 298.147906, Y: -254.409277, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 299.14417, Y: -250.424221, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 299.14417, Y: -250.424221, Width: 2.49066, Height: 9.96264, Up: true, Code: 23},
	{X: 309.182059, Y: -289.607271, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 311.672719, Y: -279.644631, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 314.163379, Y: -269.681991, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 316.654039, Y: -259.719351, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 317.81471, Y: -255.076772, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 317.81471, Y: -255.076772, Width: 2.49066, Height: 9.96264, Up: true, Code: 23},
}

var roomyTallArrows = []LineGlyph{
	{X: 283.46341, Y: -294.259837, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 285.95407, Y: -284.297197, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 288.44473, Y: -274.334557, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 290.93539, Y: -264.371917, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 293.42605, Y: -254.409277, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 294.422314, Y: -250.424221, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 294.422314, Y: -250.424221, Width: 2.49066, Height: 9.96264, Up: true, Code: 23},
	{X: 312.875271, Y: -289.607271, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 315.365931, Y: -279.644631, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 317.856591, Y: -269.681991, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 320.347251, Y: -259.719351, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 321.507923, Y: -255.076772, Width: 2.49066, Height: 9.96264, Up: true, Code: 3},
	{X: 321.507923, Y: -255.076772, Width: 2.49066, Height: 9.96264, Up: true, Code: 23},
}

// arrows reads a formula's arrows and gives the parts and targets they make.
func arrows(t *testing.T, formula string, glyphs []LineGlyph) (found []string, all bool) {
	t.Helper()
	root := ParsePaper(formula)
	strikes, all := ReadStrikes(root, glyphs)
	for _, strike := range strikes {
		if strike.Element.Attr("notation") != StrikeArrow {
			t.Fatalf("notation %q", strike.Element.Attr("notation"))
		}
	}
	var walk func(node *Node)
	walk = func(node *Node) {
		if isCancelledTo(node) {
			var part, target strings.Builder
			node.Elements()[0].writeText(&part)
			node.Elements()[1].writeText(&target)
			found = append(found, strings.TrimSpace(part.String())+" to "+strings.TrimSpace(target.String()))
		}
		for _, child := range node.Elements() {
			walk(child)
		}
	}
	walk(root)
	return found, all
}

func TestReadArrows(t *testing.T) {
	for _, test := range []struct {
		name   string
		glyphs []LineGlyph
		want   []string
	}{
		{"arrow-wide", wideArrow, []string{"𝑥+𝑦 to 0"}},
		{"arrow-roomy", roomyArrow, []string{"𝑥+𝑦 to 0"}},
		{"arrow-tall", tallArrows, []string{"𝑎𝑏𝑐𝑑 to 0", "𝑎𝑏𝑐𝑑 to 0"}},
		{"arrow-tall-roomy", roomyTallArrows, []string{"𝑎𝑏𝑐𝑑 to 0", "𝑎𝑏𝑐𝑑 to 0"}},
	} {
		got, all := arrows(t, collected(t, test.name), test.glyphs)
		if !all || !slices.Equal(got, test.want) {
			t.Errorf("%s: %q, all %v", test.name, got, all)
		}
	}
}

// What TeX's glyphs and boxes do not prove stays as it was.
func TestReadArrowsRefusesAnother(t *testing.T) {
	changed := func(at int, change func(*LineGlyph)) []LineGlyph {
		glyphs := slices.Clone(wideArrow)
		change(&glyphs[at])
		return glyphs
	}
	formula := collected(t, "arrow-wide")
	replaced := func(old, instead string) string {
		if !strings.Contains(formula, old) {
			t.Fatalf("no %s", old)
		}
		return strings.Replace(formula, old, instead, 1)
	}
	for name, test := range map[string]struct {
		formula string
		glyphs  []LineGlyph
	}{
		"another head":      {formula, changed(3, func(g *LineGlyph) { g.Code = 42 })},
		"no head":           {formula, changed(3, func(g *LineGlyph) { g.Code = 24 })},
		"another slope":     {formula, changed(1, func(g *LineGlyph) { g.Code = 8 })},
		"falling":           {formula, changed(0, func(g *LineGlyph) { g.Up = false })},
		"a head too few":    {formula, wideArrow[:3]},
		"no glyph":          {formula, nil},
		"a moved target":    {replaced(`lspace="27.595522pt"`, `lspace="31pt"`), wideArrow},
		"a moved piece":     {replaced(`lspace="8.468244pt"`, `lspace="9.468244pt"`), wideArrow},
		"beside the middle": {replaced(`lspace="-4.483188pt"`, `lspace="-6pt"`), wideArrow},
		"another extension": {replaced(`lspace="-4.483188pt"`, `lspace="-4.983188pt"`), wideArrow},
		"an empty target":   {replaced(`<mn>0</mn>`, `<mn></mn>`), wideArrow},
		"a raised part":     {replaced(`voffset="-0.770852pt"`, `voffset="1pt"`), wideArrow},
	} {
		if got, _ := arrows(t, test.formula, test.glyphs); len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// TeX ships the target before the part, and the strokes of \cancel inside the part after both: each has its own glyphs.
func TestReadArrowsAroundStrikes(t *testing.T) {
	got, all := arrows(t, collected(t, "arrow-wide"), append(slices.Clone(wideArrow), risingStroke...))
	if all || len(got) != 1 {
		t.Errorf("a line more: %q, all %v", got, all)
	}
}
