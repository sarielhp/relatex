package assets

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"os"
	"strings"
	"testing"
)

// A blue picture with a white field, as mutool writes it from a PDF in printing colours; the screen has it in its own colours.
func TestPicturesInPrintingColoursAreShownInThoseOfTheScreen(t *testing.T) {
	inks, err := os.ReadFile("testdata/inks.jpeg")
	if err != nil {
		t.Fatal(err)
	}
	const head = `<image href="data:image/jpeg;base64,`
	svg := screenColours([]byte(head + base64.StdEncoding.EncodeToString(inks) + `"/>`))
	encoded, ok := strings.CutPrefix(strings.TrimSuffix(string(svg), `"/>`), head)
	data, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || err != nil {
		t.Fatalf("%v %.80s", err, svg)
	}
	picture, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, place := range []struct {
		x, y    int
		r, g, b uint32
	}{{1, 1, 30, 115, 185}, {12, 15, 255, 255, 255}} {
		r, g, b, _ := picture.At(place.x, place.y).RGBA()
		for index, pair := range [3][2]uint32{{r >> 8, place.r}, {g >> 8, place.g}, {b >> 8, place.b}} {
			if max(pair[0], pair[1])-min(pair[0], pair[1]) > 30 {
				t.Errorf("at %d,%d channel %d is %d, not about %d", place.x, place.y, index, pair[0], pair[1])
			}
		}
	}
	if again := screenColours(svg); !bytes.Equal(again, svg) {
		t.Error("a picture in the colours of the screen changed")
	}
}

// The lines of a figure in printing colours; a red the figure also has in the screen's numbers, and black, stay.
func TestLinesInPrintingColours(t *testing.T) {
	const trace = `<fill_path colorspace="DeviceCMYK" color=".896484 .767578 0 0"/><fill_path colorspace="DeviceCMYK" color="0 1 1 0"/>` +
		`<stroke_path colorspace="DeviceRGB" color="1 0 0"/><stroke_path colorspace="DeviceCMYK" color="0 0 0 1"/>`
	got := inkColours([]byte(`<path fill="#1a3bff"/><path fill="#ff0000"/><path stroke="#000000"/>`), func() []byte { return []byte(trace) })
	if want := `<path fill="#394ca8"/><path fill="#ff0000"/><path stroke="#000000"/>`; string(got) != want {
		t.Errorf("%s", got)
	}
	const half = `<fill_path colorspace="DeviceCMYK" color=".9 .77 0 0"/>`
	if got := inkColours([]byte(`<path fill="#1a3bff"/>`), func() []byte { return []byte(half) }); strings.Contains(string(got), "1a3bff") {
		t.Errorf("a colour half a step between two was not found: %s", got)
	}
	greys := `<path stroke="#000000"/><path fill="#cccccc"/>`
	if got := inkColours([]byte(greys), func() []byte { t.Error("a figure without colours was traced"); return nil }); string(got) != greys {
		t.Errorf("%s", got)
	}
}

// Two printing colours that mutool gives one colour of the screen: each area has its own while the SVG uses it as often as the page paints it.
func TestTwoPrintingColoursOfOneScreenColour(t *testing.T) {
	const one, other = `<fill_path colorspace="DeviceCMYK" color="0 1 .4 .6"/>`, `<fill_path colorspace="DeviceCMYK" color="0 .4 1 .6"/>`
	colours := func(svg, trace string) string {
		return string(inkColours([]byte(svg), func() []byte { return []byte(trace) }))
	}
	const areas = `<path fill="#660000"/><path fill="#660000"/>`
	if got := colours(areas, one+other); got != `<path fill="#740427"/><path fill="#754806"/>` {
		t.Errorf("%s", got)
	}
	if got := colours(areas, other+one); got != `<path fill="#754806"/><path fill="#740427"/>` {
		t.Errorf("the other way round: %s", got)
	}
	if got := colours(areas, one+`<fill_path colorspace="DeviceRGB" color=".4 0 0"/>`); got != `<path fill="#740427"/><path fill="#660000"/>` {
		t.Errorf("beside a colour of the screen: %s", got)
	}
	if got := colours(areas, one+other+one); strings.Contains(got, "660000") {
		t.Errorf("another number of uses: %s", got)
	}
}
