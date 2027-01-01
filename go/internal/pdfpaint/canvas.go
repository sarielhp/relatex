package pdfpaint

import (
	"math"
	"strings"
)

// The page's canvas (decision 107): a page whose first painting operation fills the whole page in
// one opaque colour (beamer's background canvas, \pagecolor) shows its text on that colour, not
// on white paper. The text paint proof records it when every page has the same one. A PDF with a
// transparent picture wraps each page in one opaque group of the page's size, which paints nothing
// itself: its first operation is the page's.

// canvasTolerance is how far, in PDF points, a canvas's edges may lie inside the page's.
const canvasTolerance = 0.5

// canvasPoints are the corners a canvas's rectangle may list: moveto and three or four linetos.
const (
	canvasMinPoints = 4
	canvasMaxPoints = 5
)

const (
	canvasDone  = iota // the page's first operation was read
	canvasFirst        // the page's first operation is still to come
	canvasPath         // reading the page's first operation, a fill
)

// canvasReader follows a trace's pages and records each page's canvas, "" for none.
type canvasReader struct {
	pages  map[int64]string
	page   int64
	media  []float64
	state  int
	depth  int
	color  string
	matrix []float64
	points [][2]float64
	curved bool
}

// visit reads one trace element; open are its enclosing elements.
func (r *canvasReader) visit(name string, attrs map[string]string, open []*node) {
	if r.state == canvasPath && len(open) >= r.depth {
		r.addPoint(name, attrs)
		return
	}
	if r.state == canvasPath {
		r.finish()
	}
	switch {
	case name == "page":
		r.start(attrs)
	case r.state != canvasFirst || name == "set_default_colorspaces" || wholePage(name, attrs, open):
	case name == "fill_path":
		r.state = canvasDone
		color, ok := canvasColor(attrs)
		if ok {
			r.state, r.depth, r.color, r.matrix, r.points, r.curved = canvasPath, len(open)+1, color, floats(attrs["transform"]), nil, false
		}
	default:
		r.state = canvasDone
	}
}

// wholePage reports an opaque group of the page's own size, directly in the page.
func wholePage(name string, attrs map[string]string, open []*node) bool {
	if name != "group" || len(open) == 0 || open[len(open)-1].Name != "page" {
		return false
	}
	return attrs["alpha"] == "1" && attrs["blendmode"] == "Normal" && attrs["knockout"] == "0" &&
		pageGroup(attrs, open[len(open)-1].Attrs)
}

func (r *canvasReader) start(attrs map[string]string) {
	if r.pages == nil {
		r.pages = map[int64]string{}
	}
	r.page, r.media, r.state = int64(rubyFloat(attrs["number"])), floats(attrs["mediabox"]), canvasFirst
	r.pages[r.page] = ""
}

// addPoint adds a corner of the fill's path; a curve makes it no rectangle.
func (r *canvasReader) addPoint(name string, attrs map[string]string) {
	switch name {
	case "moveto", "lineto":
		r.points = append(r.points, [2]float64{rubyFloat(attrs["x"]), rubyFloat(attrs["y"])})
	case "closepath":
	default:
		r.curved = true
	}
}

// finish decides the page's canvas from the fill read: its colour when its path is a rectangle
// covering the page.
func (r *canvasReader) finish() {
	if r.state == canvasPath && r.covers() {
		r.pages[r.page] = r.color
	}
	r.state = canvasDone
}

// boxShare is the least share of its box that a path with straight sides encloses.
const boxShare = 0.75

// covers: the fill's corners, through its transform, are the corners of a rectangle at least as
// large as the page's media box.
func (r *canvasReader) covers() bool {
	if r.curved || len(r.points) < canvasMinPoints || len(r.points) > canvasMaxPoints || len(r.matrix) != 6 || len(r.media) != 4 {
		return false
	}
	low, high := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	corners := make([][2]float64, len(r.points))
	for index, point := range r.points {
		corners[index] = placed(r.matrix, point)
		for axis := range 2 {
			low[axis], high[axis] = math.Min(low[axis], corners[index][axis]), math.Max(high[axis], corners[index][axis])
		}
	}
	for _, point := range corners {
		for axis := range 2 {
			if !near(point[axis], low[axis]) && !near(point[axis], high[axis]) {
				return false
			}
		}
	}
	return fillsBox(r.matrix, r.points, [4]float64{low[0], low[1], high[0], high[1]}) &&
		low[0] <= r.media[0]+canvasTolerance && low[1] <= r.media[1]+canvasTolerance &&
		high[0] >= r.media[2]-canvasTolerance && high[1] >= r.media[3]-canvasTolerance
}

// fillsBox is whether the straight sides through the points enclose most of the box: two sides that cross leave half of it empty.
func fillsBox(matrix []float64, points [][2]float64, box [4]float64) bool {
	area, last := 0.0, placed(matrix, points[len(points)-1])
	for _, point := range points {
		next := placed(matrix, point)
		area += float64((last[0]-box[0])*(next[1]-box[1])) - float64((next[0]-box[0])*(last[1]-box[1]))
		last = next
	}
	return math.Abs(area)/2 >= boxShare*(box[2]-box[0])*(box[3]-box[1])
}

func near(a, b float64) bool { return math.Abs(a-b) <= canvasTolerance }

// canvasColor is an opaque fill's colour as #rrggbb, black included.
func canvasColor(attrs map[string]string) (string, bool) {
	if alpha, ok := attrs["alpha"]; ok && strings.TrimSpace(alpha) != "1" {
		return "", false
	}
	hex, ok := InkHex(attrs["colorspace"], strings.Fields(attrs["color"]))
	if !ok {
		return "", false
	}
	if hex == "" {
		hex = "#000000"
	}
	return hex, true
}

// canvasOf is the canvas every one of pages has, "" when one has none, they differ, or it is white
// (the paper's own colour).
func canvasOf(pages map[int64]string, count int) string {
	if len(pages) != count || count == 0 {
		return ""
	}
	first := pages[1]
	for _, color := range pages {
		if color != first {
			return ""
		}
	}
	if first == "#ffffff" {
		return ""
	}
	return first
}
