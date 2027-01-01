package html

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

func makeBoxPNG(t *testing.T, w, h int, transparent bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	if transparent {
		bg = color.NRGBA{}
	}
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, bg)
		}
	}
	// Draw four 1-pixel black boxes matching Fig. 3 of papers3/0812.
	black := color.NRGBA{A: 255}
	for _, x0 := range []int{60, 225, 390, 555} {
		x1, y0, y1 := x0+104, 35, 93
		for x := x0; x <= x1 && x < w; x++ {
			if y0 < h {
				img.SetNRGBA(x, y0, black)
			}
			if y1 < h {
				img.SetNRGBA(x, y1, black)
			}
		}
		for y := y0; y <= y1 && y < h; y++ {
			if x0 < w {
				img.SetNRGBA(x0, y, black)
			}
			if x1 < w {
				img.SetNRGBA(x1, y, black)
			}
		}
	}
	// Add a small noise-free gray fill in one box so original PNG is representative (> 1 KB).
	gray := color.NRGBA{R: 170, G: 170, B: 170, A: 255}
	for y := 36; y < 93 && y < h; y++ {
		for x := 391; x < 494 && x < w; x++ {
			if (x+y)%3 == 0 {
				img.SetNRGBA(x, y, gray)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pngWrappedSVG(pngBytes []byte, w, h int, shownWpt, shownHpt float64, extra, transform string) []byte {
	sx, sy := shownWpt/float64(w), shownHpt/float64(h)
	if transform == "" {
		transform = fmt.Sprintf("matrix(%.12g 0 0 %.12g 0 0)", sx, sy)
	}
	return fmt.Appendf(nil,
		`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%.6fpt" height="%.6fpt" viewBox="0 0 %.6f %.6f">`+
			`<g transform="%s"><image width="%d" height="%d" preserveAspectRatio="none" xlink:href="data:image/png;base64,%s"/></g>%s</svg>`,
		shownWpt, shownHpt, shownWpt, shownHpt, transform, w, h, base64.StdEncoding.EncodeToString(pngBytes), extra)
}

func bitmapFigure(source string, originalBytes []byte, origMIME string, shownBytes []byte, shownMIME string, widthSP, heightSP int64) figurePair {
	original := mediamodel.Encoded(originalBytes, origMIME)
	shown := mediamodel.Encoded(shownBytes, shownMIME)
	asset := map[string]any{
		"schema_version": mediamodel.MediaVersion,
		"sha256":         original["sha256"],
		"representations": map[string]any{
			"original": original,
			"html":     shown,
			"markdown": shown,
			"typst":    shown,
		},
	}
	span := map[string]any{
		"type":      "image",
		"asset":     asset["sha256"],
		"width_sp":  widthSP,
		"height_sp": heightSP,
		"source":    source,
	}
	return figurePair{asset: asset, span: span}
}

func TestSmallRasterCreates1xCopyAndSrcsetForWrappedPNG(t *testing.T) {
	for _, tc := range []struct {
		name        string
		transparent bool
	}{
		{"opaque", false},
		{"transparent", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := makeBoxPNG(t, 842, 179, tc.transparent)
			svg := pngWrappedSVG(raw, 842, 179, 226.771646, 48.207725, "", "")
			doc := figurePaper(bitmapFigure("figs/box.png", raw, "image/png", svg, "image/svg+xml", 14_917_438, 3_171_189))

			got := imageHTML(doc)
			if !strings.Contains(got, `src="figs/box.svg" srcset="figs/box-1x.png 1x, figs/box.svg 1.5x"`) {
				t.Fatalf("missing expected srcset in %s", got)
			}

			dir := t.TempDir()
			WriteImageFiles("../../..", doc, dir)
			reducedPath := filepath.Join(dir, "figs/box-1x.png")
			reducedBytes, err := os.ReadFile(reducedPath)
			if err != nil {
				t.Fatalf("expected 1x copy %s: %v", reducedPath, err)
			}
			if len(reducedBytes) > len(raw) {
				t.Fatalf("1x copy (%d B) larger than original (%d B)", len(reducedBytes), len(raw))
			}
			img, err := png.Decode(bytes.NewReader(reducedBytes))
			if err != nil {
				t.Fatalf("decode 1x PNG: %v", err)
			}
			if b := img.Bounds(); b.Dx() != 302 || b.Dy() != 64 {
				t.Fatalf("1x dimensions = %dx%d, want 302x64", b.Dx(), b.Dy())
			}
			// Verify the bottom edge of box A (around y=33, x=35) remains visibly dark over white.
			minOverWhite := 255.0
			for y := 30; y <= 36; y++ {
				c := color.NRGBAModel.Convert(img.At(35, y)).(color.NRGBA)
				a := float64(c.A) / 255.0
				overWhite := float64(c.R)*a + 255.0*(1.0-a)
				if overWhite < minOverWhite {
					minOverWhite = overWhite
				}
			}
			if minOverWhite > 185 {
				t.Errorf("bottom 1px box edge too faint (luminance %.1f over white)", minOverWhite)
			}
			if tc.transparent {
				corner := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
				if corner.A != 0 {
					t.Errorf("transparent background corner alpha = %d, want 0", corner.A)
				}
			}
		})
	}
}

func TestSmallRasterHandlesDirectPNGAndMultiSizeCollisions(t *testing.T) {
	raw := makeBoxPNG(t, 842, 179, false)
	first := bitmapFigure("figs/diagram.png", raw, "image/png", raw, "image/png", 14_917_438, 3_171_189)
	second := bitmapFigure("figs/diagram.png", raw, "image/png", raw, "image/png", 7_458_719, 1_585_595)
	doc := figurePaper(first, second)

	displayed, _ := figures.Plan("../../..", doc)
	p := testPaper(doc, nil)
	p.figures = displayed
	page := p.imageSpan(p.doc.Nodes["n-0"].Content[0]) + "\n" + p.imageSpan(p.doc.Nodes["n-1"].Content[0])
	if !strings.Contains(page, `src="figs/diagram.png" srcset="figs/diagram-1x.png 1x, figs/diagram.png 1.5x"`) {
		t.Errorf("first size missing srcset: %s", page)
	}
	if !strings.Contains(page, `src="figs/diagram.png" srcset="figs/diagram-1x-2.png 1x, figs/diagram.png 1.5x"`) {
		t.Errorf("second size missing collision-free srcset: %s", page)
	}
	dir := t.TempDir()
	WriteImageFiles("../../..", doc, dir)
	for _, want := range []struct {
		file string
		w, h int
	}{{"figs/diagram-1x.png", 302, 64}, {"figs/diagram-1x-2.png", 151, 32}} {
		data, err := os.ReadFile(filepath.Join(dir, want.file))
		if err != nil {
			t.Fatalf("missing %s: %v", want.file, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != want.w || cfg.Height != want.h {
			t.Errorf("%s dims = %dx%d (err %v), want %dx%d", want.file, cfg.Width, cfg.Height, err, want.w, want.h)
		}
	}
}

func TestSmallRasterSkipsIneligiblePictures(t *testing.T) {
	raw := makeBoxPNG(t, 842, 179, false)
	small := makeBoxPNG(t, 12, 12, false) // 144 < 200 pixels
	fakeJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0, 0xff, 0xd9}
	jpegSVG := fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="226pt" height="48pt" viewBox="0 0 226 48"><g transform="matrix(0.27 0 0 0.27 0 0)"><image width="842" height="179" preserveAspectRatio="none" xlink:href="data:image/jpeg;base64,%s"/></g></svg>`, base64.StdEncoding.EncodeToString(fakeJPEG))

	cases := []struct {
		name string
		pair figurePair
	}{
		{"jpeg direct", bitmapFigure("figs/photo.jpg", fakeJPEG, "image/jpeg", fakeJPEG, "image/jpeg", 14_917_438, 3_171_189)},
		{"jpeg in svg", bitmapFigure("figs/photo.jpg", fakeJPEG, "image/jpeg", jpegSVG, "image/svg+xml", 14_917_438, 3_171_189)},
		{"vector svg", figure("figs/plot.pdf", "10")},
		{"mixed png and vector", bitmapFigure("figs/mix.png", raw, "image/png", pngWrappedSVG(raw, 842, 179, 226.77, 48.21, `<rect width="10" height="10"/>`, ""), "image/svg+xml", 14_917_438, 3_171_189)},
		{"rotated png svg", bitmapFigure("figs/rot.png", raw, "image/png", pngWrappedSVG(raw, 842, 179, 226.77, 48.21, "", "matrix(0 0.27 -0.27 0 48 0)"), "image/svg+xml", 14_917_438, 3_171_189)},
		{"shown above two thirds", bitmapFigure("figs/large.png", raw, "image/png", pngWrappedSVG(raw, 842, 179, 525, 112, "", ""), "image/svg+xml", 34_537_000, 7_367_000)},
		{"under 200 pixels", bitmapFigure("figs/tiny.png", small, "image/png", small, "image/png", 295_936, 295_936)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := figurePaper(tc.pair)
			if got := imageHTML(doc); strings.Contains(got, "srcset=") {
				t.Errorf("unexpected srcset for %s: %s", tc.name, got)
			}
			dir := t.TempDir()
			WriteImageFiles("../../..", doc, dir)
			entries, _ := os.ReadDir(filepath.Join(dir, "figs"))
			for _, e := range entries {
				if strings.Contains(e.Name(), "-1x") {
					t.Errorf("unexpected 1x file %s for %s", e.Name(), tc.name)
				}
			}
		})
	}
}

func TestReduceSmallPNGRejectsOver20MillionPixels(t *testing.T) {
	// Valid PNG header claiming 5000x5000 = 25,000,000 pixels; rejected at DecodeConfig before decoding.
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], 5000)
	binary.BigEndian.PutUint32(ihdr[4:8], 5000)
	ihdr[8], ihdr[9] = 8, 2
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(ihdr)))
	buf.WriteString("IHDR")
	buf.Write(ihdr)
	_ = binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr...)))
	if out, ok := reduceSmallPNG(buf.Bytes(), 500, 500); ok || out != nil {
		t.Fatalf("expected >20M pixel PNG to be skipped")
	}
}
