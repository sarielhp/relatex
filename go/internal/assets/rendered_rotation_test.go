package assets

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// A rotated page is wider or taller as shown, and its paper is named in that shown orientation.
func TestPageBoxShownSizeAndLandscape(t *testing.T) {
	cases := []struct {
		rotation  int
		width     float64
		height    float64
		landscape bool
	}{
		{0, 612, 792, false},
		{90, 792, 612, true},
		{180, 612, 792, false},
		{270, 792, 612, true},
	}
	for _, test := range cases {
		box := pageBox{width: 612, height: 792, rotation: test.rotation}
		width, height := box.shown()
		if width != test.width || height != test.height || box.landscape() != test.landscape {
			t.Errorf("rotation %d: shown %v x %v landscape %v, want %v x %v %v",
				test.rotation, width, height, box.landscape(), test.width, test.height, test.landscape)
		}
	}
}

// Every crop box, drawn box and lowered depth is read in the page's shown orientation.
func TestShownGeometryFollowsPageRotation(t *testing.T) {
	region := [4]float64{100.25 * spPerBP, 200.5 * spPerBP, 300.75 * spPerBP, 260.25 * spPerBP}
	cases := []struct {
		rotation int
		crop     [4]int64
		picture  [4]float64
		lowered  int64
	}{
		{0, [4]int64{100, 531, 201, 61}, [4]float64{100.25, 531.75, 300.75, 591.5}, int64(math.Round(0.5 * spPerBP))},
		{90, [4]int64{200, 100, 61, 201}, [4]float64{200.5, 100.25, 260.25, 300.75}, int64(math.Round(0.25 * spPerBP))},
		{180, [4]int64{311, 200, 201, 61}, [4]float64{311.25, 200.5, 511.75, 260.25}, int64(math.Round(0.75 * spPerBP))},
		{270, [4]int64{531, 311, 61, 201}, [4]float64{531.75, 311.25, 591.5, 511.75}, int64(math.Round(0.25 * spPerBP))},
	}
	for _, test := range cases {
		box := pageBox{width: 612, height: 792, rotation: test.rotation}
		if got := shownCropBox(region, box); got != test.crop {
			t.Errorf("rotation %d: shownCropBox = %v, want %v", test.rotation, got, test.crop)
		}
		if got := pictureBox(region, box); got != test.picture {
			t.Errorf("rotation %d: pictureBox = %v, want %v", test.rotation, got, test.picture)
		}
		if got := shownLowered(region, box); got != test.lowered {
			t.Errorf("rotation %d: shownLowered = %d, want %d", test.rotation, got, test.lowered)
		}
	}
}

func rotatedPagePDF(rotation int) []byte {
	stream := "0 0 100 50 re f\n"
	return pdfOf([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 600] /Rotate %d /Contents 4 0 R >>", rotation),
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	})
}

// pdfinfo's page rotation is normalized to 0, 90, 180 or 270.
func TestPageSizesReadsNormalizedRotation(t *testing.T) {
	if command.Resolve("pdfinfo") == "" {
		t.Skip("pdfinfo not installed")
	}
	for _, test := range []struct{ degrees, want int }{{90, 90}, {180, 180}, {270, 270}, {-90, 270}, {-180, 180}} {
		path := filepath.Join(t.TempDir(), "page.pdf")
		if err := os.WriteFile(path, rotatedPagePDF(test.degrees), 0o600); err != nil {
			t.Fatal(err)
		}
		sizes := pageSizes(path, []int64{1})
		if sizes[1] != (pageBox{width: 400, height: 600, rotation: test.want}) {
			t.Errorf("rotation %d: page %+v, want rotation %d", test.degrees, sizes[1], test.want)
		}
	}
}

// A crop of a rotated page is cut in the shown orientation and keeps its upright content.
func TestCropOfARotatedPageIsUpright(t *testing.T) {
	if command.Resolve("pdftocairo") == "" || command.Resolve("qpdf") == "" || command.Resolve("pdfinfo") == "" {
		t.Skip("pdftocairo, qpdf or pdfinfo not installed")
	}
	directory := t.TempDir()
	path := filepath.Join(directory, "page.pdf")
	if err := os.WriteFile(path, rotatedPagePDF(90), 0o600); err != nil {
		t.Fatal(err)
	}
	sizes := pageSizes(path, []int64{1})
	if sizes[1].rotation != 90 || !sizes[1].landscape() {
		t.Fatalf("page sizes %+v, want a rotated landscape page 1", sizes)
	}
	region := [4]float64{0, 0, float64(int64(100*spPerBP)) - 1, float64(int64(50*spPerBP)) - 1}
	box := shownCropBox(region, sizes[1])
	if box != [4]int64{0, 0, 50, 100} {
		t.Fatalf("shown crop box %v, want [0 0 50 100]", box)
	}
	data := crop(path, 1, "r1", box, sizes[1].landscape(), directory)
	output := filepath.Join(directory, "out.pdf")
	if err := os.WriteFile(output, data, 0o600); err != nil {
		t.Fatal(err)
	}
	info := command.Capture(command.Resolve("pdfinfo"), output)
	if !regexp.MustCompile(`Page size:\s+50 x 100 pts`).MatchString(info) ||
		!regexp.MustCompile(`Page rot:\s+0`).MatchString(info) {
		t.Fatalf("crop page size, want 50 x 100 upright: %s", info)
	}
	if tool := command.Resolve("mutool"); tool != "" {
		trace, err := exec.Command(tool, "draw", "-F", "trace", output, "1").Output()
		if err != nil {
			t.Fatal(err)
		}
		if text := string(trace); !strings.Contains(text, `lineto x="50" y="100"`) ||
			!strings.Contains(text, `lineto x="0" y="100"`) {
			t.Fatalf("crop does not hold the upright drawn rectangle:\n%s", text)
		}
	}
}

// A picture that leaves the page at its foot is cut where the page ends, and stands as much higher above its baseline.
func TestACutEndsAtThePage(t *testing.T) {
	page := pageBox{width: 362, height: 272.5}
	region := [4]float64{10 * spPerBP, -294 * spPerBP, 300 * spPerBP, 133 * spPerBP}
	if box := shownCropBox(region, page); box != [4]int64{10, 139, 290, 133} {
		t.Errorf("cut %v", box)
	}
	if lowered := float64(shownLowered(region, page)) / spPerBP; math.Abs(lowered+294.5) > 0.001 {
		t.Errorf("lowered %v", lowered)
	}
	away := [4]float64{10 * spPerBP, -294 * spPerBP, 300 * spPerBP, -20 * spPerBP}
	if box := shownCropBox(away, page); box != [4]int64{10, 292, 290, 275} {
		t.Errorf("a picture below the page: %v", box)
	}
}
