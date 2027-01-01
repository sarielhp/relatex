package pdfpaint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/nativetrace"
	"github.com/sarielhp/relatex/internal/paintmodel"
)

// ObservedRule is a rule in the PDF paint inventory.
type ObservedRule struct {
	ID   string
	Rect [4]float64
	Safe bool
}

type otherAtom struct {
	Rect [4]float64
	Kind string
}

// inventory is PDFPaintInventory: scalar MuPDF paint atoms. A table chooses its own region
// and checks every atom there; unrelated page graphics do not grant permission to ignore
// table ink.
type inventory struct {
	page   int64
	glyphs []paintmodel.ObservedGlyph
	rules  []ObservedRule
	other  []otherAtom
	// inks is each admissible glyph and rule atom's fill as #rrggbb, "" for black (InkHex).
	inks map[string]string
	// canvas is the page's canvas fill (pageCanvas), left out of the paint, or nil.
	canvas *node
}

type walkState struct {
	clip       int
	restricted bool
}

func newInventory(data []byte, page int64) (result *inventory) {
	defer rescueArgument("Invalid PDF paint inventory: ")
	if nativetrace.Declared(data) {
		fail("PDF paint XML declarations forbidden")
	}
	pages := parseTrace(data).Descendants("page")
	if len(pages) != 1 || toInt(pages[0].Attrs["number"]) != page {
		fail("Unexpected PDF paint page")
	}
	result = &inventory{page: page, glyphs: []paintmodel.ObservedGlyph{}, rules: []ObservedRule{}, other: []otherAtom{}, inks: map[string]string{}}
	result.canvas = pageCanvas(pages[0])
	result.walk(pages[0], &walkState{})
	return result
}

// pageCanvas is the page's canvas (decision 107, canvasReader): its first painting operation, a fill of the
// whole page in one opaque colour (beamer's background canvas, slides/0016), or nil. It is the ground a table is
// printed on, under every cell, not table paint: the inventory leaves it out.
func pageCanvas(page *node) *node {
	reader := &canvasReader{}
	reader.visit("page", page.Attrs, nil)
	open := []*node{page}
	first := firstOperation(page)
	if first != nil && wholePage(first.Name, first.Attrs, open) {
		open = append(open, first)
		first = firstOperation(first)
	}
	if first == nil {
		return nil
	}
	reader.visit(first.Name, first.Attrs, open)
	open = append(open, first)
	for _, command := range first.Children {
		reader.visit(command.Name, command.Attrs, open)
	}
	reader.finish()
	if reader.pages[reader.page] == "" {
		return nil
	}
	return first
}

// firstOperation is the first painting operation in a page or its group, or nil.
func firstOperation(holder *node) *node {
	for _, child := range holder.Children {
		if child.Name != "set_default_colorspaces" {
			return child
		}
	}
	return nil
}

// value is a required attribute; a missing one is an invalid inventory.
func value(element *node, name string) string {
	text, ok := element.Attrs[name]
	if !ok {
		raiseArgument("%s lacks %s", element.Name, name)
	}
	return text
}

func (v *inventory) walk(element *node, state *walkState) {
	for _, child := range element.Children {
		name := child.Name
		if strings.HasPrefix(name, "clip_") {
			state.clip++
			continue
		}
		if name == "pop_clip" {
			state.clip--
			if state.clip < 0 {
				fail("Unbalanced PDF paint clip stack")
			}
			continue
		}
		if child != v.canvas {
			v.visit(child, state)
		}
	}
}

func (v *inventory) visit(child *node, state *walkState) {
	restricted := *state
	restricted.restricted = true
	switch child.Name {
	case "fill_text":
		v.text(child, state)
	case "stroke_text", "ignore_text":
		v.text(child, &restricted)
	case "stroke_path", "fill_path":
		v.path(child, state)
	case "fill_image", "fill_image_mask":
		v.image(child)
	case "fill_shade":
		fail("Unbounded shading in table paint profile")
	case "group":
		safe := child.Attrs["alpha"] == "1" && child.Attrs["blendmode"] == "Normal" && child.Attrs["knockout"] == "0"
		group := *state
		group.restricted = state.restricted || !safe
		v.walk(child, &group)
	case "mask", "tile":
		v.walk(child, &restricted)
	default:
		if len(child.Children) > 0 {
			v.walk(child, state)
		}
	}
}

func matrix(element *node) []float64 {
	values := floats(value(element, "transform"))
	return geometry.Numbers(geometry.Floats(values), 6)
}

func black(space string, color []float64) bool {
	return (space == "DeviceGray" && floatsEqual(color, []float64{0})) ||
		(space == "DeviceRGB" && floatsEqual(color, []float64{0, 0, 0}))
}

// admissible reports whether an atom paints one opaque process ink outside clips and restricted
// groups, and that ink as #rrggbb ("" for black). Which ink a table may be painted in is the
// table's own (paintmodel.TableInk), checked where the atom binds. Black is black exactly, in
// DeviceGray or DeviceRGB, as before any other ink was admitted.
func (v *inventory) admissible(element *node, state *walkState) (bool, string) {
	alpha, ok := element.Attrs["alpha"]
	if !ok {
		alpha = "1"
	}
	space := element.Attrs["colorspace"]
	ink, supported := InkHex(space, strings.Fields(element.Attrs["color"]))
	supported = supported && (ink != "" || black(space, floats(element.Attrs["color"])))
	return supported && alpha == "1" && state.clip == 0 && !state.restricted, ink
}

func (v *inventory) text(element *node, state *walkState) {
	transform := matrix(element)
	safe, ink := v.admissible(element, state)
	for _, span := range element.Named("span") {
		size := floats(value(span, "trm"))
		finite := len(size) == 4
		for _, number := range size {
			finite = finite && !math.IsInf(number, 0) && !math.IsNaN(number)
		}
		if !finite {
			fail("Invalid PDF font matrix")
		}
		hasPrevious := false
		for _, glyph := range span.Named("g") {
			unicode := value(glyph, "unicode")
			if _, anchored := glyph.Attrs["glyph"]; !anchored {
				if !hasPrevious {
					fail("Unanchored PDF Unicode continuation")
				}
				v.glyphs[len(v.glyphs)-1].Text += unicode
				continue
			}
			x, y := rubyFloat(value(glyph, "x")), rubyFloat(value(glyph, "y"))
			px, py := geometry.Point(transform, x, y)
			scale := math.Hypot(size[0], size[1])
			id := fmt.Sprintf("g%d", len(v.glyphs))
			v.glyphs = append(v.glyphs, paintmodel.ObservedGlyph{
				ID:       id,
				Text:     unicode,
				Baseline: [2]float64{px, py},
				Width:    rubyFloat(value(glyph, "adv")) * scale,
				Font:     paintmodel.FontName(value(span, "font")),
				Size:     math.Hypot(size[2], size[3]),
				Safe:     safe && identityPrefix(transform) && size[1] == 0 && size[2] == 0,
			})
			v.inks[id] = ink
			hasPrevious = true
		}
	}
}

type point [2]float64

func (v *inventory) path(element *node, state *walkState) {
	transform := matrix(element)
	points := []point{}
	for _, command := range element.Children {
		if command.Name != "moveto" && command.Name != "lineto" {
			continue
		}
		x, y := geometry.Point(transform, rubyFloat(value(command, "x")), rubyFloat(value(command, "y")))
		points = append(points, point{x, y})
	}
	if len(points) == 0 {
		v.unknownPath(element, transform)
		return
	}
	rectangle := bounds(points)
	var valid bool
	if element.Name == "stroke_path" {
		valid = strokeRectangle(element, points, rectangle)
	} else {
		valid = filledRectangle(element, points)
	}
	if !valid {
		v.unknownPath(element, transform)
		return
	}
	safe, ink := v.admissible(element, state)
	id := fmt.Sprintf("r%d", len(v.rules))
	v.rules = append(v.rules, ObservedRule{ID: id, Rect: [4]float64{rectangle[0], rectangle[1], rectangle[2], rectangle[3]}, Safe: safe})
	v.inks[id] = ink
}

func bounds(points []point) []float64 {
	// Ruby's minmax: the first of equal values (0.0 before -0.0), unlike math.Min.
	result := []float64{points[0][0], points[0][1], points[0][0], points[0][1]}
	for _, p := range points[1:] {
		for axis := range 2 {
			if p[axis] < result[axis] {
				result[axis] = p[axis]
			}
			if p[axis] > result[axis+2] {
				result[axis+2] = p[axis]
			}
		}
	}
	return result
}

// strokeRectangle expands the supplied rectangle in place by the stroke's width.
func strokeRectangle(element *node, points []point, rectangle []float64) bool {
	if len(points) != 2 || !slices.Equal(element.Names(), []string{"moveto", "lineto"}) || element.Attrs["linecap"] != "0,0,0" {
		return false
	}
	if rectangle[0] != rectangle[2] && rectangle[1] != rectangle[3] {
		return false
	}
	if !identityPrefix(matrix(element)) {
		return false
	}
	width := rubyFloat(value(element, "linewidth"))
	if !(width > 0) || math.IsInf(width, 0) {
		return false
	}
	if rectangle[1] == rectangle[3] {
		rectangle[1] -= float64(width / 2)
		rectangle[3] += float64(width / 2)
	} else {
		rectangle[0] -= float64(width / 2)
		rectangle[2] += float64(width / 2)
	}
	return true
}

func filledRectangle(element *node, points []point) bool {
	for _, name := range element.Names() {
		if name != "moveto" && name != "lineto" && name != "closepath" {
			return false
		}
	}
	if len(points) != 4 && len(points) != 5 {
		return false
	}
	closed := points
	if points[len(points)-1] != points[0] {
		closed = append(slices.Clone(points), points[0])
	}
	for index := 0; index+1 < len(closed); index++ {
		a, b := closed[index], closed[index+1]
		if a[0] != b[0] && a[1] != b[1] {
			return false
		}
	}
	unique := []point{}
	for _, p := range points {
		if !slices.Contains(unique, p) {
			unique = append(unique, p)
		}
	}
	return len(unique) == 4
}

func (v *inventory) unknownPath(element *node, transform []float64) {
	points := []point{}
	for _, command := range element.Children {
		for _, pair := range [][2]string{{"x", "y"}, {"x1", "y1"}, {"x2", "y2"}, {"x3", "y3"}} {
			x, hasX := command.Attrs[pair[0]]
			y, hasY := command.Attrs[pair[1]]
			if hasX && hasY {
				px, py := geometry.Point(transform, rubyFloat(x), rubyFloat(y))
				points = append(points, point{px, py})
			}
		}
	}
	if len(points) == 0 {
		fail("PDF paint path has no bounded geometry")
	}
	b := bounds(points)
	v.other = append(v.other, otherAtom{Rect: [4]float64{b[0], b[1], b[2], b[3]}, Kind: element.Name})
}

func (v *inventory) image(element *node) {
	box := geometry.TransformedBox(matrix(element), []float64{0, 0, 1, 1})
	v.other = append(v.other, otherAtom{Rect: [4]float64{box[0], box[1], box[2], box[3]}, Kind: element.Name})
}
