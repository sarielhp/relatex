package pageverify

import "testing"

func TestSignsPrintedWhiteOnWhiteAreLeftOut(t *testing.T) {
	page := func(before, color string) string {
		return `<page number="1">` + "\n" + before +
			`<fill_text colorspace="DeviceGray" color="` + color + `" transform="1 0 0 -1 0 792">` + "\n" +
			`<g unicode="A" glyph="1" x="100" y="692" adv=".7"/>` + "\n</fill_text>\n</page>\n"
	}
	box := `<fill_path winding="nonzero" colorspace="DeviceGray" color="0" transform="1 0 0 -1 0 792">` + "\n" +
		`<moveto x="90" y="680"/>` + "\n" + `<lineto x="120" y="680"/>` + "\n" + `<lineto x="120" y="710"/>` + "\n</fill_path>\n"
	line := func(width string) string {
		return `<stroke_path linewidth="` + width + `" colorspace="DeviceGray" color="0" transform="1 0 0 -1 0 792">` + "\n" +
			`<moveto x="60" y="696"/>` + "\n" + `<lineto x="160" y="696"/>` + "\n</stroke_path>\n"
	}
	sign := func(color, x, size string) string {
		return `<fill_text colorspace="DeviceGray" color="` + color + `" transform="1 0 0 -1 0 792">` + "\n" + `<span font="F" wmode="0" trm="` + size + ` 0 0 ` + size +
			`">` + "\n" + `<g unicode="A" glyph="1" x="` + x + `" y="692" adv=".8"/>` + "\n</span>\n</fill_text>\n"
	}
	circle := func(x, size string) string { return `<page number="1">` + "\n" + sign("0", x, size) }
	digit := sign("1", "100", "7")
	for name, one := range map[string]struct {
		trace    string
		compared bool
	}{
		"white on the paper":     {page("", "1"), false},
		"black":                  {page("", "0"), true},
		"white on a box":         {page(box, "1"), true},
		"white on a thick line":  {page(line("14"), "1"), true},
		"white over a thin line": {page(line(".4"), "1"), false},
		"a digit on a circle":    {circle("96", "17") + digit, true},
		"a digit after a circle": {circle("86", "17") + digit, false},
		"a digit on its like":    {circle("99", "7") + digit, false},
	} {
		found := map[int]*PrintedFormula{1: {Glyphs: []PrintedGlyph{{Text: "A", Page: 1, Left: 100, Right: 107, Top: 93, Bottom: 100, Line: 100}}}}
		LeaveOutWhite(found, one.trace)
		if got := found[1] != nil; got != one.compared {
			t.Errorf("%s: compared %v", name, got)
		}
	}
}

// A white index begins where a black bracket ends, and an equals sign stands above its line.
func TestOnlyTheWhiteSignIsLeftOut(t *testing.T) {
	trace := `<page number="1">` + "\n" + `<fill_text colorspace="DeviceGray" color="1" transform="1 0 0 -1 0 792">` + "\n" +
		`<g unicode="d" glyph="1" x="104" y="690" adv=".5"/>` + "\n" + `<g unicode="=" glyph="2" x="120" y="692" adv=".7"/>` + "\n</fill_text>\n</page>\n"
	found := map[int]*PrintedFormula{1: {Glyphs: []PrintedGlyph{{Text: ")", Page: 1, Left: 100, Right: 104, Top: 92, Bottom: 102, Line: 100},
		{Text: "d", Page: 1, Left: 104, Right: 108, Top: 97, Bottom: 102, Line: 102}, {Text: "=", Page: 1, Left: 120, Right: 127, Top: 95, Bottom: 98, Line: 100}}}}
	LeaveOutWhite(found, trace)
	if got := found[1]; got == nil || len(got.Glyphs) != 1 || got.Glyphs[0].Text != ")" {
		t.Errorf("%+v", got)
	}
}
