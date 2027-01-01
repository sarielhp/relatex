package html

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

const (
	smallRasterMinPixels = 200
	smallRasterMaxPixels = 20_000_000
	defaultRootPixels    = 16.0
)

type smallRasterKey struct {
	src           string
	width, height int
}

type smallRaster struct {
	path string
	data []byte
}

type smallRasterPlan struct {
	items map[smallRasterKey]smallRaster
	order []smallRasterKey
}

func (p *Paper) smallRasterPath(src string, width, height int) string {
	if p.smallRasters == nil {
		p.smallRasters = planSmallRasters(p.root, p.rawDoc())
	}
	return p.smallRasters.items[smallRasterKey{src: src, width: width, height: height}].path
}

func planSmallRasters(root string, document map[string]any) *smallRasterPlan {
	plan := &smallRasterPlan{items: map[smallRasterKey]smallRaster{}}
	if !hasAssetItems(document) {
		return plan
	}
	displayed, originals := figures.Plan(root, document)
	taken := map[string]bool{}
	for _, group := range []map[string]string{displayed, originals} {
		for _, rel := range group {
			taken[strings.ToLower(rel)] = true
		}
	}
	seen := map[smallRasterKey]bool{}
	base := stylemodel.BaseSize(document)
	walkImageSpans(root, document, func(span map[string]any, inCell bool) {
		addSmallRaster(plan, document, displayed, taken, seen, base, span, inCell)
	})
	return plan
}

func hasAssetItems(document map[string]any) bool {
	if document == nil {
		return false
	}
	assets, _ := document["assets"].(map[string]any)
	items, _ := assets["items"].(map[string]any)
	nodes, _ := document["nodes"].(map[string]any)
	order, _ := document["block_order"].([]any)
	if len(items) == 0 || len(nodes) == 0 || len(order) == 0 {
		return false
	}
	for _, id := range order {
		if _, ok := nodes[toS(id)].(map[string]any); !ok {
			return false
		}
	}
	return true
}

func walkImageSpans(root string, document map[string]any, visit func(map[string]any, bool)) {
	nodes, _ := document["nodes"].(map[string]any)
	order, _ := document["block_order"].([]any)
	emit := func(span map[string]any, inCell bool) {
		if span["type"] == "image" {
			visit(span, inCell)
		} else if mark, ok := span["image"].(map[string]any); ok && span["type"] == "symbol" {
			visit(mark, inCell)
		}
	}
	for _, id := range order {
		node, _ := nodes[toS(id)].(map[string]any)
		content, _ := node["content"].([]any)
		for _, raw := range content {
			span, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if span["type"] == "table_grid" {
				for _, inner := range inline.Flat(root, []any{span}, true) {
					emit(inner, true)
				}
				continue
			}
			emit(span, false)
		}
	}
}

func addSmallRaster(plan *smallRasterPlan, document map[string]any, displayed map[string]string, taken map[string]bool,
	seen map[smallRasterKey]bool, base int64, span map[string]any, inCell bool) {
	if _, isInline := htmlkit.InlinePicture(document, span); isInline {
		return
	}
	digest, _ := figures.Identity(document, span)
	src := displayed[digest]
	dstW, dstH := shownPixels(span["width_sp"], span["height_sp"], inCell, base)
	key := smallRasterKey{src: src, width: dstW, height: dstH}
	if src == "" || seen[key] {
		return
	}
	seen[key] = true
	data, mime := figures.Displayed(document, span)
	pngBytes, ok := singlePNG(data, mime)
	if !ok {
		return
	}
	reduced, ok := reduceSmallPNG(pngBytes, dstW, dstH)
	if !ok {
		return
	}
	name := claimSmallRasterName(taken, src)
	plan.items[key] = smallRaster{path: name, data: reduced}
	plan.order = append(plan.order, key)
}

func shownPixels(widthVal, heightVal any, inCell bool, base int64) (int, int) {
	if widthVal == nil || heightVal == nil {
		return 0, 0
	}
	if inCell {
		s := htmlkit.NewTableScale(base)
		return int(math.Round(defaultRootPixels * s.Coordinate(widthVal))),
			int(math.Round(defaultRootPixels * s.Coordinate(heightVal)))
	}
	return int(math.Round(htmlkit.LinePixels(widthVal))), int(math.Round(htmlkit.LinePixels(heightVal)))
}

func claimSmallRasterName(taken map[string]bool, src string) string {
	stem := strings.TrimSuffix(src, path.Ext(src))
	candidate := stem + "-1x.png"
	for suffix := 2; taken[strings.ToLower(candidate)]; suffix++ {
		candidate = stem + "-1x-" + itoa(suffix) + ".png"
	}
	taken[strings.ToLower(candidate)] = true
	return candidate
}

// wrappedPNG is the SVG relatex writes for a placed bitmap (assets/derivatives.go): one picture, scaled and moved into the drawing's box.
var wrappedPNG = regexp.MustCompile(`\A<svg [^>]*viewBox="0 0 ([\d.]+) ([\d.]+)"><g transform="matrix\(([\d.]+) 0 0 ([\d.]+) (-?[\d.]+) (-?[\d.]+)\)">` +
	`<image width="([\d.]+)" height="([\d.]+)" preserveAspectRatio="none" xlink:href="data:image/png;base64,([^"]+)"/></g></svg>\s*\z`)

// placementSlack is how far a bitmap may stand off the box of its drawing, in points: it fills the box.
const placementSlack = 0.5

// singlePNG is the bitmap a picture shows whole and upright.
func singlePNG(data []byte, mime string) ([]byte, bool) {
	if mime == "image/png" {
		return data, true
	}
	parts := wrappedPNG.FindSubmatch(data)
	if mime != "image/svg+xml" || parts == nil {
		return nil, false
	}
	var at [8]float64
	for index := range at {
		at[index], _ = strconv.ParseFloat(string(parts[index+1]), 64)
	}
	if math.Abs(float64(at[2]*at[6])-at[0]) > placementSlack || math.Abs(float64(at[3]*at[7])-at[1]) > placementSlack ||
		math.Abs(at[4]) > placementSlack || math.Abs(at[5]) > placementSlack {
		return nil, false
	}
	bitmap, err := base64.StdEncoding.DecodeString(string(parts[9]))
	return bitmap, err == nil
}

func reduceSmallPNG(srcBytes []byte, dstW, dstH int) ([]byte, bool) {
	cfg, err := png.DecodeConfig(bytes.NewReader(srcBytes))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, false
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if pixels < smallRasterMinPixels || pixels > smallRasterMaxPixels ||
		dstW < 1 || dstH < 1 || dstW > cfg.Width || dstH > cfg.Height ||
		(dstW*3 >= cfg.Width*2 && dstH*3 >= cfg.Height*2) {
		return nil, false
	}
	img, err := png.Decode(bytes.NewReader(srcBytes))
	if err != nil {
		return nil, false
	}
	encoded := encodeCompactPNG(areaDownscale(img, dstW, dstH))
	return encoded, len(encoded) > 0 && len(encoded) <= len(srcBytes)
}

func toNRGBA(src image.Image) *image.NRGBA {
	if rgba, ok := src.(*image.NRGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			out.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

// areaDownscale reduces src to dstW x dstH using premultiplied area averaging in sRGB, which keeps
// 1-pixel black lines on white or transparent backgrounds darker and more legible than linear light.
func areaDownscale(src image.Image, dstW, dstH int) *image.NRGBA {
	rgba := toNRGBA(src)
	srcW, srcH := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	sx, sy := float64(srcW)/float64(dstW), float64(srcH)/float64(dstH)
	for dy := range dstH {
		y0, y1 := float64(dy)*sy, float64(dy+1)*sy
		for dx := range dstW {
			dst.SetNRGBA(dx, dy, sampleArea(rgba, srcW, srcH, float64(dx)*sx, y0, float64(dx+1)*sx, y1))
		}
	}
	return dst
}

func sampleArea(src *image.NRGBA, srcW, srcH int, x0, y0, x1, y1 float64) color.NRGBA {
	iy0, iy1 := int(y0), min(int(math.Ceil(y1)), srcH)
	ix0, ix1 := int(x0), min(int(math.Ceil(x1)), srcW)
	var rSum, gSum, bSum, aSum, wSum float64
	for y := iy0; y < iy1; y++ {
		wy := min(float64(y+1), y1) - max(float64(y), y0)
		row := y * src.Stride
		for x := ix0; x < ix1; x++ {
			w := float64((min(float64(x+1), x1) - max(float64(x), x0)) * wy)
			off := row + x*4
			aw := float64(float64(src.Pix[off+3]) * w)
			rSum += float64(float64(src.Pix[off]) * aw)
			gSum += float64(float64(src.Pix[off+1]) * aw)
			bSum += float64(float64(src.Pix[off+2]) * aw)
			aSum += aw
			wSum += w
		}
	}
	if aSum <= 0 || wSum <= 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{R: clampByte(rSum / aSum), G: clampByte(gSum / aSum), B: clampByte(bSum / aSum), A: clampByte(aSum / wSum)}
}

func clampByte(v float64) uint8 { return uint8(math.Round(max(0, min(255, v)))) }

func encodeCompactPNG(img *image.NRGBA) []byte {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, compactImage(img)); err != nil {
		return nil
	}
	return buf.Bytes()
}

func compactImage(img *image.NRGBA) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	canPalette := true
	palette := make([]color.Color, 0, 256)
	index := make(map[color.NRGBA]uint8, 256)
	for y := range h {
		for x := range w {
			c := img.NRGBAAt(x, y)
			if canPalette {
				canPalette = addPaletteColor(c, &palette, index)
			}
		}
	}
	if canPalette && len(palette) > 0 {
		out := image.NewPaletted(b, palette)
		for y := range h {
			for x := range w {
				out.SetColorIndex(x, y, index[img.NRGBAAt(x, y)])
			}
		}
		return out
	}
	return img
}

func addPaletteColor(c color.NRGBA, palette *[]color.Color, index map[color.NRGBA]uint8) bool {
	if _, ok := index[c]; ok {
		return true
	}
	if len(*palette) >= 256 {
		return false
	}
	index[c] = uint8(len(*palette))
	*palette = append(*palette, c)
	return true
}
