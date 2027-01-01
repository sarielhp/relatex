package pdfpaint

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func filledBox(left, top, right, bottom float64, color string) string {
	return fmt.Sprintf(`<fill_path colorspace="DeviceRGB" color="%s" transform="1 0 0 1 0 0"><moveto x="%g" y="%g"/><lineto x="%g" y="%g"/>`+
		`<lineto x="%g" y="%g"/><lineto x="%g" y="%g"/><closepath/></fill_path>`, color, left, top, right, top, right, bottom, left, bottom)
}

func strokedLine(left, top, right, bottom float64) string {
	return fmt.Sprintf(`<stroke_path linewidth="0.4" colorspace="DeviceGray" color="0" transform="1 0 0 1 0 0"><moveto x="%g" y="%g"/><lineto x="%g" y="%g"/></stroke_path>`,
		left, top, right, bottom)
}

func panelsOfPaint(paint ...string) []PagePanel {
	trace := `<document><page number="1" mediabox="0 0 600 800">` + strings.Join(paint, "") +
		`<fill_text colorspace="DeviceGray" color="0" transform="1 0 0 -1 0 800"><span font="CMR10" trm="10 0 0 10"><g unicode="A" x="100" y="100" adv="0.5"/></span></fill_text>` +
		`</page></document>`
	return traceProof([]byte(trace), false).PagePanels[1]
}

func TestPagePanels(t *testing.T) {
	box := [4]float64{100, 200, 400, 300}
	frame := []string{strokedLine(100, 200, 400, 200), strokedLine(100, 200, 100, 300), strokedLine(400, 200, 400, 300), strokedLine(100, 300, 400, 300)}
	for name, test := range map[string]struct {
		paint []string
		want  []PagePanel
	}{
		"an even ground":            {[]string{filledBox(100, 200, 400, 300, "0.8 0.8 0.8")}, []PagePanel{{Box: box, Fill: "#cccccc"}}},
		"the ground of the page":    {[]string{filledBox(0, 0, 600, 800, "0.8 0.8 0.8")}, nil},
		"a white ground":            {[]string{filledBox(100, 200, 400, 300, "1 1 1")}, nil},
		"the ground of a few words": {[]string{filledBox(100, 200, 150, 215, "0.8 0.8 0.8")}, nil},
		"a box in a box": {[]string{filledBox(100, 200, 400, 300, "0.8 0.8 0.8"), filledBox(150, 220, 300, 260, "1 0 0")},
			[]PagePanel{{Box: box, Fill: "#cccccc"}}},
		"a frame painted as the larger of two grounds": {[]string{filledBox(100, 200, 400, 300, "0 0 1"), filledBox(101, 201, 399, 299, "0.8 0.8 0.8")},
			[]PagePanel{{Box: box, Fill: "#cccccc", Line: "#0000ff", LineWidth: 1}}},
		"a title on the larger of two grounds": {[]string{filledBox(100, 200, 400, 300, "0 0 1"), filledBox(101, 220, 399, 299, "0.8 0.8 0.8")},
			[]PagePanel{{Box: box, Fill: "#cccccc", Line: "#0000ff", LineWidth: 1, Title: [4]float64{100, 200, 400, 220}, TitleFill: "#0000ff"}}},
		"a title across the upper edge": {[]string{filledBox(100, 200, 400, 300, "0.8 0.8 0.8"), filledBox(110, 192, 250, 208, "1 1 1")},
			[]PagePanel{{Box: box, Fill: "#cccccc", Title: [4]float64{110, 192, 250, 208}, TitleFill: "#ffffff"}}},
		"a frame of four lines":  {frame, []PagePanel{{Box: [4]float64{100, 199.8, 400, 300.2}, Line: "#000000", LineWidth: 0.4}}},
		"three lines of a frame": {frame[:3], nil},
		"a ground with a hole":   {[]string{holedClip(100, 200, 400, 300, 5), filledBox(100, 200, 400, 300, "0 1 1"), "<pop_clip/>"}, nil},
		"a ground in a box":      {[]string{holedClip(100, 200, 400, 300, 0), filledBox(0, 0, 600, 700, "0 1 1"), "<pop_clip/>"}, []PagePanel{{Box: box, Fill: "#00ffff"}}},
	} {
		got := panelsOfPaint(test.paint...)
		if len(got) != len(test.want) {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		for at, panel := range got {
			if want := test.want[at]; panel.Fill != want.Fill || panel.Line != want.Line || panel.TitleFill != want.TitleFill ||
				math.Abs(panel.LineWidth-want.LineWidth) > 0.01 || !sameBox(panel.Title, want.Title) || !sameBox(panel.Box, want.Box) {
				t.Errorf("%s: %+v, want %+v", name, panel, want)
			}
		}
	}
}

// holedClip clips to a box without the smaller one in its middle; an edge of 0 leaves no hole.
func holedClip(left, top, right, bottom, edge float64) string {
	ring := func(by float64) string {
		return fmt.Sprintf(`<moveto x="%g" y="%g"/><lineto x="%g" y="%g"/><lineto x="%g" y="%g"/><lineto x="%g" y="%g"/><closepath/>`,
			left+by, top+by, right-by, top+by, right-by, bottom-by, left+by, bottom-by)
	}
	path := ring(0)
	if edge > 0 {
		path += ring(edge)
	}
	return `<clip_path winding="eofill" transform="1 0 0 1 0 0">` + path + `</clip_path>`
}

// A picture of a dense grid: no line of it is near another's end, and none is compared with all.
func TestFramesOfADenseGrid(t *testing.T) {
	var panels panelReader
	var rules pageRulesReader
	for index := range 60_000 {
		at := 50 + float64(index)*0.003
		panels.upright = append(panels.upright, panelArea{box: [4]float64{at, 20, at + 0.01, 280}})
		panels.across = append(panels.across, panelArea{box: [4]float64{10, at, 290, at + 0.01}})
		rules.candidates = append(rules.candidates, HorizontalRule{Left: 10, Top: at, Right: 290, Bottom: at + 0.01})
		rules.frames = append(rules.frames, [4]float64{at, 20, at + 0.01, 280})
	}
	rules.page, rules.panels = 1, panels
	began := time.Now()
	rules.finishPage()
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("%v", took)
	}
	if len(rules.pages[1]) != 60_000 {
		t.Errorf("%d rules", len(rules.pages[1]))
	}
}

func sameBox(one, other [4]float64) bool {
	for side := range one {
		if math.Abs(one[side]-other[side]) > 0.25 {
			return false
		}
	}
	return true
}
