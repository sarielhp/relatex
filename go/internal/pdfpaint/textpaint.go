package pdfpaint

import (
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/nativetrace"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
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
	LeadingWhite  map[int64][]WhiteGlyph
	// UnreadGrounds are the faint inks with a character on a ground whose colour is not known (an image, a shading, a translucent
	// fill) or over anything else in colour (marks.go): the backdrops do not name it. Like LeadingWhite it is a witness, not part of the record.
	UnreadGrounds map[string]bool
	// LineInks are the inks of the line fonts' glyphs by page, "" for one no colour was read for (lineinks.go).
	LineInks map[int64][]string
	// PageRules are the standalone thin horizontal rules painted on each page (pagerules.go).
	PageRules map[int64][]HorizontalRule
	// PagePanels are the boxes printed around text on each page (pagepanels.go).
	PagePanels map[int64][]PagePanel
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
	proof = traceProof(data, mediaGroups, figureBoxes)
	if command.FileDigest(pdf) != original || command.FileDigest(tool()) != helper {
		fail("Text paint PDF or helper changed")
	}
	proof.Status = "native_text_paint_verified"
	proof.PDFSHA256 = original
	proof.HelperSHA256 = helper
	proof.TraceSHA256 = command.FileDigest(path)
	proof.Color = paintmodel.Color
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
	white       whitePrefix
	lines       lineInks
	rules       pageRulesReader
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
	proof := traceProof(data, mediaGroups, figures...)
	return proof.Pages, proof.Glyphs, proof.Inks, proof.Canvas, proof.Backdrops
}

func traceProof(data []byte, mediaGroups bool, figures ...FigureBoxes) TextPaintProof {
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
	canvas := canvasOf(state.canvas.pages, len(state.pages))
	return TextPaintProof{Pages: int64(len(state.pages)), Glyphs: state.glyphs, Inks: state.inkList(),
		Canvas: canvas, Backdrops: state.backdrop.backdrops(canvas), LeadingWhite: state.white.pages, UnreadGrounds: state.backdrop.unread,
		LineInks: state.lines.pages, PageRules: state.rules.pages, PagePanels: state.rules.panels.pages}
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
				state.white.visit(name, attrs, open)
				state.lines.visit(name, attrs, open)
				state.rules.visit(name, attrs, open)
				state.canvas.visit(name, attrs, open)
				state.backdrop.visit(name, attrs, open)
				inspectElement(name, attrs, open, state, mediaGroups, figureBoxes)
			})
			closeOpacityRuns(state, 0)
			state.canvas.finish()
			state.backdrop.closePath()
			state.rules.finish()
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
		for page, prefix := range state.white.pages {
			if merged.white.pages == nil {
				merged.white.pages = make(map[int64][]WhiteGlyph)
			}
			merged.white.pages[page] = prefix
		}
		merged.lines.merge(&state.lines)
		merged.rules.merge(&state.rules)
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
