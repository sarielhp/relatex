package pdfpaint

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paintmodel"
)

// backdropTrace: white text on a blue box (a tcolorbox title) and beside it on the paper; white
// text on an image (its colour unknown); a translucent box; and black text, which is never faint.
// test/pdf_backdrops_test.rb reads the same trace.
const backdropTrace = `<document>` +
	`<page number="1" mediabox="0 0 100 100"><fill_path winding="nonzero" colorspace="DeviceRGB" color="0 0 1" transform="1 0 0 1 0 0">` +
	`<moveto x="10" y="10"/><lineto x="60" y="10"/><curveto x1="60" y1="20" x2="60" y2="30" x3="55" y3="30"/><lineto x="10" y="30"/><closepath/></fill_path>` +
	`<fill_text colorspace="DeviceGray" color="1" transform="1 0 0 1 0 0"><span trm="10 0 0 10"><g unicode="T" x="12" y="15" adv=".5"/><g unicode="i" x="17" y="15" adv=".3"/>` +
	`<g unicode=" " x="20" y="15" adv=".3"/><g unicode="H" x="70" y="70" adv=".5"/></span></fill_text>` +
	`<fill_text colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0"><span trm="10 0 0 10"><g unicode="b" x="12" y="15" adv=".5"/></span></fill_text></page>` +
	`<page number="2" mediabox="0 0 100 100"><fill_path winding="nonzero" colorspace="DeviceRGB" color="0 0 1" transform="1 0 0 1 0 0">` +
	`<moveto x="0" y="0"/><lineto x="50" y="0"/><lineto x="50" y="50"/><closepath/></fill_path>` +
	`<fill_image transform="40 0 0 40 0 0"/>` +
	`<fill_path winding="nonzero" colorspace="DeviceRGB" color="1 0 0" alpha=".5" transform="1 0 0 1 0 0"><moveto x="40" y="40"/><lineto x="50" y="50"/></fill_path>` +
	`<fill_text colorspace="DeviceGray" color="1" transform="1 0 0 1 0 0"><span trm="10 0 0 10"><g unicode="x" x="10" y="10" adv=".5"/>` +
	`<g unicode="y" x="42" y="42" adv=".2"/><g unicode="z" x="45" y="2" adv=".2"/></span></fill_text></page></document>`

// The text paint proof records, for each faint ink, its text on each fill painted behind it
// (decision 113): white on the blue box, not on the paper, not on an image or a translucent fill.
func TestTextPaintRecordsTheBackdropsOfFaintText(t *testing.T) {
	_, _, _, canvas, backdrops := inspectTrace([]byte(backdropTrace), false)
	want := []paintmodel.Backdrop{{Ink: "#ffffff", Fill: "#0000ff", Text: "Tiz"}}
	if canvas != "" || !reflect.DeepEqual(backdrops, want) {
		t.Errorf("canvas %q, backdrops %v", canvas, backdrops)
	}
	if unread := traceProof([]byte(backdropTrace), false).UnreadGrounds; len(unread) != 1 || !unread["#ffffff"] {
		t.Errorf("unread grounds %v", unread) // the letters on the image and on the translucent box
	}
	onPaper := strings.Replace(strings.Replace(backdropTrace, `<fill_image transform="40 0 0 40 0 0"/>`, "", 1), ` alpha=".5"`, "", 1)
	if unread := traceProof([]byte(onPaper), false).UnreadGrounds; len(unread) != 0 {
		t.Errorf("unread grounds without them %v", unread)
	}
	// the canvas, a fill the ink is invisible on and one it reads worse on than on paper are none
	reader := &backdropReader{}
	reader.texts = map[[2]string]*strings.Builder{}
	for _, key := range [][2]string{{"#ffffff", "#000000"}, {"#ffffff", "#fefefe"}, {"#ffff00", "#eeeeee"}, {"#ffff00", "#000080"}} {
		reader.texts[key] = &strings.Builder{}
		reader.texts[key].WriteString("a")
	}
	kept := reader.backdrops("#000000")
	if len(kept) != 1 || kept[0].Fill != "#000080" {
		t.Errorf("kept %v", kept)
	}
}

// A faint letter over a mark that is no opaque fill may be seen: over a thick line, a pattern, a letter in a large size, and a
// coloured band under a white shape. Beside them, and in a frame of thin lines, it stands on the paper.
func TestFaintTextOverAMarkHasAnUnreadGround(t *testing.T) {
	const white = `<fill_text colorspace="DeviceGray" color="1" transform="1 0 0 1 0 0"><span trm="10 0 0 10"><g unicode="x" x="20" y="20" adv=".5"/></span></fill_text>`
	line := func(width, y string) string {
		return `<stroke_path linewidth="` + width + `" colorspace="DeviceRGB" color="0 0 1" transform="1 0 0 1 0 ` + y + `"><moveto x="0" y="0"/><lineto x="80" y="0"/></stroke_path>`
	}
	fill := func(color, corners string) string {
		return `<fill_path colorspace="DeviceRGB" color="` + color + `" transform="1 0 0 1 0 0">` + corners + `</fill_path>`
	}
	const band = `<moveto x="0" y="15"/><lineto x="80" y="15"/><lineto x="80" y="30"/><closepath/>`
	for name, item := range map[string]struct {
		marks  string
		unread bool
	}{
		"bare paper":                    {"", false},
		"a thick line":                  {line("12", "23"), true},
		"a line above":                  {line("12", "40"), false},
		"a pattern":                     {`<clip_path transform="1 0 0 1 0 0">` + band + `</clip_path><tile id="0"></tile><pop_clip/>`, true},
		"a pattern beside":              {`<clip_path transform="1 0 0 1 0 50">` + band + `</clip_path><tile id="0"></tile><pop_clip/>`, false},
		"a large letter":                {`<fill_text colorspace="DeviceRGB" color="0 0 1" transform="1 0 0 1 0 0"><span trm="60 0 0 60"><g unicode="O" x="5" y="5" adv=".8"/></span></fill_text>`, true},
		"a letter of the text":          {`<fill_text colorspace="DeviceRGB" color="0 0 1" transform="1 0 0 1 0 0"><span trm="10 0 0 10"><g unicode="O" x="20" y="20" adv=".8"/></span></fill_text>`, false},
		"a filled circle under a digit": {`<fill_text colorspace="DeviceRGB" color="0 0 1" transform="1 0 0 1 0 0"><span trm="14 0 0 14"><g unicode="●" x="18" y="18" adv=".8"/></span></fill_text>`, true},
		"a band under white":            {fill("0 0 1", band) + fill("1 1 1", band), true},
		"white alone":                   {fill("1 1 1", band), false},
		"a frame": {`<stroke_path linewidth=".4" colorspace="DeviceRGB" color="1 0 0" transform="1 0 0 1 0 0"><moveto x="5" y="5"/><lineto x="60" y="5"/>` +
			`<lineto x="60" y="60"/><lineto x="5" y="60"/><closepath/></stroke_path>`, false},
	} {
		trace := `<page number="1" mediabox="0 0 100 100">` + item.marks + white + `</page>`
		if unread := traceProof([]byte(`<document>`+trace+`</document>`), false).UnreadGrounds["#ffffff"]; unread != item.unread {
			t.Errorf("%s: unread %v", name, unread)
		}
	}
}
