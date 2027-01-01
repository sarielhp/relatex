package assets

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A picture in printing colours (CMYK) in a PDF figure is a JPEG in mutool's SVG whose samples are the amounts of ink, with the Adobe mark
// that tells a browser the opposite: a blue icon on white was a black square (papers5/1513). The SVG gets the picture in the colours of
// the screen.

var jpegURI = regexp.MustCompile(`data:image/jpeg;base64,([A-Za-z0-9+/=\s]+)`)

// screenQuality is the JPEG quality of a converted picture.
const screenQuality = 95

// screenColours converts the pictures in printing colours of an SVG that mutool drew.
func screenColours(svg []byte) []byte {
	return jpegURI.ReplaceAllFunc(svg, func(uri []byte) []byte {
		encoded := strings.Join(strings.Fields(string(jpegURI.FindSubmatch(uri)[1])), "")
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return uri
		}
		if configuration, failed := jpeg.DecodeConfig(bytes.NewReader(data)); failed != nil || configuration.ColorModel != color.CMYKModel {
			return uri
		}
		picture, err := jpeg.Decode(bytes.NewReader(data))
		inks, ok := picture.(*image.CMYK)
		if err != nil || !ok {
			return uri
		}
		var out bytes.Buffer
		if err := jpeg.Encode(&out, onScreen(inks), &jpeg.Options{Quality: screenQuality}); err != nil {
			return uri
		}
		return []byte("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Bytes()))
	})
}

// onScreen is a picture of inks in the colours of the screen. Go's decoder reads the samples as the Adobe mark says, inverted.
func onScreen(inks *image.CMYK) *image.RGBA {
	screen := image.NewRGBA(inks.Rect)
	for y := inks.Rect.Min.Y; y < inks.Rect.Max.Y; y++ {
		for x := inks.Rect.Min.X; x < inks.Rect.Max.X; x++ {
			ink := inks.CMYKAt(x, y)
			screen.SetRGBA(x, y, printed([4]float64{full(255 - ink.C), full(255 - ink.M), full(255 - ink.Y), full(255 - ink.K)}))
		}
	}
	return screen
}

func full(sample uint8) float64 { return float64(sample) / math.MaxUint8 }

// overprints are the colours on paper of the sixteen combinations of full inks, cyan the highest bit and black the lowest; between them the
// colour is that of the areas each combination covers (Neugebauer). Poppler and Adobe's readers use these values.
var overprints = [16][3]float64{
	{1, 1, 1}, {.1373, .1216, .1255}, {1, .9490, 0}, {.1098, .1020, 0}, {.9255, 0, .5490}, {.1412, 0, 0}, {.9294, .1098, .1412}, {.1333, 0, 0},
	{0, .6784, .9373}, {0, .0588, .1412}, {0, .6510, .3137}, {0, .0745, 0}, {.1804, .1922, .5725}, {0, 0, .0078}, {.2118, .2119, .2235}, {0, 0, 0},
}

func printed(ink [4]float64) color.RGBA {
	var sum [3]float64
	for combination, colour := range overprints {
		area := 1.0
		for index, amount := range ink {
			if combination&(8>>index) == 0 {
				amount = 1 - amount
			}
			area *= amount
		}
		for channel := range sum {
			sum[channel] += float64(area * colour[channel])
		}
	}
	level := func(value float64) uint8 { return uint8(math.Round(min(max(value, 0), 1) * math.MaxUint8)) }
	return color.RGBA{R: level(sum[0]), G: level(sum[1]), B: level(sum[2]), A: math.MaxUint8}
}

var (
	paintedColour = regexp.MustCompile(`colorspace="(?:DeviceCMYK|DeviceRGB)" color="([0-9.e-]+) ([0-9.e-]+) ([0-9.e-]+)(?: ([0-9.e-]+))?"`)
	svgColour     = regexp.MustCompile(`(fill|stroke|stop-color)="#([0-9a-f]{6})"`)
)

// inkColours gives the lines and areas of an SVG set in printing colours those they have on paper: mutool, built without colour profiles,
// takes the inks for the complements of the screen's lights, and a blue of 90% cyan and 77% magenta is far too bright. A colour the
// figure has in the screen's own numbers too stays, and so do black, white and the greys.
func inkColours(svg []byte, trace func() []byte) []byte {
	if !slices.ContainsFunc(svgColour.FindAllSubmatch(svg, -1), func(found [][]byte) bool { return !grey(string(found[2])) }) {
		return svg
	}
	record := trace()
	paper := map[string][]string{} // by the colour in the SVG, those on paper in the order the page paints them
	for _, found := range paintedColour.FindAllSubmatch(record, -1) {
		light := amounts(slices.DeleteFunc(slices.Clone(found[1:]), func(amount []byte) bool { return len(amount) == 0 }))
		if len(light) == 3 {
			own := hexColour(light[0], light[1], light[2])
			paper[own] = append(paper[own], own)
			continue
		}
		ink := [4]float64(light)
		screen := printed(ink)
		complement := func(index int) float64 { return 1 - min(1, ink[index]+ink[3]) }
		own := hexColour(complement(0), complement(1), complement(2))
		paper[own] = append(paper[own], fmt.Sprintf("%02x%02x%02x", screen.R, screen.G, screen.B))
	}
	uses := map[string]int{}
	for _, found := range svgColour.FindAllSubmatch(svg, -1) {
		uses[string(found[2])]++
	}
	painted := map[string]int{}
	return svgColour.ReplaceAllFunc(svg, func(attribute []byte) []byte {
		found := svgColour.FindSubmatch(attribute)
		own := string(found[2])
		at := painted[own]
		painted[own]++
		if grey(own) || len(paper[own]) == 0 {
			return attribute
		}
		return []byte(string(found[1]) + `="#` + onPaper(own, paper[own], at, uses[own]) + `"`)
	})
}

// onPaper is the colour of one use of a colour of the SVG. Two printing colours may have one colour there (0 1 .4 .6 and 0 .4 1 .6): when the
// SVG uses it as often as the page paints it, each use has its own; otherwise one that the figure has in the screen's numbers too stays.
func onPaper(own string, colours []string, at, uses int) string {
	switch {
	case uses == len(colours):
		return colours[at]
	case slices.Contains(colours, own):
		return own
	}
	return colours[len(colours)-1]
}

func amounts(texts [][]byte) []float64 {
	numbers := make([]float64, len(texts))
	for index, text := range texts {
		numbers[index], _ = strconv.ParseFloat(string(text), 64)
	}
	return numbers
}

func hexColour(red, green, blue float64) string {
	// mutool reckons in single precision: half a step (90% cyan, 25.5) is rounded up there.
	level := func(light float64) int { return int(float32(float32(light)*math.MaxUint8) + 0.5) }
	return fmt.Sprintf("%02x%02x%02x", level(red), level(green), level(blue))
}

func grey(colour string) bool { return colour[:2] == colour[2:4] && colour[2:4] == colour[4:] }
