package pageverify

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A sign printed in the colour of the paper is seen by no reader: a formula of which only such signs are
// printed is not missing from the page. The colour is in mutool's trace alone. White on a filled box, a
// picture or a larger sign in colour (a digit on a filled circle) is read, and counts as printed.

var (
	paintStart = regexp.MustCompile(`^\s*<(fill_text|fill_path|stroke_path|fill_image|fill_shade|fill_image_mask)\b`)
	paintColor = regexp.MustCompile(`\bcolor="([^"]*)"`)
	paintSpace = regexp.MustCompile(`\bcolorspace="([^"]*)"`)
	paintMove  = regexp.MustCompile(`\btransform="([^"]*)"`)
	paintGlyph = regexp.MustCompile(`^\s*<g unicode="[^"]*"[^>]*\bx="([^"]+)" y="([^"]+)"(?: adv="([^"]+)")?`)
	paintSpan  = regexp.MustCompile(`^\s*<span\b[^>]*\btrm="([^"]*)"`)
	paintWidth = regexp.MustCompile(`\blinewidth="([^"]*)"`)
	paintPoint = regexp.MustCompile(`\bx\d?="([^"]+)" y\d?="([^"]+)"`)
	paperColor = map[string]string{"DeviceGray": "1", "DeviceRGB": "1 1 1", "DeviceCMYK": "0 0 0 0"}
)

// How far from its record's the origin of a sign may be, in bp, and how many times as large as a white sign the one under it is.
const (
	whiteNear   = 1.0
	groundLarge = 1.25
)

type paint struct {
	painted []PageRule // boxes filled otherwise than with the paper's colour, of the current page
	white   []PageRule // the origins of the white signs, as boxes without size
	matrix  []float64
	stroke  float64 // the width of the line of the stroked path being read, 0 in a filled one
	from    [2]float64
	path    *PageRule
	text    bool          // reading a text
	paper   bool          // that text is white
	size    float64       // the size of its signs, in bp
	signs   []coloredSign // the signs in colour of the current page
	page    int
}

// coloredSign is the box of a sign and its size.
type coloredSign struct {
	box  PageRule
	size float64
}

// LeaveOutWhite takes from the formulas the signs that the trace of the PDF shows printed white on the white of
// the paper, and the formulas of which nothing else is printed.
func LeaveOutWhite(found map[int]*PrintedFormula, trace string) {
	read := paint{}
	for line := range strings.Lines(trace) {
		read.take(line)
	}
	for number, formula := range found {
		before := len(formula.Glyphs)
		formula.Glyphs = slices.DeleteFunc(formula.Glyphs, read.holds)
		if before > 0 && len(formula.Glyphs) == 0 {
			delete(found, number)
		}
	}
}

func (p *paint) holds(glyph PrintedGlyph) bool {
	return slices.ContainsFunc(p.white, func(at PageRule) bool {
		return at.Page == glyph.Page && math.Abs(at.Left-glyph.Left) <= whiteNear && math.Abs(at.Top-glyph.Line) <= whiteNear
	})
}

func (p *paint) take(line string) {
	switch {
	case strings.Contains(line, "<page number="):
		if match := tracePage.FindStringSubmatch(line); match != nil {
			p.page, _ = strconv.Atoi(match[1])
			p.painted, p.signs = nil, nil
		}
	case paintStart.MatchString(line):
		p.begin(line, paintStart.FindStringSubmatch(line)[1])
	case strings.Contains(line, "</fill_text>"):
		p.text = false
	case strings.Contains(line, "</fill_path>") && p.path != nil:
		p.painted = append(p.painted, *p.path)
		p.path = nil
	case strings.Contains(line, "</stroke_path>"):
		p.stroke = 0
	case p.stroke > 0:
		p.draw(line)
	case p.text:
		p.read(line)
	case p.path != nil:
		for _, match := range paintPoint.FindAllStringSubmatch(line, -1) {
			p.extend(decimal(match[1]), decimal(match[2]))
		}
	}
}

func (p *paint) begin(line, element string) {
	p.matrix = p.matrix[:0]
	if match := paintMove.FindStringSubmatch(line); match != nil {
		for field := range strings.FieldsSeq(match[1]) {
			p.matrix = append(p.matrix, decimal(field))
		}
	}
	white := isPaper(line)
	switch element {
	case "fill_text":
		p.text, p.paper = len(p.matrix) == 6, white
	case "stroke_path":
		if width := paintWidth.FindStringSubmatch(line); width != nil && !white && len(p.matrix) == 6 {
			p.stroke = decimal(width[1]) * math.Sqrt(math.Abs(float64(p.matrix[0]*p.matrix[3])-float64(p.matrix[1]*p.matrix[2])))
		}
	case "fill_path":
		if !white && len(p.matrix) == 6 {
			p.path = &PageRule{Left: math.Inf(1), Top: math.Inf(1), Right: math.Inf(-1), Bottom: math.Inf(-1)}
		}
	default: // a picture fills the unit square
		if len(p.matrix) == 6 {
			p.path = &PageRule{Left: math.Inf(1), Top: math.Inf(1), Right: math.Inf(-1), Bottom: math.Inf(-1)}
			for _, corner := range [4][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				p.extend(corner[0], corner[1])
			}
			p.painted = append(p.painted, *p.path)
			p.path = nil
		}
	}
}

func isPaper(line string) bool {
	space, color := paintSpace.FindStringSubmatch(line), paintColor.FindStringSubmatch(line)
	return space != nil && color != nil && paperColor[space[1]] == color[1]
}

func (p *paint) place(x, y float64) (float64, float64) {
	m := p.matrix
	return float64(m[0]*x) + float64(m[2]*y) + m[4], float64(m[1]*x) + float64(m[3]*y) + m[5]
}

func (p *paint) extend(x, y float64) {
	x, y = p.place(x, y)
	p.path.Left, p.path.Right = math.Min(p.path.Left, x), math.Max(p.path.Right, x)
	p.path.Top, p.path.Bottom = math.Min(p.path.Top, y), math.Max(p.path.Bottom, y)
}

// draw notes a piece of a stroked line as a painted box, as wide as the line.
func (p *paint) draw(line string) {
	points := paintPoint.FindAllStringSubmatch(line, -1)
	if len(points) == 0 {
		return
	}
	last := points[len(points)-1]
	x, y := p.place(decimal(last[1]), decimal(last[2]))
	if !strings.Contains(line, "<moveto") {
		half := float64(p.stroke / 2)
		p.painted = append(p.painted, PageRule{Page: p.page, Left: math.Min(x, p.from[0]) - half, Right: math.Max(x, p.from[0]) + half,
			Top: math.Min(y, p.from[1]) - half, Bottom: math.Max(y, p.from[1]) + half})
	}
	p.from = [2]float64{x, y}
}

// read takes a line of a text: the size of the signs that follow, or a sign.
func (p *paint) read(line string) {
	if match := paintSpan.FindStringSubmatch(line); match != nil {
		var trm []float64
		for field := range strings.FieldsSeq(match[1]) {
			trm = append(trm, decimal(field))
		}
		if len(trm) == 4 {
			p.size = math.Sqrt(math.Abs((float64(trm[0]*trm[3]) - float64(trm[1]*trm[2])) * (float64(p.matrix[0]*p.matrix[3]) - float64(p.matrix[1]*p.matrix[2]))))
		}
		return
	}
	match := paintGlyph.FindStringSubmatch(line)
	if match == nil {
		return
	}
	x, y := decimal(match[1]), decimal(match[2])
	if p.paper {
		p.sign(x, y, decimal(match[3]))
		return
	}
	x, y = p.place(x, y)
	advance := float64(decimal(match[3]) * p.size)
	p.signs = append(p.signs, coloredSign{PageRule{Page: p.page, Left: x, Right: x + advance, Top: y - p.size, Bottom: y + float64(p.size/4)}, p.size})
}

// sign notes a white sign, unless something else is painted under it. A larger sign is under it when it is under its middle: an
// index begins where the sign before it ends.
func (p *paint) sign(x, y, advance float64) {
	x, y = p.place(x, y)
	at := PageRule{Page: p.page, Left: x, Top: y, Right: x, Bottom: y}
	middle := at
	middle.Left += float64(advance * p.size / 2)
	covered := slices.ContainsFunc(p.painted, func(under PageRule) bool { return holdsOrigin(under, at) }) ||
		slices.ContainsFunc(p.signs, func(under coloredSign) bool {
			return p.size > 0 && under.size >= groundLarge*p.size && holdsOrigin(under.box, middle)
		})
	if !covered {
		p.white = append(p.white, at)
	}
}

func holdsOrigin(box, at PageRule) bool {
	return at.Left >= box.Left && at.Left <= box.Right && at.Top >= box.Top && at.Top <= box.Bottom
}
