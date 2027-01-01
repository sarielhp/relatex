package pdfpaint

import (
	"maps"
	"math"
	"slices"
)

// The boxes a page prints around its text: an even ground (framed's shaded, tcolorbox, \colorbox around a \parbox), a frame of four lines
// (\fbox, framed, mdframed) or both. They are read from the paint alone, as the rules of pagerules.go are, and like them they are kept only in
// memory: papersource/panels.go tells which blocks stand in them.

// PagePanel is one such box in bp, y down the page. Fill is its ground, "" for the paper's; Line the colour of its frame, "" for none, and
// LineWidth that frame's thickness. A title printed at its top has a box of its own: Title, and TitleFill, the ground of the title.
type PagePanel struct {
	Box       [4]float64
	Fill      string
	Line      string
	LineWidth float64
	Title     [4]float64
	TitleFill string
}

const (
	// panelWidth and panelHeight are the least size of a box around text, in bp.
	panelWidth  = 100.0
	panelHeight = 10.0
	// panelLine is the thickest frame, and the farthest a frame drawn as lines stands from the ground it is around.
	panelLine = 6.0
	// panelTouch is how far two edges of one box may stand apart.
	panelTouch = 0.6
	// panelSide is the least share of a side that a path runs along: a box with round corners is one, an ellipse is not.
	panelSide = 0.4
	// panelTitle is the highest title that stands on the upper edge of its box.
	panelTitle = 60.0
)

// panelArea is a box painted in one colour, or the line around one.
type panelArea struct {
	box   [4]float64
	color string
	width float64 // the thickness of the line; 0 for a filled box
}

// panelReader collects what one page paints: filled boxes, boxes drawn as a line, and straight lines, in their order.
type panelReader struct {
	fills, lines, across, upright []panelArea
	pages                         map[int64][]PagePanel
}

// add reads one painted path; box is the path's within its clips.
func (r *panelReader) add(p *rulePath, box, media [4]float64) {
	width, height := box[2]-box[0], box[3]-box[1]
	if p.color == "" || width < 0 || height < 0 || coversMedia(box, media) {
		return
	}
	area := panelArea{box: box, color: p.color}
	if p.kind == pathKindStroke {
		area.width = p.stroke * strokeScale(p.matrix, height <= width)
	}
	thin := func(one, other float64) bool { return max(one, area.width) <= panelLine && other >= panelHeight }
	switch {
	case thin(height, width) && width >= panelWidth:
		r.across = append(r.across, area.thick())
	case thin(width, height):
		r.upright = append(r.upright, area.thick())
	case width < panelWidth || height < panelHeight || p.subpaths != 1 || !p.alongSides():
	case p.kind == pathKindStroke:
		r.lines = append(r.lines, area)
	default:
		r.fills = append(r.fills, area)
	}
}

// thick is a straight line as the box it paints: as a path it has no thickness.
func (a panelArea) thick() panelArea {
	half := float64(a.width / 2)
	if a.box[3]-a.box[1] <= a.box[2]-a.box[0] {
		a.box[1], a.box[3] = a.box[1]-half, a.box[3]+half
	} else {
		a.box[0], a.box[2] = a.box[0]-half, a.box[2]+half
	}
	return a
}

// alongSides is whether the path is a box: along each of its four sides it runs straight for a good part, and its sides do not cross.
func (p *rulePath) alongSides() bool {
	box := placedBox(p.matrix, p.points)
	if !p.curved && !fillsBox(p.matrix, p.points, box) {
		return false
	}
	for side, edge := range box {
		axis := side % 2
		low, high := math.Inf(1), math.Inf(-1)
		for _, point := range p.points {
			if at := placed(p.matrix, point); math.Abs(at[axis]-edge) <= ruleAxisTol {
				low, high = min(low, at[1-axis]), max(high, at[1-axis])
			}
		}
		if high-low < panelSide*(box[3-axis]-box[1-axis]) {
			return false
		}
	}
	return true
}

// finish makes the page's boxes of what it painted.
func (r *panelReader) finish(page int64) {
	var panels []PagePanel
	inside := map[int]bool{}
	for at, area := range r.fills {
		if inside[at] {
			continue
		}
		if panel := r.filled(at, area, inside); panel.Fill != "" || panel.Line != "" {
			panels = append(panels, panel)
		}
	}
	for _, line := range slices.Concat(r.lines, r.fourLines()) {
		panels = framed(panels, line)
	}
	if panels = outermost(panels); page > 0 && len(panels) > 0 {
		if r.pages == nil {
			r.pages = map[int64][]PagePanel{}
		}
		r.pages[page] = panels
	}
	r.fills, r.lines, r.across, r.upright = nil, nil, nil, nil
}

// filled is the box a filled area draws. Another area painted on it, a little smaller at the left, the right and the foot, leaves of the first
// one only its edges, the frame, and above it the ground of a title (tcolorbox).
func (r *panelReader) filled(at int, area panelArea, inside map[int]bool) PagePanel {
	panel := PagePanel{Box: area.box, Fill: area.color}
	for next := at + 1; next < len(r.fills); next++ {
		body := r.fills[next]
		edge := body.box[0] - area.box[0]
		if edge < -panelTouch || edge > panelLine || math.Abs(area.box[2]-body.box[2]-edge) > panelTouch ||
			area.box[3]-body.box[3] < -panelTouch || area.box[3]-body.box[3] > panelLine || body.box[1] < area.box[1]-panelTouch {
			continue
		}
		inside[next] = true
		head := body.box[1] - area.box[1]
		if body.color != area.color {
			panel.Fill = body.color
			if edge > ruleAxisTol {
				panel.Line, panel.LineWidth = area.color, edge
			}
			if head > panelLine {
				panel.Title, panel.TitleFill = [4]float64{area.box[0], area.box[1], area.box[2], body.box[1]}, area.color
			}
		}
		break
	}
	for next := at + 1; next < len(r.fills) && panel.TitleFill == ""; next++ {
		if over := r.fills[next]; onUpperEdge(over.box, area.box) {
			inside[next] = true
			panel.Title, panel.TitleFill = over.box, over.color
		}
	}
	if panel.Fill == paperWhite {
		panel.Fill = ""
	}
	return panel
}

// onUpperEdge is whether a title's box stands across the upper edge of the box around the text.
func onUpperEdge(title, box [4]float64) bool {
	return title[0] >= box[0]-panelTouch && title[2] <= box[2]+panelTouch && title[1] < box[1] && title[3] > box[1] &&
		title[3]-title[1] <= panelTitle && title[3] < box[3]
}

// fourLines are the frames drawn as two lines across and two upright ones that join them.
func (r *panelReader) fourLines() []panelArea {
	var frames []panelArea
	edges := map[int]places{}
	for _, edge := range []int{0, 2} {
		edges[edge] = placesOf(len(r.upright), panelTouch, func(index int) float64 { return r.upright[index].box[edge] })
	}
	feet := placesOf(len(r.across), panelTouch+2*panelLine, func(index int) float64 { return r.across[index].box[3] })
	for _, top := range r.across {
		upright := func(edge int) *panelArea {
			for _, at := range edges[edge].near(top.box[edge]) {
				line := &r.upright[at]
				if math.Abs(line.box[edge]-top.box[edge]) <= panelTouch && line.box[1] <= top.box[3]+panelTouch && line.box[1] >= top.box[1]-panelTouch &&
					line.box[3]-line.box[1] >= panelHeight {
					return line
				}
			}
			return nil
		}
		left, right := upright(0), upright(2)
		if left == nil || right == nil || math.Abs(left.box[3]-right.box[3]) > panelTouch {
			continue
		}
		for _, at := range feet.near(left.box[3]) {
			foot := r.across[at]
			if math.Abs(foot.box[0]-top.box[0]) <= panelTouch && math.Abs(foot.box[2]-top.box[2]) <= panelTouch &&
				foot.box[3] >= left.box[3]-panelTouch && foot.box[1] <= left.box[3]+panelTouch && foot.box[1] > top.box[3] {
				frames = append(frames, panelArea{box: [4]float64{top.box[0], top.box[1], top.box[2], foot.box[3]}, color: top.color, width: top.box[3] - top.box[1]})
				break
			}
		}
	}
	return frames
}

// framed gives a frame drawn as a line to the ground it is around, or makes a box of it alone.
func framed(panels []PagePanel, line panelArea) []PagePanel {
	for at, panel := range panels {
		near := func(side int) bool { return math.Abs(panel.Box[side]-line.box[side]) <= panelLine }
		if panel.Line == "" && near(0) && near(1) && near(2) && near(3) {
			panels[at].Line, panels[at].LineWidth = line.color, line.width
			panels[at].Box = [4]float64{min(panel.Box[0], line.box[0]), min(panel.Box[1], line.box[1]), max(panel.Box[2], line.box[2]), max(panel.Box[3], line.box[3])}
			return panels
		}
	}
	if line.color == paperWhite {
		return panels
	}
	return append(panels, PagePanel{Box: line.box, Line: line.color, LineWidth: line.width})
}

// outermost leaves out the boxes inside another one.
func outermost(panels []PagePanel) []PagePanel {
	var kept []PagePanel
	for at, panel := range panels {
		holds := func(other PagePanel) bool {
			return other.Box != panel.Box && other.Box[0] <= panel.Box[0]+panelTouch && other.Box[1] <= panel.Box[1]+panelTouch &&
				other.Box[2] >= panel.Box[2]-panelTouch && other.Box[3] >= panel.Box[3]-panelTouch
		}
		if !slices.ContainsFunc(panels, holds) && !slices.ContainsFunc(panels[:at], func(other PagePanel) bool { return other.Box == panel.Box }) {
			kept = append(kept, panel)
		}
	}
	return kept
}

func (r *panelReader) merge(other *panelReader) {
	if r.pages == nil {
		r.pages = map[int64][]PagePanel{}
	}
	maps.Copy(r.pages, other.pages)
}
