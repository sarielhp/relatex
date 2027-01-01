package pdfpaint

import (
	"maps"
	"math"
	"slices"
)

// HorizontalRule is a thin horizontal rule painted in the ordinary PDF, in bp with y downward
// from the top-left corner of the page. Like LineInks and LeadingWhite it is a witness kept in
// memory during conversion, out of the document's paint proof.
type HorizontalRule struct {
	Left, Top, Right, Bottom float64
}

const (
	ruleMaxThicknessBP = 1.55
	ruleMinWidthBP     = 39.5
	ruleAxisTol        = 0.05
	ruleTouchTol       = 2.5
	pathKindClip       = 1
	pathKindFill       = 2
	pathKindStroke     = 3
)

type rulePath struct {
	kind     int
	stroke   float64
	color    string
	depth    int
	matrix   []float64
	points   [][2]float64
	curved   bool
	subpaths int
}

// pageClip is a clip's box; one that is no box itself, for it has a hole or is a circle, makes no box of what is painted in it.
type pageClip struct {
	box    [4]float64
	uneven bool
}

// pageRulesReader collects standalone thin horizontal rules per page from a mutool trace,
// excluding rules that touch a vertical rule/frame or lie on/inside a coloured box.
type pageRulesReader struct {
	pages      map[int64][]HorizontalRule
	page       int64
	media      [4]float64
	clips      []pageClip
	path       *rulePath
	candidates []HorizontalRule
	frames     [][4]float64
	fills      [][4]float64
	panels     panelReader
}

func (r *pageRulesReader) visit(name string, attrs map[string]string, open []*node) {
	if r.path != nil && len(open) >= r.path.depth {
		r.path.addElement(name, attrs)
		return
	}
	r.closePath()
	switch name {
	case "page":
		r.finishPage()
		r.page = toInt(attrs["number"])
		r.media = pageBox(attrs)
		r.clips, r.candidates, r.frames, r.fills = nil, nil, nil, nil
	case "clip_path":
		r.path = &rulePath{kind: pathKindClip, depth: len(open) + 1, matrix: numbers(attrs["transform"])}
	case "fill_path":
		color, _ := canvasColor(attrs)
		r.path = &rulePath{kind: pathKindFill, color: color, depth: len(open) + 1, matrix: numbers(attrs["transform"])}
	case "stroke_path":
		color, _ := canvasColor(attrs)
		r.path = &rulePath{kind: pathKindStroke, stroke: number(attrs["linewidth"]), color: color, depth: len(open) + 1, matrix: numbers(attrs["transform"])}
	case "clip_image_mask":
		r.clips = append(r.clips, pageClip{box: unitBox(numbers(attrs["transform"]))})
	case "clip_text", "clip_stroke_path", "clip_stroke_text":
		r.clips = append(r.clips, pageClip{box: r.media})
	case "pop_clip":
		if len(r.clips) > 0 {
			r.clips = r.clips[:len(r.clips)-1]
		}
	}
}

func (p *rulePath) addElement(name string, attrs map[string]string) {
	switch name {
	case "moveto":
		p.subpaths++
		p.points = append(p.points, [2]float64{number(attrs["x"]), number(attrs["y"])})
	case "lineto":
		p.points = append(p.points, [2]float64{number(attrs["x"]), number(attrs["y"])})
	case "closepath":
	default:
		p.curved = true
		for _, suffix := range []string{"", "1", "2", "3"} {
			if x, ok := attrs["x"+suffix]; ok {
				p.points = append(p.points, [2]float64{number(x), number(attrs["y"+suffix])})
			}
		}
	}
}

func (r *pageRulesReader) finish() {
	r.closePath()
	r.finishPage()
}

func (r *pageRulesReader) merge(other *pageRulesReader) {
	if r.pages == nil {
		r.pages = map[int64][]HorizontalRule{}
	}
	maps.Copy(r.pages, other.pages)
	r.panels.merge(&other.panels)
}

func (r *pageRulesReader) closePath() {
	p := r.path
	r.path = nil
	if p == nil || len(p.points) == 0 || len(p.matrix) != 6 {
		return
	}
	box := placedBox(p.matrix, p.points)
	if p.kind == pathKindClip {
		r.clips = append(r.clips, pageClip{box: box, uneven: p.subpaths != 1 || !p.alongSides()})
		return
	}
	if !slices.ContainsFunc(r.clips, func(clip pageClip) bool { return clip.uneven }) {
		r.panels.add(p, r.clipped(box), r.media)
	}
	if p.color == "" || p.color == paperWhite {
		return
	}
	if p.kind == pathKindStroke {
		r.recordStroke(p, box)
		return
	}
	r.recordFill(p, box)
}

func (r *pageRulesReader) recordStroke(p *rulePath, box [4]float64) {
	w, h := box[2]-box[0], box[3]-box[1]
	simple := !p.curved && p.subpaths == 1 && len(p.points) >= 2 && len(p.points) <= 3 && p.stroke > 0
	if simple && h <= ruleAxisTol {
		half := float64(p.stroke * strokeScale(p.matrix, true) / 2)
		c := r.clipped([4]float64{box[0], box[1] - half, box[2], box[3] + half})
		if cw, ch := c[2]-c[0], c[3]-c[1]; ch > 0 && ch <= ruleMaxThicknessBP && cw >= ruleMinWidthBP {
			r.candidates = append(r.candidates, HorizontalRule{Left: c[0], Top: c[1], Right: c[2], Bottom: c[3]})
		}
		return
	}
	if simple && w <= ruleAxisTol {
		half := float64(p.stroke * strokeScale(p.matrix, false) / 2)
		c := r.clipped([4]float64{box[0] - half, box[1], box[2] + half, box[3]})
		if cw, ch := c[2]-c[0], c[3]-c[1]; cw > 0 && cw <= 2.5 && ch >= 4.0 {
			r.frames = append(r.frames, c)
		}
		return
	}
	if w >= 10 && h >= 4 {
		c := r.clipped(box)
		if c[2]-c[0] >= 10 && c[3]-c[1] >= 4 {
			r.frames = append(r.frames, c)
		}
	}
}

func (r *pageRulesReader) recordFill(p *rulePath, box [4]float64) {
	c := r.clipped(box)
	cw, ch := c[2]-c[0], c[3]-c[1]
	if cw <= 0 || ch <= 0 || coversMedia(c, r.media) {
		return
	}
	rect := !p.curved && p.subpaths == 1 && len(p.points) >= 4 && len(p.points) <= 5 && axisAlignedRect(p.matrix, p.points, box)
	switch {
	case rect && ch <= ruleMaxThicknessBP && cw >= ruleMinWidthBP:
		r.candidates = append(r.candidates, HorizontalRule{Left: c[0], Top: c[1], Right: c[2], Bottom: c[3]})
	case rect && cw <= 2.5 && ch >= 4.0:
		r.frames = append(r.frames, c)
	case cw >= 20 && ch >= 4.0:
		r.fills = append(r.fills, c)
	}
}

func (r *pageRulesReader) clipped(box [4]float64) [4]float64 {
	for _, clip := range r.clips {
		box[0] = max(box[0], clip.box[0])
		box[1] = max(box[1], clip.box[1])
		box[2] = min(box[2], clip.box[2])
		box[3] = min(box[3], clip.box[3])
	}
	return box
}

func (r *pageRulesReader) finishPage() {
	r.panels.finish(r.page)
	if r.page <= 0 || len(r.candidates) == 0 {
		return
	}
	var kept []HorizontalRule
	touches := touching(r.frames)
	for _, cand := range r.candidates {
		if touches(cand) || insideAny(cand, r.fills) {
			continue
		}
		kept = append(kept, cand)
	}
	if len(kept) == 0 {
		return
	}
	if r.pages == nil {
		r.pages = map[int64][]HorizontalRule{}
	}
	r.pages[r.page] = kept
}

func strokeScale(m []float64, horizontal bool) float64 {
	s := math.Hypot(m[2], m[3])
	if !horizontal {
		s = math.Hypot(m[0], m[1])
	}
	if s == 0 {
		return math.Hypot(m[0], m[1])
	}
	return s
}

func axisAlignedRect(matrix []float64, points [][2]float64, box [4]float64) bool {
	for _, point := range points {
		at := placed(matrix, point)
		xOK := math.Abs(at[0]-box[0]) <= ruleAxisTol || math.Abs(at[0]-box[2]) <= ruleAxisTol
		yOK := math.Abs(at[1]-box[1]) <= ruleAxisTol || math.Abs(at[1]-box[3]) <= ruleAxisTol
		if !xOK || !yOK {
			return false
		}
	}
	return true
}

func coversMedia(box, media [4]float64) bool {
	if math.IsInf(media[0], 0) || math.IsInf(media[2], 0) {
		return false
	}
	return box[0] <= media[0]+canvasTolerance && box[1] <= media[1]+canvasTolerance &&
		box[2] >= media[2]-canvasTolerance && box[3] >= media[3]-canvasTolerance
}

// touching tells of a rule whether it touches one of the frames: an upright line at either end, or a box around it.
func touching(frames [][4]float64) func(HorizontalRule) bool {
	var upright, wide [][4]float64
	for _, frame := range frames {
		if frame[2]-frame[0] <= 2.5 {
			upright = append(upright, frame)
		} else {
			wide = append(wide, frame)
		}
	}
	middle := func(index int) float64 { return float64((upright[index][0] + upright[index][2]) / 2) }
	beside := func(rule HorizontalRule, frame [4]float64) bool {
		return rule.Bottom >= frame[1]-ruleTouchTol && rule.Top <= frame[3]+ruleTouchTol
	}
	lines := placesOf(len(upright), ruleTouchTol, middle)
	return func(rule HorizontalRule) bool {
		for _, end := range []float64{rule.Left, rule.Right} {
			if slices.ContainsFunc(lines.near(end), func(index int) bool {
				return beside(rule, upright[index]) && math.Abs(middle(index)-end) <= ruleTouchTol
			}) {
				return true
			}
		}
		return slices.ContainsFunc(wide, func(frame [4]float64) bool {
			return beside(rule, frame) && rule.Left >= frame[0]-ruleTouchTol && rule.Right <= frame[2]+ruleTouchTol
		})
	}
}

func insideAny(rule HorizontalRule, fills [][4]float64) bool {
	return slices.ContainsFunc(fills, func(f [4]float64) bool {
		return rule.Left >= f[0]-ruleTouchTol && rule.Right <= f[2]+ruleTouchTol &&
			rule.Top >= f[1]-ruleTouchTol && rule.Bottom <= f[3]+ruleTouchTol
	})
}
