package pdfpaint

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/nativetrace"
	"github.com/sarielhp/relatex/internal/paintmodel"
)

// The text paint proof of PDFTextPaint: a bounded native paint profile. Unsupported ink is
// rejected, never recolored.
const ()

var (
	unsupportedElements = []string{"clip_stroke_text", "mask"}
)

// TextPaintProof is the typed native text paint proof written to paint.json.
type TextPaintProof struct {
	Pages         int64
	Glyphs        int64
	Status        string
	PDFSHA256     string
	HelperSHA256  string
	TraceSHA256   string
	Color         string
	SchemaVersion string
	GroupProfile  string
	Canvas        string
	Inks          []string
	Backdrops     []paintmodel.Backdrop
}

func captureText(pdf string, mediaGroups bool, figures ...FigureBoxes) (proof TextPaintProof, directory string) {
	pdf, _ = filepath.Abs(pdf)
	directory = filepath.Join(command.Scratch("text-paint-"), "evidence")
	if exists(directory) {
		fail("Text paint output must be new")
	}
	mkdir(directory)
	original, helper := command.FileDigest(pdf), command.FileDigest(tool())
	runText([]string{tool(), "-v"}, directory, "version", directory, 5*time.Second)
	if data, _ := os.ReadFile(filepath.Join(directory, "version.log")); !SupportedVersion(stripText(string(data))) {
		fail("Unsupported text paint helper")
	}
	path := filepath.Join(directory, "text.xml")
	runText(command.MutoolDrawCommand(tool(), "-F", "trace", "-o", path, filepath.Base(pdf)), directory, "trace", filepath.Dir(pdf), 60*time.Second)
	data, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	var figureBoxes FigureBoxes
	if len(figures) > 0 {
		figureBoxes = figures[0]
	} else {
		figureBoxes = readFigureBoxes(pdf)
	}
	pages, glyphs, inks, canvas, backdrops := inspectTrace(data, mediaGroups, figureBoxes)
	if command.FileDigest(pdf) != original || command.FileDigest(tool()) != helper {
		fail("Text paint PDF or helper changed")
	}
	proof = TextPaintProof{
		Pages:        pages,
		Glyphs:       glyphs,
		Status:       "native_text_paint_verified",
		PDFSHA256:    original,
		HelperSHA256: helper,
		TraceSHA256:  command.FileDigest(path),
		Color:        paintmodel.Color,
		Canvas:       canvas,
		Inks:         inks,
		Backdrops:    backdrops,
	}
	if mediaGroups {
		proof.SchemaVersion = paintmodel.TextVersion
		proof.GroupProfile = paintmodel.MediaGroupProfile
	}
	writeTextProofJSON(filepath.Join(directory, "paint.json"), proof)
	return proof, directory
}

func runText(arguments []string, directory, name, workdir string, timeout time.Duration) {
	runTool(arguments, directory, name, workdir, timeout, "Native text paint extraction failed")
}

type traceState struct {
	pages       []int64
	texts       int64
	glyphs      int64
	clipText    bool
	inks        map[string]bool
	canvas      canvasReader
	backdrop    backdropReader
	opacityRuns []*opacityRun
}

// opacityRun is a translucent run judged at its close: every glyph must lie in a placed box.
type opacityRun struct {
	depth  int
	boxes  [][4]float64
	height float64
	matrix []float64
	glyphs int
	inside bool
}

// addInk records a non-black fill the trace painted text in.
func (t *traceState) addInk(hex string) {
	if hex == "" {
		return
	}
	if t.inks == nil {
		t.inks = map[string]bool{}
	}
	t.inks[hex] = true
}

// inkList is the distinct non-black fills, sorted.
func (t *traceState) inkList() []string {
	list := make([]string, 0, len(t.inks))
	for hex := range t.inks {
		list = append(list, hex)
	}
	slices.Sort(list)
	return list
}

// linkLayerText: ocgx2's ocgcolorlinks sets a link's text as a clip (render mode 7) and
// fills through it inside optional-content layers (black for print, the link colour on
// screen): the glyphs are painted, in the layer's colour. A clip text is accepted only when
// a fill inside a layer follows before any other text or page; anything else stays
// unsupported.
func linkLayerText(name string, open []*node, state *traceState, figureBoxes FigureBoxes) bool {
	switch name {
	case "clip_text":
		if state.clipText {
			fail("Unsupported text paint operation")
		}
		if unsupportedGroupText(open, figureBoxes) {
			fail("Unsupported PDF media compositing group")
		}
		// papers4/0991: a placed raster figure's own labels, set as clips its image is filled through,
		// inside the figure's group: the graphic's paint, and no page text, so the clip stays closed.
		if placedFigureRun(open, figureBoxes) && !inLayer(open) {
			state.texts++
			return true
		}
		state.clipText = true
		state.texts++
		return true
	case "fill_path":
		if inLayer(open) {
			state.clipText = false
		}
	case "fill_text", "page":
		if state.clipText {
			fail("Unsupported text paint operation")
		}
	}
	return false
}

// inLayer reports whether an optional-content layer encloses the element.
func inLayer(open []*node) bool {
	return slices.ContainsFunc(open, func(row *node) bool { return row.Name == "layer" })
}

// inspectTrace is PDFTextPaint.inspect_trace!: one streaming pass over mutool's trace, every
// element checked as it is read.
func inspectTrace(data []byte, mediaGroups bool, figures ...FigureBoxes) (pages, glyphs int64, inks []string, canvas string, backdrops []paintmodel.Backdrop) {
	if nativetrace.Declared(data) {
		fail("Text paint trace declarations forbidden")
	}
	var figureBoxes FigureBoxes
	if len(figures) > 0 {
		figureBoxes = figures[0]
	}
	state := inspectPieces(data, mediaGroups, figureBoxes)
	if state.clipText {
		fail("Unsupported text paint operation")
	}
	for index, page := range state.pages {
		if page != int64(index+1) {
			fail("Incomplete text paint pages")
		}
	}
	if len(state.pages) == 0 {
		fail("Incomplete text paint pages")
	}
	if state.texts == 0 {
		fail("Missing native text paint")
	}
	if state.glyphs <= 0 {
		fail("Empty native text paint")
	}
	canvas = canvasOf(state.canvas.pages, len(state.pages))
	return int64(len(state.pages)), state.glyphs, state.inkList(), canvas, state.backdrop.backdrops(canvas)
}

// inspectPieces reads the trace: a large one in runs of whole pages side by side, whose totals add up. A
// page may not end inside a clipped text run (the next element fails), so each run starts clean and one
// that ends in one fails as the whole read does; the first failing run in order is raised.
func inspectPieces(data []byte, mediaGroups bool, figureBoxes FigureBoxes) *traceState {
	pieces := nativetrace.Pieces(data)
	if pieces == nil {
		pieces = [][]byte{data}
	}
	states := make([]*traceState, len(pieces))
	failures := make([]any, len(pieces))
	var group sync.WaitGroup
	for index, piece := range pieces {
		group.Go(func() {
			defer func() { failures[index] = recover() }()
			state := &traceState{}
			eachElement(piece, func(name string, attrs map[string]string, open []*node) {
				state.canvas.visit(name, attrs, open)
				state.backdrop.visit(name, attrs, open)
				inspectElement(name, attrs, open, state, mediaGroups, figureBoxes)
			})
			closeOpacityRuns(state, 0)
			state.canvas.finish()
			state.backdrop.closePath()
			states[index] = state
		})
	}
	group.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
	merged := &traceState{}
	for index, state := range states {
		if state.clipText && index < len(states)-1 {
			fail("Unsupported text paint operation")
		}
		merged.pages = append(merged.pages, state.pages...)
		merged.texts += state.texts
		merged.glyphs += state.glyphs
		merged.clipText = state.clipText
		for page, color := range state.canvas.pages {
			if merged.canvas.pages == nil {
				merged.canvas.pages = map[int64]string{}
			}
			merged.canvas.pages[page] = color
		}
		for hex := range state.inks {
			merged.addInk(hex)
		}
		merged.backdrop.merge(&state.backdrop)
	}
	return merged
}

func inspectElement(name string, attrs map[string]string, open []*node, state *traceState, mediaGroups bool, figureBoxes FigureBoxes) {
	closeOpacityRuns(state, len(open))
	if slices.Contains(unsupportedElements, name) {
		fail("Unsupported text paint operation")
	}
	if linkLayerText(name, open, state, figureBoxes) {
		return
	}
	switch name {
	case "page":
		state.pages = append(state.pages, toInt(attrs["number"]))
	case "fill_text", "stroke_text":
		inspectTextRun(attrs, open, state, figureBoxes)
	case "g":
		if glyphRun(open) && !transparentRun(open[len(open)-2].Attrs) {
			state.glyphs++
		}
		opacityGlyph(attrs, open, state)
	case "group":
		inspectGroup(attrs, open, mediaGroups)
	}
}

// inspectGroup checks one compositing group against the media group and figure evidence.
func inspectGroup(attrs map[string]string, open []*node, mediaGroups bool) {
	page := openPage(open)
	if tryGroup(attrs, page) {
		return
	}
	if !mediaGroups {
		verifyGroup(attrs, page)
	}
	parents := []map[string]string{}
	for _, row := range open {
		if row.Name == "group" {
			parents = append(parents, row.Attrs)
		}
	}
	verifyMediaGroup(attrs, page, parents)
}

// openPage is the attrs of the nearest open page, nil when none is open.
func openPage(open []*node) map[string]string {
	for _, item := range slices.Backward(open) {
		if item.Name == "page" {
			return item.Attrs
		}
	}
	return nil
}

// inspectTextRun counts a text run's ink, unless it is transparent or composed unsupportedly.
func inspectTextRun(attrs map[string]string, open []*node, state *traceState, figureBoxes FigureBoxes) {
	for _, row := range open {
		if row.Name == "tile" {
			fail("Unsupported text paint operation")
		}
	}
	if unsupportedGroupText(open, figureBoxes) {
		fail("Unsupported PDF media compositing group")
	}
	if transparentRun(attrs) {
		return // a run at alpha 0 lays no ink: neither ink nor counted text
	}
	if run := opacityFigureRun(attrs, open, figureBoxes); run != nil {
		state.opacityRuns = append(state.opacityRuns, run)
		state.texts++
		return
	}
	state.addInk(verifyInk(attrs, figureRun(open)))
	state.texts++
}

// opacityFigureTolerance is NativeFigures::TOLERANCE_BP.
const opacityFigureTolerance = 0.001

// opacityFigureRun is PDFTextPaint.opacity_figure_run?: the pending run to admit if every
// glyph lies in a placed figure box, else nil. papers6/1467: TikZ node text at opacity .75
// is painted through a bare ExtGState, no group open, so figureRun never admits it; the
// verdict is deferred to the run's close (closeOpacityRuns).
func opacityFigureRun(attrs map[string]string, open []*node, figureBoxes FigureBoxes) *opacityRun {
	if figureRun(open) {
		return nil
	}
	alpha, err := strconv.ParseFloat(attrs["alpha"], 64)
	if err != nil || !(alpha > 0) || alpha >= 1 {
		return nil
	}
	if _, supported := InkHex(attrs["colorspace"], strings.Fields(attrs["color"])); !supported {
		return nil
	}
	boxes, height, ok := placedFigureBoxes(open, figureBoxes)
	if !ok || len(boxes) == 0 {
		return nil
	}
	return &opacityRun{depth: len(open) + 1, boxes: boxes, height: height, matrix: transformMatrix(attrs["transform"]), inside: true}
}

// placedFigureBoxes are a page's placed figure boxes (page-bottom coordinates, well
// formed only) and its height.
func placedFigureBoxes(open []*node, figureBoxes FigureBoxes) ([][4]float64, float64, bool) {
	page := openPage(open)
	if page == nil {
		return nil, 0, false
	}
	boxes := make([][4]float64, 0, len(figureBoxes[toInt(page["number"])]))
	for _, box := range figureBoxes[toInt(page["number"])] {
		valid := box[0] <= box[2] && box[1] <= box[3]
		for _, value := range box {
			valid = valid && !math.IsNaN(value) && !math.IsInf(value, 0)
		}
		if valid {
			boxes = append(boxes, box)
		}
	}
	bounds := floats(page["mediabox"])
	if len(bounds) != 4 {
		return nil, 0, false
	}
	return boxes, math.Abs(bounds[3] - bounds[1]), true
}

// transformMatrix is PDFTextPaint.transform_matrix: six finite numbers, or nil.
func transformMatrix(text string) []float64 {
	fields := strings.Fields(text)
	if len(fields) != 6 {
		return nil
	}
	matrix := make([]float64, 6)
	for index, field := range fields {
		value, err := strconv.ParseFloat(field, 64)
		if err != nil || strings.ContainsAny(field, "xXpP") || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil
		}
		matrix[index] = value
	}
	return matrix
}

// closeOpacityRuns judges every pending run above depth: it is that figure's paint only
// if it painted glyphs and every one lay in a placed box.
func closeOpacityRuns(state *traceState, depth int) {
	for len(state.opacityRuns) > 0 && state.opacityRuns[len(state.opacityRuns)-1].depth > depth {
		run := state.opacityRuns[len(state.opacityRuns)-1]
		state.opacityRuns = state.opacityRuns[:len(state.opacityRuns)-1]
		if run.glyphs == 0 || !run.inside {
			fail("Text paint profile requires native opaque ink")
		}
	}
}

// opacityGlyph is PDFTextPaint.opacity_glyph!: a glyph of the innermost pending run is
// that run's, and must lie in a placed figure box.
func opacityGlyph(attrs map[string]string, open []*node, state *traceState) {
	if len(state.opacityRuns) == 0 {
		return
	}
	run := state.opacityRuns[len(state.opacityRuns)-1]
	if run.depth != len(open)-1 {
		return
	}
	run.glyphs++
	point, ok := runGlyphPoint(run, attrs)
	if !ok || !pointInFigureBoxes(point, run.boxes) {
		run.inside = false
	}
}

// runGlyphPoint is a glyph's origin in placed-box coordinates (page-bottom y): the run's
// transform applied to its traced origin, turned against the page height.
func runGlyphPoint(run *opacityRun, attrs map[string]string) ([2]float64, bool) {
	var point [2]float64
	if run.matrix == nil {
		return point, false
	}
	x, xErr := strconv.ParseFloat(attrs["x"], 64)
	y, yErr := strconv.ParseFloat(attrs["y"], 64)
	if xErr != nil || yErr != nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
		return point, false
	}
	placedX, placedY := geometry.Point(run.matrix, x, y)
	return [2]float64{placedX, run.height - placedY}, true
}

func pointInFigureBoxes(point [2]float64, boxes [][4]float64) bool {
	for _, box := range boxes {
		if point[0] >= box[0]-opacityFigureTolerance && point[0] <= box[2]+opacityFigureTolerance &&
			point[1] >= box[1]-opacityFigureTolerance && point[1] <= box[3]+opacityFigureTolerance {
			return true
		}
	}
	return false
}

// alphaValue is a group's alpha; an unreadable one counts as transparent.
func alphaValue(attrs map[string]string) float64 {
	text, ok := attrs["alpha"]
	if !ok {
		return 1
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0
	}
	return value
}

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
