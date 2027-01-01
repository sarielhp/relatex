package pdftag

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func streamObject(dict, data string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(data), data)
}

func grayImage(pixel string) string {
	return streamObject("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", pixel)
}

func heldAsset(mime string, width, height float64, data []byte) mediaAsset {
	var asset mediaAsset
	asset.Metadata.Width, asset.Metadata.Height = width, height
	asset.Representations.Original.MIME = mime
	asset.Representations.Original.Data = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	return asset
}

func encodedPNG(t *testing.T, picture image.Image) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

// twoPixels are a PNG of two pixels, the second of them this colour.
func twoPixels(t *testing.T, second color.NRGBA) []byte {
	t.Helper()
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 9, G: 8, B: 7, A: 255})
	picture.SetNRGBA(1, 0, second)
	return encodedPNG(t, picture)
}

// Each object is recognised as the picture it was made from: pages of one PDF that differ only in the image
// they draw, one of them of several streams, rasters of one size stored in other ways, a photograph saved
// in a box. A picture of no source, and one of a source that cannot be read, is none.
func TestObjectsAreKnownByTheirContent(t *testing.T) {
	qpdf, err := exec.LookPath("qpdf")
	if err != nil {
		t.Skip("qpdf not installed")
	}
	page := func(contents, image string) string {
		return "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 9 9] /Contents " + contents + " /Resources << /XObject << /Im0 " + image + " >> >> >>"
	}
	source := handPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
		page("6 0 R", "9 0 R"), page("[7 0 R 8 0 R]", "10 0 R"), page("11 0 R", "9 0 R"),
		streamObject("", "q 9 0 0 9 0 0 cm /Im0 Do Q"), streamObject("", "q 9 0 0 9 0 0 cm"), streamObject("", "/Im0 Do Q"),
		grayImage("\x01"), grayImage("\x02"), streamObject("", "0 0 5 5 re f"),
	})
	form := func(content, resources string) string {
		return streamObject("/Type /XObject /Subtype /Form /BBox [0 0 9 9] /Resources << /XObject << "+resources+" >> >>", content)
	}
	raster := func(space, data string) string {
		return streamObject("/Type /XObject /Subtype /Image /Width 2 /Height 1 /BitsPerComponent 8 /ColorSpace "+space, data)
	}
	photograph := func(data string) string {
		return streamObject("/Type /XObject /Subtype /Image /Width 40 /Height 50 /BitsPerComponent 8 /ColorSpace /DeviceRGB /Filter /DCTDecode", data)
	}
	paper := handPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [] /Count 0 >>",
		grayImage("\x02"), grayImage("\x01"),
		form("q 9 0 0 9 0 0 cm /Im0 Do Q", "/Im0 3 0 R"), form("q 9 0 0 9 0 0 cm /Im0 Do Q", "/Im0 4 0 R"),
		form("0 0 5 5 re f", "/Im0 4 0 R"), form("0 0 5 6 re f", "/Im0 4 0 R"),
		raster("/DeviceRGB", "\x09\x08\x07\x01\x02\x03"), raster("[/Indexed /DeviceRGB 1 11 0 R]", "\x01\x00"),
		streamObject("", "\x04\x05\x06\x09\x08\x07"),
		photograph("one"), photograph("two"), form("q 1 0 0 1 0 0 cm /Box Do Q", "/Box 13 0 R"),
		form("q 1 0 0 1 0 0 cm /Box Do Q 0 0 5 5 re f", "/Box 13 0 R"),
	})
	directory := t.TempDir()
	path := filepath.Join(directory, "paper.pdf")
	if err = os.WriteFile(path, []byte(paper), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := readPDF(qpdf, path)
	if err != nil {
		t.Fatal(err)
	}
	one, two := hexDigest([]byte("one")), hexDigest([]byte("two"))
	assets := map[string]mediaAsset{
		"pages": heldAsset("application/pdf", 0, 0, []byte(source)), "broken": heldAsset("application/pdf", 0, 0, []byte("no PDF")),
		"red":   heldAsset("image/png", 2, 1, twoPixels(t, color.NRGBA{R: 1, G: 2, B: 3, A: 255})),
		"clear": heldAsset("image/png", 2, 1, twoPixels(t, color.NRGBA{R: 4, G: 5, B: 6, A: 7})),
		one:     heldAsset("image/jpeg", 40, 50, []byte("one")), two: heldAsset("image/jpeg", 40, 50, []byte("two")),
	}
	first, second, third := pictureSource{"pages", 1}, pictureSource{"pages", 2}, pictureSource{"pages", 3}
	wanted := []pictureSource{first, {}, {"broken", 1}, second, third, first, {"red", 1}, {"clear", 1}, {one, 1}, {two, 1}}
	want := map[string]pictureSource{"5 0 R": second, "6 0 R": first, "7 0 R": third, "9 0 R": {"red", 1}, "10 0 R": {"clear", 1},
		"12 0 R": {one, 1}, "13 0 R": {two, 1}, "14 0 R": {two, 1}}
	shown := &prepared{}
	for number := 5; number <= 15; number++ {
		if number != 11 {
			shown.items = append(shown.items, item{kind: kindObject, xobject: "Form", ref: fmt.Sprintf("%d 0 R", number)})
		}
	}
	keys := newPictureKeys(file, assets, wanted, filepath.Join(directory, "tagged.pdf"))
	got := keys.objects([]*prepared{shown})
	for ref, picture := range want {
		if key := keys.sources[picture]; key == "" || got[ref] != key {
			t.Errorf("object %s has key %q, want %q of %v", ref, got[ref], key, picture)
		}
	}
	if len(got) != len(want) || keys.sources[pictureSource{"broken", 1}] != "" || keys.sources[pictureSource{}] != "" {
		t.Errorf("a picture without a source has a key: %v, %v", slices.Collect(maps.Keys(got)), keys.sources)
	}
	if left, _ := filepath.Glob(filepath.Join(directory, "sources-*")); len(left) != 0 {
		t.Errorf("scratch files left: %v", left)
	}
}

// The pixels of a PNG and of an image object agree whatever the depth and kind of their samples.
func TestPixelDigestsDoNotDependOnTheStorage(t *testing.T) {
	bounds := image.Rect(0, 0, 3, 1)
	gray, deep := image.NewGray(bounds), image.NewGray16(bounds)
	palette := image.NewPaletted(bounds, color.Palette{color.Gray{Y: 0}, color.Gray{Y: 255}})
	for x, on := range []bool{true, false, true} {
		if on {
			gray.SetGray(x, 0, color.Gray{Y: 255})
			deep.SetGray16(x, 0, color.Gray16{Y: 0xffff})
			palette.SetColorIndex(x, 0, 1)
		}
	}
	want := pngPixels(encodedPNG(t, gray))
	if want == "" || pngPixels(encodedPNG(t, deep)) != want || pngPixels(encodedPNG(t, palette)) != want {
		t.Error("PNG files of the same pixels have different digests")
	}
	size := raster{width: 3, height: 1, components: 1, bits: 8}
	for _, stored := range []struct {
		bits          int
		palette, data string
		components    int
	}{{1, "", "\xa0", 1}, {2, "", "\xcc", 1}, {4, "", "\xf0\xf0", 1}, {8, "", "\xff\x00\xff", 1}, {16, "", "\xff\xff\x00\x00\xff\xff", 1},
		{8, "", "\xff\xff\xff\x00\x00\x00\xff\xff\xff", 3}, {1, "\xff\x00", "\x40", 1}} {
		r := size
		r.bits, r.components = stored.bits, stored.components
		if stored.palette != "" {
			r.palette, r.entry = []byte(stored.palette), 1
		}
		if r.digest([]byte(stored.data)) != want {
			t.Errorf("%d bits, %d components, palette %q: another digest", stored.bits, stored.components, stored.palette)
		}
	}
	if size.digest([]byte("\xff")) == want || pngPixels([]byte("no PNG")) != "" {
		t.Error("a digest for data that cannot be read")
	}
}
