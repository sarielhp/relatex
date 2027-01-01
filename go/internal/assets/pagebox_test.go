package assets

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/pdfpage"
)

// croppedPDF is a one-page PDF with these boxes and a square of the full width of the crop box.
func croppedPDF(media, crop string) []byte {
	content := "1 0 0 rg -20 -20 140 140 re f"
	return []byte("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1/MediaBox[" + media + "]>>endobj\n" +
		"3 0 obj<</Type/Page/Parent 2 0 R/CropBox[" + crop + "]/Contents 4 0 R/Resources<<>>>>endobj\n" +
		"4 0 obj<</Length " + strconv.Itoa(len(content)) + ">>stream\n" + content + "\nendstream endobj\ntrailer<</Root 1 0 R>>\n")
}

// A crop box beyond the media box is what TeX takes for the size of the picture, and the whole of it is printed.
func TestThePageIsDrawnToItsCropBox(t *testing.T) {
	for _, tool := range []string{"mutool", "qpdf"} {
		if command.Resolve(tool) == "" {
			t.Skipf("no %s", tool)
		}
	}
	for name, test := range map[string]struct {
		media, crop   string
		width, height float64
		wide          bool
	}{
		"beyond it":          {"0 0 100 100", "-20 -20 120 110", 140, 130, true},
		"corners reversed":   {"100 100 0 0", "120 110 -20 -20", 140, 130, true},
		"inside it":          {"0 0 100 100", "10 10 60 50", 50, 40, false},
		"another box of TeX": {"0 0 100 100", "10 10 60 50", 100, 100, false},
	} {
		d := &Derivatives{data: croppedPDF(test.media, test.crop), mime: "application/pdf", pages: map[[2]any][]byte{}, wide: map[[2]any][]byte{}}
		wide := pdfpage.Widened(d.data, 1, "cropbox")
		if (wide != nil) != test.wide {
			t.Errorf("%s: widened %v", name, wide != nil)
			continue
		}
		page := d.wholePage(decodedPlacement{page: int64(1), pagebox: "cropbox"}, test.width, test.height)
		drawn, known := drawnSize(parseREXML(string(page)))
		if want := [2]float64{test.width, test.height}; test.wide && (!known || drawn != want) {
			t.Errorf("%s: drawn %v, want %v", name, drawn, want)
		}
	}
}

func TestAPageCutToItsMediaBox(t *testing.T) {
	for name, test := range map[string]struct {
		drawn [2]float64
		cut   bool
	}{"cut": {[2]float64{144, 144}, true}, "the same": {[2]float64{185, 193}, false}, "turned": {[2]float64{193.4, 185.4}, false},
		"larger": {[2]float64{200, 200}, false}, "one side": {[2]float64{185.4, 180}, true}} {
		if got := cutToMedia(test.drawn, 185.4, 193.4); got != test.cut {
			t.Errorf("%s: %v", name, got)
		}
	}
	for svg, want := range map[string]string{
		"<svg viewBox='0 0 10 20.5' width='3pt'/>": "10 20.5", "<svg width='10pt' height='20px'/>": "10 20", "<svg width='10'/>": "", "<svg viewBox='a b c d'/>": "",
	} {
		sides, known := drawnSize(parseREXML(svg))
		got := ""
		if known {
			got = strings.Join([]string{strconv.FormatFloat(sides[0], 'g', -1, 64), strconv.FormatFloat(sides[1], 'g', -1, 64)}, " ")
		}
		if got != want {
			t.Errorf("%s: %q, want %q", svg, got, want)
		}
	}
}
