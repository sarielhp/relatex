package pdfpaint

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sarielhp/relatex/internal/geometry"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// FigureBoxes are placed non-raster graphic boxes in page-bottom coordinates.
type FigureBoxes map[int64][][4]float64

// readFigureBoxes: the placed graphics TeX recorded in the glyph map the acceptance reads, the
// external pass that probe.json names (PDFTextPaint.figure_boxes_from_pdf), two directories above
// the PDF. Never a pass file that merely lies beside the PDF: a control PDF's higher-numbered pass
// is another build. No probe, no pass or no such map gives no figure evidence.
func readFigureBoxes(pdf string) FigureBoxes {
	probe := filepath.Dir(filepath.Dir(filepath.Dir(pdf)))
	data, err := os.ReadFile(filepath.Join(probe, "probe.json"))
	if err != nil {
		return nil
	}
	var report struct {
		Results struct {
			External struct {
				Passes *int64 `json:"passes"`
			} `json:"external"`
		} `json:"results"`
	}
	if json.Unmarshal(data, &report) != nil || report.Results.External.Passes == nil {
		return nil
	}
	return decodeFigureBoxes(filepath.Join(probe, "external", "output", fmt.Sprintf("pass-%d.jsonl.glyphs.jsonl", *report.Results.External.Passes)))
}

// decodeFigureBoxes reads NativeFigures.boxes: each page's included PDFs (images less the rasters).
func decodeFigureBoxes(path string) FigureBoxes {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	boxes := FigureBoxes{}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	for {
		var page struct {
			Page    int64       `json:"page"`
			Height  float64     `json:"height"`
			Images  [][]float64 `json:"images"`
			Rasters [][]float64 `json:"rasters"`
		}
		if err := decoder.Decode(&page); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil
		}
		height := page.Height / 65781.76
		for _, image := range page.Images {
			if len(image) != 4 || slices.ContainsFunc(page.Rasters, func(r []float64) bool { return slices.Equal(r, image) }) {
				continue
			}
			x0, top := image[0]/65781.76, image[1]/65781.76
			x1, bottom := image[2]/65781.76, image[3]/65781.76
			boxes[page.Page] = append(boxes[page.Page], [4]float64{x0, height - bottom, x1, height - top})
		}
	}
	return boxes
}

// unsupportedGroupText admits only the two exact, figure-local Normal group alphas found in
// papers4/0958. The text is excluded from the page reading as graphic paint; document text
// through a translucent or out-of-profile group remains unsupported.
func unsupportedGroupText(open []*node, figureBoxes FigureBoxes) bool {
	var figureIndexes []int
	computed := false
	for index, row := range open {
		if row.Name != "group" {
			continue
		}
		if alphaValue(row.Attrs) < 1 || !mediaProfile(row.Attrs) {
			if !figureTranslucentProfile(row.Attrs) {
				return true
			}
			if !computed {
				figureIndexes = placedFigureGroupIndexes(open, figureBoxes)
				computed = true
			}
			inside := slices.ContainsFunc(figureIndexes, func(figureIndex int) bool { return figureIndex <= index })
			if !inside {
				return true
			}
		}
	}
	return false
}

// placedFigureRun is PDFTextPaint.placed_figure_run?: a group whose box is a graphic TeX placed.
func placedFigureRun(open []*node, figureBoxes FigureBoxes) bool {
	return len(placedFigureGroupIndexes(open, figureBoxes)) > 0
}

// placedFigureGroupIndexes are the indexes in open of groups whose box is a graphic TeX placed.
func placedFigureGroupIndexes(open []*node, figureBoxes FigureBoxes) []int {
	var page map[string]string
	for _, item := range slices.Backward(open) {
		if item.Name == "page" {
			page = item.Attrs
			break
		}
	}
	if page == nil {
		return nil
	}
	var indexes []int
	for index, row := range open {
		if row.Name != "group" {
			continue
		}
		box := floats(row.Attrs["bbox"])
		if len(box) != 4 {
			continue
		}
		for _, placed := range figureBoxes[toInt(page["number"])] {
			if samePlacedBox(box, placed, page["mediabox"]) {
				indexes = append(indexes, index)
				break
			}
		}
	}
	return indexes
}

// samePlacedBox compares a group's trace box with a placed graphic's box (page-bottom coordinates),
// converting through the page height as NativePageBox.placed_graphics does.
func samePlacedBox(group []float64, placed [4]float64, mediabox string) bool {
	bounds := floats(mediabox)
	if len(bounds) != 4 {
		return false
	}
	height := math.Abs(bounds[3] - bounds[1])
	trace := []float64{placed[0], height - placed[3], placed[2], height - placed[1]}
	for index := range group {
		if math.Abs(group[index]-trace[index]) > 0.1 {
			return false
		}
	}
	return true
}

// mediaProfile: isolation and knockout 0 or 1, blend mode Normal, 0 < alpha <= 1.
func mediaProfile(attrs map[string]string) bool {
	return mediaAttributes(attrs) && slices.Contains([]string{"0", "1"}, attrs["isolated"]) &&
		slices.Contains([]string{"0", "1"}, attrs["knockout"]) && attrs["blendmode"] == "Normal" &&
		alphaValue(attrs) > 0 && alphaValue(attrs) <= 1
}

// mediaAttributes: a group with exactly the traced attributes and a numeric alpha.
func mediaAttributes(attrs map[string]string) bool {
	if len(attrs) != 5 {
		return false
	}
	for _, key := range []string{"alpha", "bbox", "blendmode", "isolated", "knockout"} {
		if !hasKey(attrs, key) {
			return false
		}
	}
	_, err := strconv.ParseFloat(attrs["alpha"], 64)
	return err == nil
}

// figureTranslucentProfile: papers4/0958's Canva placed PDF paints text inside isolated Normal
// groups at exactly alpha .7 and .85.
func figureTranslucentProfile(attrs map[string]string) bool {
	return mediaAttributes(attrs) && attrs["isolated"] == "1" && attrs["knockout"] == "0" &&
		attrs["blendmode"] == "Normal" && slices.Contains([]string{".7", ".85"}, attrs["alpha"])
}

// transparentRun: a text run whose fill alpha is exactly zero (a \phantom-like colour or a transparency
// package's invisible text) lays no ink, like render mode 3: its glyphs are neither painted text nor
// counted, as the independent checker reads it (pdf_text_paint.rb). An unreadable alpha is not
// transparent (verifyInk rejects it).
func transparentRun(attrs map[string]string) bool {
	text, ok := attrs["alpha"]
	if !ok {
		return false
	}
	value, err := strconv.ParseFloat(text, 64)
	return err == nil && value == 0
}

// glyphRun: a glyph inside a span of a filled, clipped or stroked text run.
func glyphRun(open []*node) bool {
	if len(open) < 2 || open[len(open)-1].Name != "span" {
		return false
	}
	return slices.Contains([]string{"fill_text", "clip_text", "stroke_text"}, open[len(open)-2].Name)
}

// verifyInk is the paint of one painted text run: opaque, in DeviceGray, DeviceRGB, DeviceCMYK
// or a named process separation. It
// returns the color as #rrggbb, "" for black (the default, which is not recorded). Translucent
// document ink and other color spaces are rejected, never recolored; a run inside a figure's own
// group (figureRun) is that figure's paint, opacity included: its asset carries it, so it is no
// document ink and records none (PDFTextPaint.verify_run!).
func verifyInk(attrs map[string]string, figure bool) string {
	alpha, ok := attrs["alpha"]
	if !ok {
		alpha = "1"
	}
	space := attrs["colorspace"]
	hex, supported := InkHex(space, strings.Fields(attrs["color"]))
	if strings.HasPrefix(space, "Separation(") && !supported {
		fail("Unsupported native text separation ink")
	}
	translucent := figure && alphaValue(attrs) > 0 && alphaValue(attrs) < 1
	if !supported || (alpha != "1" && !translucent) {
		fail("Text paint profile requires native opaque ink")
	}
	if translucent {
		return ""
	}
	return hex
}

// figureRun is PDFTextPaint.figure_run?: the run lies inside a group whose box is not the ordinary page group.
func figureRun(open []*node) bool {
	var page map[string]string
	for _, item := range slices.Backward(open) {
		if item.Name == "page" {
			page = item.Attrs
			break
		}
	}
	return page != nil && slices.ContainsFunc(open, func(row *node) bool {
		return row.Name == "group" && !pageGroup(row.Attrs, page)
	})
}

func pageGroup(attrs, page map[string]string) (ok bool) {
	defer rescueFailure(&ok)
	box := floats(attrs["bbox"])
	return len(box) == 4 && floatsEqual(box, floats(page["mediabox"]))
}

// processSeparations: a process ink named as a separation colorant; its tint 1 is the full
// process color. The trace reports the tint but not the tint transform, so only these
// standard names are modelled.
var processSeparations = map[string][]string{
	"Cyan": {"1", "0", "0", "0"}, "Magenta": {"0", "1", "0", "0"},
	"Yellow": {"0", "0", "1", "0"}, "Black": {"0", "0", "0", "1"},
}

var separationPattern = regexp.MustCompile(`\ASeparation\((DeviceCMYK|DeviceGray|DeviceRGB),([^)]+)\)\z`)

// InkHex converts a DeviceGray, DeviceRGB, DeviceCMYK or named-process Separation fill to
// #rrggbb, rounding as the collector's fill_color does; "" for black. The second result is
// false for any other fill.
func InkHex(space string, values []string) (string, bool) {
	if strings.HasPrefix(space, "Separation(") {
		match := separationPattern.FindStringSubmatch(space)
		ink, known := []string(nil), false
		if match != nil {
			ink, known = processSeparations[match[2]]
		}
		if !known || match[1] != "DeviceCMYK" || len(values) != 1 || values[0] != "1" {
			return "", false
		}
		return InkHex("DeviceCMYK", ink)
	}
	want := map[string]int{"DeviceGray": 1, "DeviceRGB": 3, "DeviceCMYK": 4}[space]
	if want == 0 || len(values) != want {
		return "", false
	}
	channels := make([]float64, want)
	for index, text := range values {
		value, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return "", false
		}
		channels[index] = math.Min(math.Max(value, 0), 1)
	}
	bytes := rgbBytes(channels)
	hex := fmt.Sprintf("#%02x%02x%02x", bytes[0], bytes[1], bytes[2])
	if hex == "#000000" {
		return "", true
	}
	return hex, true
}

func rgbBytes(channels []float64) [3]int {
	switch len(channels) {
	case 1:
		return [3]int{inkByte(channels[0]), inkByte(channels[0]), inkByte(channels[0])}
	case 3:
		return [3]int{inkByte(channels[0]), inkByte(channels[1]), inkByte(channels[2])}
	}
	key := channels[3]
	return [3]int{inkByte((1 - channels[0]) * (1 - key)), inkByte((1 - channels[1]) * (1 - key)), inkByte((1 - channels[2]) * (1 - key))}
}

func inkByte(value float64) int { return int(float64(value*255) + 0.5) }

// tryGroup is verify_group! rescue Failure: whether the group passes.
func tryGroup(attrs, page map[string]string) (ok bool) {
	defer rescueFailure(&ok)
	verifyGroup(attrs, page)
	return true
}

// verifyGroup: attrs are the group's attributes; page its page's, or nil.
func verifyGroup(attrs, page map[string]string) {
	defer rescueArgument("Invalid native text compositing group: ")
	expected := map[string]string{"isolated": "1", "knockout": "0", "blendmode": "Normal", "alpha": "1"}
	if !sameExcept(attrs, expected, "bbox") {
		fail("Unsupported native text compositing group")
	}
	box := floats(fetchAttribute(attrs, "bbox"))
	finite := len(box) == 4
	for _, value := range box {
		finite = finite && !isInfinite(value)
	}
	if !finite || !(box[0] < box[2]) || !(box[1] < box[3]) {
		fail("Invalid native text compositing bounds")
	}
	if page == nil || !floatsEqual(box, floats(page["mediabox"])) {
		fail("Text compositing group must cover the ordinary PDF page")
	}
}

func isInfinite(value float64) bool { return math.IsInf(value, 0) || math.IsNaN(value) }

func fetchAttribute(attrs map[string]string, name string) string {
	value, ok := attrs[name]
	if !ok {
		raiseArgument("key not found: %q", name)
	}
	return value
}

// sameExcept is attrs.except(key) == expected.
func sameExcept(attrs, expected map[string]string, key string) bool {
	count := 0
	for name, value := range attrs {
		if name == key {
			continue
		}
		count++
		if want, ok := expected[name]; !ok || want != value {
			return false
		}
	}
	return count == len(expected)
}

// verifyMediaGroup: media groups come from an embedded PDF figure's own transparency and
// soft-mask groups: isolated or knockout, with bounds that may exceed the page when an
// enclosing group lies within it. parents are the attributes of the enclosing groups.
func verifyMediaGroup(attrs, page map[string]string, parents []map[string]string) {
	defer rescueArgument("Invalid PDF media group: ")
	expected := map[string][]string{"isolated": {"0", "1"}, "knockout": {"0", "1"}, "blendmode": {"Normal"}}
	supported := len(attrs)-boolInt(hasKey(attrs, "bbox"))-boolInt(hasKey(attrs, "alpha")) == len(expected) &&
		hasKey(attrs, "alpha") && alphaValue(attrs) > 0 && alphaValue(attrs) <= 1
	for key, values := range expected {
		supported = supported && slices.Contains(values, attrs[key])
	}
	if !supported {
		fail("Unsupported PDF media compositing group")
	}
	box := geometry.Box(geometry.Floats(floats(fetchAttribute(attrs, "bbox"))))
	if page == nil {
		fail("PDF media group has no page")
	}
	// A nested group that is neither isolated nor knockout, Normal and opaque composites as its parent does:
	// it changes no paint, and its box only clips, so a box beyond the page (an embedded figure whose form box
	// reaches past the page, papers5/1192) leaves every painted glyph as the parent paints it.
	if len(parents) > 0 && attrs["isolated"] == "0" && attrs["knockout"] == "0" && alphaValue(attrs) == 1 && box[0] < box[2] && box[1] < box[3] {
		return
	}
	bounds := geometry.Box(geometry.Floats(floats(fetchAttribute(page, "mediabox"))))
	inside := inPage(box, bounds) && box[0] < box[2] && box[1] < box[3]
	covered := false
	for _, parent := range parents {
		covered = covered || enclosing(parent, bounds)
	}
	if !inside && !covered {
		fail("Unbound PDF media group extent")
	}
}

func hasKey(attrs map[string]string, key string) bool {
	_, ok := attrs[key]
	return ok
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func inPage(box, bounds []float64) bool {
	return box[0] >= bounds[0] && box[1] >= bounds[1] && box[2] <= bounds[2] && box[3] <= bounds[3]
}

// enclosing: a figure group that is itself clipped within the page, rather than the ordinary
// page-covering group.
func enclosing(attrs map[string]string, bounds []float64) (ok bool) {
	defer rescueFailure(&ok)
	defer rescueArgument("")
	box := geometry.Box(geometry.Floats(floats(fetchAttribute(attrs, "bbox"))))
	return inPage(box, bounds) && !floatsEqual(box, bounds) && box[0] < box[2] && box[1] < box[3]
}
