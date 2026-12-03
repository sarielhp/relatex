package pdfpaint

import (
	"strings"
	"testing"
)

// inkTrace is one page with a glyph and a rule in the paint given, plus, when clipped, both inside a clip.
func inkTrace(paint string, clipped bool) []byte {
	body := `<fill_text ` + paint + ` transform="1 0 0 -1 0 100"><span font="ABCDEF+FiraSans-Light" wmode="0" trm="10 0 0 10">` +
		`<g unicode="t" glyph="t" x="10" y="20" adv=".35"/></span></fill_text>` +
		`<stroke_path linewidth=".5" linecap="0,0,0" ` + paint + ` transform="1 0 0 -1 0 100"><moveto x="10" y="30"/><lineto x="90" y="30"/></stroke_path>`
	if clipped {
		body = `<clip_path winding="nonzero" transform="1 0 0 1 0 0"><moveto x="0" y="0"/></clip_path>` + body + `<pop_clip/>`
	}
	return []byte(`<document><page number="5" mediabox="0 0 100 100">` + body + `</page></document>`)
}

// metropolis prints a table in #23373b (slides/0016 page 5): its glyph and rule bind to a table whose
// recorded ink is that colour, and to no other table; a black table still takes only black, exactly.
func TestTableInkBindsOnlyItsOwnColour(t *testing.T) {
	theme := `colorspace="DeviceRGB" color=".13725 .2157 .23137"`
	cases := []struct {
		name    string
		paint   string
		clipped bool
		ink     string
		want    bool
	}{
		{"theme ink in a theme table", theme, false, "#23373b", true},
		{"theme ink in a black table", theme, false, "", false},
		{"theme ink in another colour's table", theme, false, "#23373c", false},
		{"theme ink under a clip", theme, true, "#23373b", false},
		{"black in a black table", `colorspace="DeviceGray" color="0"`, false, "", true},
		{"black in a theme table", `colorspace="DeviceGray" color="0"`, false, "#23373b", false},
		{"near black is not black", `colorspace="DeviceGray" color=".001"`, false, "", false},
		{"translucent theme ink", theme + ` alpha=".5"`, false, "#23373b", false},
	}
	for _, test := range cases {
		paint := newInventory(inkTrace(test.paint, test.clipped), 5)
		if len(paint.glyphs) != 1 || len(paint.rules) != 1 {
			t.Fatalf("%s: inventory %d glyphs, %d rules", test.name, len(paint.glyphs), len(paint.rules))
		}
		g := &richGeometry{inventory: paint}
		if got := g.inked(paint.glyphs[0].ID, paint.glyphs[0].Safe, test.ink); got != test.want {
			t.Errorf("%s: %s inked = %v, want %v", test.name, paint.glyphs[0].ID, got, test.want)
		}
		if got := g.inked(paint.rules[0].ID, paint.rules[0].Safe, test.ink); got != test.want {
			t.Errorf("%s: %s inked = %v, want %v", test.name, paint.rules[0].ID, got, test.want)
		}
	}
}

// The page's canvas (beamer's white background fill, its first painting operation) is the ground the table
// is printed on, not table paint; the same fill painted after the table is a rule over its cells.
func TestPageCanvasIsNoTablePaint(t *testing.T) {
	canvas := `<fill_path winding="nonzero" colorspace="DeviceGray" color="1" transform="1 0 0 -1 0 100">` +
		`<moveto x="0" y="0"/><lineto x="100" y="0"/><lineto x="100" y="100"/><lineto x="0" y="100"/><closepath/></fill_path>`
	table := string(inkTrace(`colorspace="DeviceGray" color="0"`, false))
	first := strings.Replace(table, `mediabox="0 0 100 100">`, `mediabox="0 0 100 100">`+canvas, 1)
	if paint := newInventory([]byte(first), 5); len(paint.rules) != 1 || len(paint.other) != 0 {
		t.Errorf("canvas first: %d rules, %d other, want the table's rule alone", len(paint.rules), len(paint.other))
	}
	last := strings.Replace(table, `</page>`, canvas+`</page>`, 1)
	if paint := newInventory([]byte(last), 5); len(paint.rules) != 2 {
		t.Errorf("fill after the table: %d rules, want 2", len(paint.rules))
	}
}
