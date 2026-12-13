package pdfpaint

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestInkHexRoundsAsTheCollectorDoes(t *testing.T) {
	cases := []struct {
		space  string
		values []string
		hex    string
	}{
		{"DeviceGray", []string{"0"}, ""},
		{"DeviceRGB", []string{"0", "0", "0"}, ""},
		{"DeviceGray", []string{".25"}, "#404040"},
		{"DeviceRGB", []string{"1", "0", "0"}, "#ff0000"},
		{"DeviceRGB", []string{"0", "0", ".5"}, "#000080"},
		{"DeviceGray", []string{"1"}, "#ffffff"},
		{"DeviceCMYK", []string{"0", "0", "0", "1"}, ""},
		{"DeviceCMYK", []string{"0", "1", "1", "0"}, "#ff0000"},
		{"Separation(DeviceCMYK,Cyan)", []string{"1"}, "#00ffff"},
	}
	for _, c := range cases {
		got, ok := InkHex(c.space, c.values)
		if !ok || got != c.hex {
			t.Errorf("InkHex(%s, %v) = %q, %v, want %q", c.space, c.values, got, ok, c.hex)
		}
	}
	for _, c := range []struct {
		space  string
		values []string
	}{{"DeviceCMYK", []string{"0", "0", "1"}}, {"Separation(DeviceCMYK,PANTONE 300)", []string{"1"}}, {"Separation(DeviceCMYK,Cyan)", []string{".5"}}, {"DeviceGray", []string{"0", "0"}}, {"DeviceRGB", []string{"x", "0", "0"}}, {"Indexed", []string{"1"}}} {
		if _, ok := InkHex(c.space, c.values); ok {
			t.Errorf("InkHex(%s, %v) was accepted", c.space, c.values)
		}
	}
}

func fillTrace(attributes string) []byte {
	return []byte(`<document><page number="1" mediabox="0 0 10 10"><group bbox="0 0 10 10" isolated="1" knockout="0" blendmode="Normal" alpha="1">` +
		`<fill_text ` + attributes + `><span trm="1 0 0 1"><g unicode="a" x="1" y="1" adv="1"/></span></fill_text></group></page></document>`)
}

// Invisible text (render mode 3) paints nothing: it is neither ink nor a counted glyph.
func TestInspectTraceIgnoresInvisibleText(t *testing.T) {
	trace := strings.Replace(string(fillTrace(`colorspace="DeviceGray" color="0"`)), "</group>",
		`<ignore_text><span trm="1 0 0 1"><g unicode="x" x="1" y="1" adv="1"/></span></ignore_text></group>`, 1)
	pages, glyphs, inks, _, _ := inspectTrace([]byte(trace), false)
	if pages != 1 || glyphs != 1 || len(inks) != 0 {
		t.Errorf("pages %d glyphs %d inks %v", pages, glyphs, inks)
	}
}

func TestInspectTraceCollectsOpaqueColoredInk(t *testing.T) {
	pages, glyphs, inks, _, _ := inspectTrace(fillTrace(`colorspace="DeviceRGB" color="1 0 0"`), false)
	if pages != 1 || glyphs != 1 || len(inks) != 1 || inks[0] != "#ff0000" {
		t.Errorf("pages %d glyphs %d inks %v", pages, glyphs, inks)
	}
	if _, _, inks, _, _ := inspectTrace(fillTrace(`colorspace="DeviceGray" color="0"`), false); len(inks) != 0 {
		t.Errorf("black recorded as ink: %v", inks)
	}
}

func TestInspectTraceRejectsTranslucentOrUnsupportedInk(t *testing.T) {
	for _, attributes := range []string{`colorspace="DeviceRGB" color="1 0 0" alpha=".5"`, `colorspace="Lab" color="0 0 0"`, `colorspace="Separation(DeviceCMYK,Spot)" color="1"`} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was accepted", attributes)
				}
			}()
			inspectTrace(fillTrace(attributes), false)
		}()
	}
}

// A run at alpha exactly 0 paints nothing: it is neither ink nor a counted glyph, and a run at a small positive
// alpha is still rejected (papers3/0655: 51 invisible runs).
func TestInspectTraceIgnoresFullyTransparentRuns(t *testing.T) {
	trace := strings.Replace(string(fillTrace(`colorspace="DeviceGray" color="0"`)), "</group>",
		`<fill_text colorspace="DeviceRGB" color="1 0 0" alpha="0"><span trm="1 0 0 1"><g unicode="x" x="1" y="1" adv="1"/></span></fill_text></group>`, 1)
	pages, glyphs, inks, _, _ := inspectTrace([]byte(trace), false)
	if pages != 1 || glyphs != 1 || len(inks) != 0 {
		t.Errorf("pages %d glyphs %d inks %v", pages, glyphs, inks)
	}
	defer func() {
		if recover() == nil {
			t.Error("alpha .01 was accepted")
		}
	}()
	inspectTrace(fillTrace(`colorspace="DeviceGray" color="0" alpha=".01"`), false)
}

// A translucent run inside a figure's own group (a group that is not the page's) is the figure's paint, as
// PDFTextPaint.verify_run! reads it: counted, but no ink; outside such a group it is still rejected
// (papers6/0369, 0744: plots with alpha .5 and .7 labels).
func TestTranslucentTextInAFigureGroupIsFigurePaint(t *testing.T) {
	text := `<fill_text colorspace="DeviceRGB" color="1 0 0" alpha=".5"><span trm="1 0 0 1"><g unicode="x" x="1" y="1" adv="1"/></span></fill_text>`
	inside := strings.Replace(string(fillTrace(`colorspace="DeviceGray" color="0"`)), "</group>",
		`<group bbox="1 1 5 5" isolated="0" knockout="0" blendmode="Normal" alpha="1">`+text+`</group></group>`, 1)
	pages, glyphs, inks, _, _ := inspectTrace([]byte(inside), true)
	if pages != 1 || glyphs != 2 || len(inks) != 0 {
		t.Errorf("pages %d glyphs %d inks %v", pages, glyphs, inks)
	}
	defer func() {
		if recover() == nil {
			t.Error("translucent page text was accepted")
		}
	}()
	inspectTrace([]byte(strings.Replace(string(fillTrace(`colorspace="DeviceGray" color="0"`)), "</group>", text+"</group>", 1)), false)
}

// papers6/1467: PGF opacity paints TikZ node text through a bare ExtGState (alpha on the run
// itself, no transparency group open). Such a run is that figure's paint only when every glyph
// it paints lies in a placed figure box; outside a box, with no box, mixed, glyphless or in an
// unsupported ink it stays refused, and the same run opaque is document ink as before. Without
// this admission the product's own capture degrades (text.paint_unverified), the page loses
// its text paint CSS, and the browser paints link text in the link colour.
func TestTranslucentPGFTextInAPlacedFigureBoxIsThatFiguresPaint(t *testing.T) {
	boxes := FigureBoxes{1: {{90, 412, 280, 612}}}
	run := `<fill_text colorspace="DeviceRGB" color="1 0 0" alpha=".75" transform="1 0 0 -1 0 792">` +
		`<span trm="1 0 0 1"><g unicode="B" x="100" y="500"/><g unicode="C" x="110" y="500"/></span></fill_text>`
	trace := func(body string) []byte {
		return []byte(`<document><page number="1" mediabox="0 0 612 792">` +
			`<fill_text colorspace="DeviceGray" color="0"><span trm="1 0 0 1"><g unicode="A"/></span></fill_text>` + body + `</page></document>`)
	}
	if pages, glyphs, inks, _, _ := inspectTrace(trace(run), false, boxes); pages != 1 || glyphs != 3 || len(inks) != 0 {
		t.Errorf("pages %d glyphs %d inks %v, want the run counted with no ink", pages, glyphs, inks)
	}
	if _, glyphs, inks, _, _ := inspectTrace(trace(strings.Replace(run, `alpha=".75"`, `alpha="1"`, 1)), false, boxes); glyphs != 3 || len(inks) != 1 || inks[0] != "#ff0000" {
		t.Errorf("glyphs %d inks %v, want the opaque run as document ink", glyphs, inks)
	}
	refusals := []struct {
		name  string
		trace []byte
		boxes FigureBoxes
	}{
		{"outside the box", trace(strings.Replace(run, `x="100"`, `x="10"`, 1)), boxes},
		{"one glyph outside", trace(strings.Replace(run, `x="110"`, `x="400"`, 1)), boxes},
		{"no figure evidence", trace(run), nil},
		{"empty figure boxes", trace(run), FigureBoxes{}},
		{"a box the glyphs miss", trace(run), FigureBoxes{1: {{200, 412, 280, 612}}}},
		{"glyphless", trace(strings.Replace(run, `<g unicode="B" x="100" y="500"/><g unicode="C" x="110" y="500"/>`, ``, 1)), boxes},
		{"unsupported ink", trace(strings.Replace(run, `DeviceRGB" color="1 0 0"`, `Separation(DeviceCMYK,Pantone)" color="1"`, 1)), boxes},
	}
	for _, refusal := range refusals {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was accepted", refusal.name)
				}
			}()
			inspectTrace(refusal.trace, false, refusal.boxes)
		}()
	}
}

func coloredDocument(color string, inks any) map[string]any {
	proof := map[string]any{"status": "native_text_paint_verified", "pages": int64(1), "glyphs": int64(1), "color": paintmodel.Color,
		"pdf_sha256": sha64("a"), "helper_sha256": sha64("b"), "trace_sha256": sha64("c")}
	if inks != nil {
		proof["inks"] = inks
	}
	span := map[string]any{"type": "text", "text": "x"}
	if color != "" {
		span["color"] = color
	}
	return map[string]any{"text_paint": proof, "nodes": map[string]any{"n": map[string]any{"content": []any{span}}}}
}

func sha64(letter string) string { return strings.Repeat(letter, 64) }

func TestValidateTextRequiresEverySpanColorToBePaintedNatively(t *testing.T) {
	for _, document := range []map[string]any{
		coloredDocument("", nil), coloredDocument("#ff0000", []any{"#00ff00", "#ff0000"}),
	} {
		if err := paintmodel.ValidateText(document); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		document map[string]any
		message  string
	}{
		{coloredDocument("#ff0000", nil), "Text color is not painted natively: #ff0000"},
		{coloredDocument("#ff0000", []any{"#00ff00"}), "Text color is not painted natively: #ff0000"},
		{coloredDocument("#ff0000", []any{"#ff0000", "#00ff00"}), "Invalid native text paint proof"},
		{coloredDocument("", []any{"#000000"}), "Invalid native text paint proof"},
		{coloredDocument("", []any{"red"}), "Invalid native text paint proof"},
	} {
		err := paintmodel.ValidateText(test.document)
		var failure stagefail.Failure
		ok := errors.As(err, &failure)
		if !ok || failure.Message != test.message {
			t.Errorf("got %T %v, want %q", err, err, test.message)
		}
	}
}

// A figure drawn at alpha .8 has its own translucent group: figure paint, not text. Text painted
// through such a group stays rejected.
func TestTranslucentFigureGroupIsAcceptedOnlyWithoutTextInside(t *testing.T) {
	page := `<group bbox="0 0 10 10" isolated="1" knockout="0" blendmode="Normal" alpha="1">`
	figure := `<group bbox="1 1 5 5" isolated="0" knockout="0" blendmode="Normal" alpha=".8">`
	text := `<fill_text colorspace="DeviceGray" color="0"><span trm="1 0 0 1"><g unicode="a" x="1" y="1" adv="1"/></span></fill_text>`
	trace := func(body string) []byte {
		return []byte(`<document><page number="1" mediabox="0 0 10 10">` + page + body + `</group></page></document>`)
	}
	if pages, glyphs, _, _, _ := inspectTrace(trace(figure+`</group>`+text), true); pages != 1 || glyphs != 1 {
		t.Errorf("a translucent figure beside the text: pages %d glyphs %d", pages, glyphs)
	}
	for name, body := range map[string]string{
		"text inside": figure + text + `</group>`,
		"clear group": strings.Replace(figure, ".8", "0", 1) + `</group>` + text,
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was accepted", name)
				}
			}()
			inspectTrace(trace(body), true)
		}()
	}
}

// An embedded figure's form box may reach past the page (papers5/1192, a box from y -139): a nested group that is neither
// isolated nor knockout, Normal and opaque paints as its parent does, so its extent is no reason to refuse the page's text
// paint; an isolated or knockout group that reaches past the page stays refused.
func TestOpaquePassThroughGroupMayReachPastThePage(t *testing.T) {
	page := `<group bbox="0 0 10 10" isolated="1" knockout="0" blendmode="Normal" alpha="1">`
	text := `<fill_text colorspace="DeviceGray" color="0"><span trm="1 0 0 1"><g unicode="a" x="1" y="1" adv="1"/></span></fill_text>`
	trace := func(body string) []byte {
		return []byte(`<document><page number="1" mediabox="0 0 10 10">` + page + body + `</group></page></document>`)
	}
	reaching := func(isolated, knockout string) string {
		return `<group bbox="1 -4 5 5" isolated="` + isolated + `" knockout="` + knockout + `" blendmode="Normal" alpha="1">` + text + `</group>`
	}
	if pages, glyphs, _, _, _ := inspectTrace(trace(reaching("0", "0")), true); pages != 1 || glyphs != 1 {
		t.Errorf("an opaque pass-through group reaching past the page: pages %d glyphs %d", pages, glyphs)
	}
	for name, body := range map[string]string{"isolated": reaching("1", "0"), "knockout": reaching("0", "1")} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("a %s group reaching past the page was accepted", name)
				}
			}()
			inspectTrace(trace(body), true)
		}()
	}
}

func TestCanvaFigureTranslucentGroupsAdmitOnlyExactText(t *testing.T) {
	page := `<group bbox="0 0 10 10" isolated="1" knockout="0" blendmode="Normal" alpha="1">`
	figure := `<group bbox="1 1 5 5" isolated="0" knockout="0" blendmode="Normal" alpha="1">`
	group := `<group bbox="2 2 4 4" isolated="1" knockout="0" blendmode="Normal" alpha=".7">`
	text := `<fill_text colorspace="DeviceGray" color="0"><span trm="1 0 0 1"><g unicode="a" x="1" y="1" adv="1"/></span></fill_text>`
	boxes := FigureBoxes{1: {{1, 5, 5, 9}}}
	trace := func(inside bool, alpha, blend, isolated string) []byte {
		outer := figure
		if !inside {
			outer = ""
		}
		g := strings.NewReplacer(`alpha=".7"`, `alpha="`+alpha+`"`, `blendmode="Normal"`, `blendmode="`+blend+`"`, `isolated="1"`, `isolated="`+isolated+`"`).Replace(group)
		return []byte(`<document><page number="1" mediabox="0 0 10 10">` + page + outer + g + text + `</group></group>` + func() string {
			if inside {
				return `</group>`
			}
			return ""
		}() + `</page></document>`)
	}
	for _, alpha := range []string{".7", ".85"} {
		if pages, glyphs, _, _, _ := inspectTrace(trace(true, alpha, "Normal", "1"), true, boxes); pages != 1 || glyphs != 1 {
			t.Errorf("alpha %s: pages %d glyphs %d", alpha, pages, glyphs)
		}
	}
	clip := strings.ReplaceAll(string(trace(true, ".7", "Normal", "1")), "fill_text", "clip_text")
	clip = strings.Replace(clip, "</clip_text>", `</clip_text><layer name="OCView"><fill_path color="1 0 0"/></layer>`, 1)
	inspectTrace([]byte(clip), true, boxes)
	for _, entry := range []struct {
		name  string
		trace string
		boxes FigureBoxes
	}{{"wrong box", string(trace(true, ".7", "Normal", "1")), FigureBoxes{1: {{2, 5, 6, 9}}}}, {"bad clip alpha", strings.Replace(clip, `alpha=".7"`, `alpha=".8"`, 1), boxes}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was accepted", entry.name)
				}
			}()
			inspectTrace([]byte(entry.trace), true, entry.boxes)
		}()
	}
	for _, c := range []struct {
		inside                 bool
		alpha, blend, isolated string
	}{{true, ".7001", "Normal", "1"}, {true, ".8", "Normal", "1"}, {true, ".7", "Multiply", "1"}, {true, ".7", "Normal", "0"}, {false, ".7", "Normal", "1"}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%+v was accepted", c)
				}
			}()
			inspectTrace(trace(c.inside, c.alpha, c.blend, c.isolated), true, boxes)
		}()
	}
}

// papers4/0958: the figure evidence is the glyph map the acceptance reads, the external pass that
// probe.json names; a higher-numbered pass of a control PDF is another build's graphics.
func TestReadFigureBoxesUsesTheProbePassTheAcceptanceReads(t *testing.T) {
	probe := t.TempDir()
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// One page, 792 bp high (sp = 1/65781.76 bp), an included graphic at 90..280 by 180..380 from the top.
	page := func(x0, y0, x1, y1 string) string {
		return `{"page":1,"height":52099113.92,"images":[[` + x0 + "," + y0 + "," + x1 + "," + y1 + `]],"rasters":[]}` + "\n"
	}
	write(filepath.Join(probe, "external", "output", "pass-3.jsonl.glyphs.jsonl"), page("5920358.4", "11840716.8", "18418892.8", "24997068.8"))
	write(filepath.Join(probe, "external", "output", "pass-1.jsonl.glyphs.jsonl"), page("3289088", "3946905.6", "4604611.2", "5262540.8"))
	write(filepath.Join(probe, "control", "output", "pass-9.jsonl.glyphs.jsonl"), page("3289088", "3946905.6", "4604611.2", "5262540.8"))
	pdf := filepath.Join(probe, "control", "output", "main.pdf")
	write(pdf, "")
	write(filepath.Join(probe, "probe.json"), `{"results":{"external":{"passes":3}}}`)

	boxes := readFigureBoxes(pdf)
	if len(boxes[1]) != 1 {
		t.Fatalf("boxes = %v, want one placed graphic", boxes)
	}
	if got := boxes[1][0]; math.Abs(got[0]-90) > 0.001 || math.Abs(got[1]-412) > 0.001 || math.Abs(got[3]-612) > 0.001 {
		t.Errorf("box = %v, want [90 412 280 612] from external pass 3", got)
	}
	write(filepath.Join(probe, "probe.json"), `{"results":{"external":{"passes":4}}}`)
	if none := readFigureBoxes(pdf); none != nil {
		t.Errorf("a pass with no glyph map took another build's boxes: %v", none)
	}
	if err := os.Remove(filepath.Join(probe, "probe.json")); err != nil {
		t.Fatal(err)
	}
	if none := readFigureBoxes(pdf); none != nil {
		t.Errorf("no probe.json gave boxes: %v", none)
	}
}

// papers4/0991: a placed raster figure sets its labels as text clips and fills its image through each; inside the
// figure's own group that is the graphic's paint, run after run. Outside a placed figure a clip text stays refused.
func TestPlacedFigureTextClipsAreTheGraphicsPaint(t *testing.T) {
	page := `<group bbox="0 0 10 10" isolated="1" knockout="0" blendmode="Normal" alpha="1">`
	figure := `<group bbox="1 1 5 5" isolated="0" knockout="0" blendmode="Normal" alpha="1">`
	text := `<fill_text colorspace="DeviceGray" color="0"><span trm="1 0 0 1"><g unicode="a" x="1" y="1" adv="1"/></span></fill_text>`
	label := `<clip_text><span trm="1 0 0 1"><g unicode="a" x="1" y="1" adv="1"/></span></clip_text><fill_image/><pop_clip/>`
	trace := []byte(`<document><page number="1" mediabox="0 0 10 10">` + page + text + figure + label + label + `</group></group></page></document>`)
	if pages, glyphs, _, _, _ := inspectTrace(trace, true, FigureBoxes{1: {{1, 5, 5, 9}}}); pages != 1 || glyphs != 3 {
		t.Errorf("pages %d glyphs %d", pages, glyphs)
	}
	defer func() {
		if recover() == nil {
			t.Error("clip texts outside a placed figure were accepted")
		}
	}()
	inspectTrace(trace, true, FigureBoxes{1: {{2, 5, 6, 9}}})
}

// A translucent group is figure paint only at or inside the placed figure's group: an outer
// translucent non-figure group wrapping that group composites the text as page paint and stays
// rejected, even though a placed figure group lies within it.
func TestOuterTranslucentGroupWrappingPlacedFigureIsRejected(t *testing.T) {
	page := `<group bbox="0 0 10 10" isolated="1" knockout="0" blendmode="Normal" alpha="1">`
	figure := `<group bbox="1 1 5 5" isolated="0" knockout="0" blendmode="Normal" alpha="1">`
	text := `<fill_text colorspace="DeviceGray" color="0"><span trm="1 0 0 1"><g unicode="a" x="1" y="1" adv="1"/></span></fill_text>`
	boxes := FigureBoxes{1: {{1, 5, 5, 9}}}
	trace := func(groups, closes string) []byte {
		return []byte(`<document><page number="1" mediabox="0 0 10 10">` + page + groups + text + closes + `</group></page></document>`)
	}
	translucent := func(bbox, alpha string) string {
		return `<group bbox="` + bbox + `" isolated="1" knockout="0" blendmode="Normal" alpha="` + alpha + `">`
	}
	for _, alpha := range []string{".7", ".85"} {
		inside := trace(figure+translucent("2 2 4 4", alpha), `</group></group>`)
		if pages, glyphs, _, _, _ := inspectTrace(inside, true, boxes); pages != 1 || glyphs != 1 {
			t.Errorf("alpha %s inside a placed figure: pages %d glyphs %d", alpha, pages, glyphs)
		}
		itself := trace(translucent("1 1 5 5", alpha), `</group>`)
		if pages, glyphs, _, _, _ := inspectTrace(itself, true, boxes); pages != 1 || glyphs != 1 {
			t.Errorf("alpha %s on the placed figure group itself: pages %d glyphs %d", alpha, pages, glyphs)
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("alpha %s outer translucent group wrapping a placed figure was accepted", alpha)
				}
			}()
			outer := trace(translucent("2 2 4 4", alpha)+figure, `</group></group>`)
			inspectTrace(outer, true, boxes)
		}()
	}
}

func TestDecodeFigureBoxesTruncatedOrMalformedReturnsNil(t *testing.T) {
	directory := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	valid := `{"page":1,"height":52099113.92,"images":[[5920358.4,11840716.8,18418892.8,24997068.8]],"rasters":[]}` + "\n"
	if boxes := decodeFigureBoxes(write("valid.jsonl", valid)); boxes == nil || len(boxes[1]) != 1 {
		t.Errorf("a valid glyph map: boxes = %v, want one placed graphic", boxes)
	}
	if boxes := decodeFigureBoxes(write("empty.jsonl", "")); boxes == nil || len(boxes) != 0 {
		t.Errorf("an empty glyph map: boxes = %v, want no boxes", boxes)
	}
	for _, entry := range []struct{ name, text string }{
		{"truncated-after-valid.jsonl", valid + `{"page":2,"height":52099`},
		{"truncated-before-any-page.jsonl", `{"page":1,"hei`},
		{"malformed.jsonl", "{not json}\n"},
		{"malformed-after-valid.jsonl", valid + "not json\n"},
	} {
		if boxes := decodeFigureBoxes(write(entry.name, entry.text)); boxes != nil {
			t.Errorf("%s: boxes = %v, want nil", entry.name, boxes)
		}
	}
}
