package typstinline

import (
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

func inlineImageContext(t *testing.T, spans ...*paperdoc.Span) *core.Ctx {
	t.Helper()
	ctx := core.New(core.DocFacts{}, nil)
	for _, span := range spans {
		if span.Type != "image" || span.Asset == nil {
			continue
		}
		key, err := canonjson.Marshal([]any{*span.Asset, span.Placement})
		if err != nil {
			t.Fatal(err)
		}
		ctx.Assets.Record(string(key), "figs/"+*span.Asset+".svg")
	}
	return ctx
}

// testInlineImage is a 100pt by 62pt canvas whose baseline sits 2pt above its bottom: its
// height_sp is the whole canvas (60pt above the baseline plus 2pt of depth).
func testInlineImage() *paperdoc.Span {
	asset, alt := "x", "a small mark"
	width, height, depth := int64(65536*100), int64(65536*62), int64(65536*2)
	return &paperdoc.Span{Type: "image", Asset: &asset, Alt: &alt,
		WidthSP: &width, HeightSP: &height, DepthSP: &depth}
}

// An image among words stays in their line as an inline box with its recorded size, baseline
// and alt text, instead of Typst setting the bare image as a block of its own.
func TestInlineImageBetweenWords(t *testing.T) {
	image := testInlineImage()
	ctx := inlineImageContext(t, image)
	before, after := "a ", " b"
	got := Inline(ctx, core.Env{}, []*paperdoc.Span{
		{Type: "text", Text: &before}, image, {Type: "text", Text: &after},
	}, "p", 0)
	want := `a #box(width: 99.63pt, height: 61.77pt, baseline: 1.99pt)[#image("figs/x.svg", width: 99.63pt, height: 61.77pt, alt: "a small mark")] b`
	if got != want {
		t.Errorf("inline image between words = %q, want %q", got, want)
	}
}

// Several images in a row are each an inline box, so Typst keeps them side by side.
func TestInlineImagesInARow(t *testing.T) {
	first := testInlineImage()
	secondAsset := "y"
	second := testInlineImage()
	second.Asset = &secondAsset
	ctx := inlineImageContext(t, first, second)
	got := Inline(ctx, core.Env{}, []*paperdoc.Span{first, second}, "p", 0)
	if strings.Count(got, "#box(width: 99.63pt") != 2 || strings.Contains(got, "\n") {
		t.Errorf("images in a row = %q, want two inline boxes", got)
	}
}

// An image that is its paragraph's only content stays the bare block image as before.
func TestSoleImageStaysABlock(t *testing.T) {
	image := testInlineImage()
	ctx := inlineImageContext(t, image)
	got := Inline(ctx, core.Env{}, []*paperdoc.Span{image}, "p", 0)
	want := `#image("figs/x.svg", width: 99.63pt, alt: "a small mark")`
	if got != want {
		t.Errorf("sole image = %q, want %q", got, want)
	}
	blank := " "
	got = Inline(ctx, core.Env{}, []*paperdoc.Span{{Type: "text", Text: &blank}, image}, "p", 0)
	if strings.Contains(got, "#box(") {
		t.Errorf("image with blank text around it was boxed: %q", got)
	}
}

// The long description is a block of its own after the line, whether the image is inline or
// the paragraph's sole block image.
func TestInlineImageLongDescriptionStaysABlock(t *testing.T) {
	image := testInlineImage()
	description := "A square mark with a notch."
	image.LongDescription = &description
	ctx := inlineImageContext(t, image)
	before := "see "
	got := Inline(ctx, core.Env{}, []*paperdoc.Span{
		{Type: "text", Text: &before}, image,
	}, "p", 0)
	if !strings.HasPrefix(got, "see #box(") || strings.Contains(got, "Description of the figure") {
		t.Errorf("inline image with description = %q, want boxed image only", got)
	}
	want := []string{"#block[#emph[Description of the figure:] #text(\"A square mark with a notch.\")]"}
	if all := ctx.Descriptions.All(); len(all) != 1 || all[0] != want[0] {
		t.Errorf("descriptions = %q, want %q", all, want)
	}
}

// A paragraph whose only content is one image stays the bare block image, and its long
// description is still the whole block registered after it.
func TestSoleImageWithLongDescriptionStaysABlock(t *testing.T) {
	image := testInlineImage()
	description := "A square mark with a notch."
	image.LongDescription = &description
	ctx := inlineImageContext(t, image)
	got := Inline(ctx, core.Env{}, []*paperdoc.Span{image}, "p", 0)
	want := `#image("figs/x.svg", width: 99.63pt, alt: "a small mark")`
	if got != want {
		t.Errorf("sole image with description = %q, want %q", got, want)
	}
	blocks := ctx.Descriptions.All()
	wantDescription := `#block[#emph[Description of the figure:] #text("A square mark with a notch.")]`
	if len(blocks) != 1 || blocks[0] != wantDescription {
		t.Errorf("descriptions = %q, want [%q]", blocks, wantDescription)
	}
}

// A panels construct scales an image span's recorded width but leaves its placement's
// original width_sp: the inline box's height (its whole canvas) and baseline depth scale with
// the displayed width.
func TestInlineImageScalesWithPlacementWidth(t *testing.T) {
	asset, alt := "x", "a small mark"
	displayed, original := int64(100*65536), int64(200*65536)
	height, depth := int64(80*65536), int64(8*65536)
	image := &paperdoc.Span{Type: "image", Asset: &asset, Alt: &alt,
		WidthSP: &displayed, HeightSP: &height, DepthSP: &depth,
		Placement: map[string]any{"width_sp": original}}
	ctx := inlineImageContext(t, image)
	before, after := "a ", " b"
	got := Inline(ctx, core.Env{}, []*paperdoc.Span{
		{Type: "text", Text: &before}, image, {Type: "text", Text: &after},
	}, "p", 0)
	want := `a #box(width: 99.63pt, height: 39.85pt, baseline: 3.99pt)[#image("figs/x.svg", width: 99.63pt, height: 39.85pt, alt: "a small mark")] b`
	if got != want {
		t.Errorf("placement-scaled inline image = %q, want %q", got, want)
	}
}

// A framed image is already an inline box, so the outer #box framedImage adds to bare images
// must not wrap it twice: framedImage is true only with side rules, and those keep the image
// among other spans (inlineImageSpan), so the framedImage && !inlinePicture branch cannot run.
func TestFramedImageInlineIsBoxedOnce(t *testing.T) {
	image := testInlineImage()
	thin, extent, depth := int64(65536), *image.HeightSP-*image.DepthSP, *image.DepthSP
	left := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &extent, DepthSP: &depth}
	right := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &extent, DepthSP: &depth}
	spans := []*paperdoc.Span{left, image, right}
	if !framedImage(spans, 1) || !inlineImageSpan(spans, 1) {
		t.Fatalf("framed image: framedImage %v, inlineImageSpan %v", framedImage(spans, 1), inlineImageSpan(spans, 1))
	}
	ctx := inlineImageContext(t, image)
	got := Inline(ctx, core.Env{}, spans, "p", 0)
	if !strings.Contains(got, `#box(width: 99.63pt, height: 61.77pt, baseline: 1.99pt)[#image("figs/x.svg"`) {
		t.Errorf("framed inline image = %q, want its inline image box", got)
	}
	if strings.Contains(got, "#box[#box(") {
		t.Errorf("framed inline image is boxed twice: %q", got)
	}
}

// Compiled with Typst, the inline image's box spans its whole canvas (height_sp), with its
// bottom sitting depth_sp below the text baseline and its top height_sp-depth_sp above it.
func TestInlineImageCompiledExtentAndBaseline(t *testing.T) {
	typstBin, errTypst := exec.LookPath("typst")
	mutool, errMutool := exec.LookPath("mutool")
	if errTypst != nil || errMutool != nil {
		t.Skip("typst or mutool is not installed")
	}
	image := testInlineImage()
	before, after := "L", "R"
	ctx := inlineImageContext(t, image)
	markup := Inline(ctx, core.Env{}, []*paperdoc.Span{
		{Type: "text", Text: &before}, image, {Type: "text", Text: &after},
	}, "p", 0)
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "figs"), 0o755); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="62" viewBox="0 0 100 62"><rect width="100" height="62" fill="#ff0000"/></svg>`
	if err := os.WriteFile(filepath.Join(directory, "figs", "x.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	source := "#set page(width: 160pt, height: 140pt, margin: (left: 20pt, right: 20pt, top: 20pt, bottom: 20pt))\n#set text(size: 10pt)\n" + markup + "\n"
	main := filepath.Join(directory, "main.typ")
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(directory, "main.pdf")
	if output, err := exec.Command(typstBin, "compile", "--ignore-system-fonts", main, pdf).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s\n%s", err, output, source)
	}
	if output, err := exec.Command(typstBin, "compile", "--ignore-system-fonts", "--format", "png", "--ppi", "1440", main,
		filepath.Join(directory, "page-{p}.png")).CombinedOutput(); err != nil {
		t.Fatalf("typst compile png: %v\n%s", err, output)
	}
	rendered := filepath.Join(directory, "page-1.png")
	trace, err := exec.Command(mutool, "draw", "-F", "stext", "-o", "-", pdf).Output()
	if err != nil {
		t.Fatal(err)
	}
	baseline := math.NaN()
	yPattern := regexp.MustCompile(` y="([0-9.]+)"`)
	for _, row := range strings.Split(string(trace), "\n") {
		if strings.Contains(row, "<char ") && strings.Contains(row, `c="L"`) {
			if match := yPattern.FindStringSubmatch(row); match != nil {
				baseline, _ = strconv.ParseFloat(match[1], 64)
				break
			}
		}
	}
	if math.IsNaN(baseline) {
		t.Fatalf("text baseline not read from mutool stext:\n%s", trace)
	}
	file, err := os.Open(rendered)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	picture, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	bounds := picture.Bounds()
	scale := 1440.0 / 72.0
	minY, maxY := bounds.Max.Y, -1
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := picture.At(x, y).RGBA()
			if r>>8 >= 200 && g>>8 <= 80 && b>>8 <= 80 {
				minY = min(minY, y)
				maxY = max(maxY, y)
			}
		}
	}
	if maxY < 0 {
		t.Fatal("the red image was not rendered")
	}
	top := float64(minY) / scale
	bottom := float64(maxY+1) / scale
	heightPt := geometry.SPToBP(float64(*image.HeightSP))
	depthPt := geometry.SPToBP(float64(*image.DepthSP))
	const tolerance = 0.1
	if math.Abs((bottom-baseline)-depthPt) > tolerance {
		t.Errorf("image bottom %.2fpt is %.2fpt below baseline %.2fpt, want %.2fpt",
			bottom, bottom-baseline, baseline, depthPt)
	}
	if math.Abs((baseline-top)-(heightPt-depthPt)) > tolerance {
		t.Errorf("image top %.2fpt is %.2fpt above baseline %.2fpt, want %.2fpt",
			top, baseline-top, baseline, heightPt-depthPt)
	}
}
