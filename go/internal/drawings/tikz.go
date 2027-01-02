package drawings

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	// onPath is how near to a path its label's point stands, and onBorder how near an arrow ends to the border of its object.
	onPath   = 1.0
	onBorder = 8.0
	atBorder = 2.0 // in a picture without a matrix, where TikZ cuts a line at the border itself
)

// shifted begins the names of the points at the border of an object where tikz-cd starts and ends an arrow with shift left.
const shifted = "tikzcd@node"

// cellName is a cell of a matrix, as TikZ and tikz-cd name it.
var cellName = regexp.MustCompile(`^(.*)-(\d+)-(\d+)$`)

// tikzReader sorts out the nodes of a picture: each is an object, a label of a path, or the frame of a matrix.
type tikzReader struct {
	record *Record
	frames map[string]bool // the names of the matrices
	used   map[int]bool
	nodes  []int // the node of each object
	empty  []int // nodes and coordinates with a name and without words
	found  *diagram
}

// tikzDiagram reads a picture of tikz-cd, or of TikZ with its objects in a matrix or in nodes that have names.
func tikzDiagram(record *Record) (*diagram, error) {
	reader := &tikzReader{record: record, frames: map[string]bool{}, used: map[int]bool{}, found: &diagram{}}
	for _, node := range record.Nodes {
		if cell := cellName.FindStringSubmatch(node.Name); cell != nil && reader.isNode(cell[1]) {
			reader.frames[cell[1]] = true
		}
		if node.Faint && !blank(node.Words) {
			return nil, errors.New("words are there that nobody sees")
		}
	}
	if len(reader.frames) > 1 {
		return nil, errNoDiagram
	}
	reader.found.free = len(reader.frames) == 0
	if err := reader.objects(); err != nil {
		return nil, err
	}
	if reader.moved() {
		return nil, errors.New("an arrow is moved as far as the next object")
	}
	if err := reader.paths(); err != nil {
		return nil, err
	}
	if reader.found.free && reader.alone() {
		return nil, errors.New("an object is joined to nothing")
	}
	return reader.found, reader.leftover()
}

// moved tells that the driver moves an arrow so far that it may stand at other objects than recorded.
func (r *tikzReader) moved() bool {
	near := math.Inf(1)
	for one, object := range r.found.objects {
		for _, other := range r.found.objects[one+1:] {
			near = math.Min(near, distance(object.at, other.at))
		}
	}
	return r.record.Shift*2 >= near
}

// isCell tells that a node is a cell of the matrix; a label may have such a name too.
func (r *tikzReader) isCell(name string) bool {
	cell := cellName.FindStringSubmatch(name)
	return cell != nil && r.frames[cell[1]]
}

// alone tells that no arrow touches some object: among free nodes that is a caption, a sign between two pictures or the like.
func (r *tikzReader) alone() bool {
	touched := map[int]bool{}
	for _, joined := range r.found.joins {
		touched[joined.from], touched[joined.to] = true, true
	}
	return len(touched) < len(r.found.objects)
}

func (r *tikzReader) isNode(name string) bool {
	return slices.ContainsFunc(r.record.Nodes, func(node Node) bool { return node.Name == name })
}

// objects takes the cells of the matrix that hold words, or without a matrix the nodes with a name.
func (r *tikzReader) objects() error {
	for _, node := range r.record.Nodes {
		if strings.Contains(node.Shape, " split") || strings.Contains(node.Shape, "solidus") {
			return errors.New("a node has several parts")
		}
	}
	for index, node := range r.record.Nodes {
		if node.Name != "" && !strings.HasPrefix(node.Name, shifted) && node.Centre != nil && blank(node.Words) && !r.frames[node.Name] && !r.isCell(node.Name) {
			r.empty = append(r.empty, index)
		}
		if r.frames[node.Name] || node.Shape == "coordinate" {
			r.used[index] = true
			continue
		}
		if node.Name == "" || node.Centre == nil || !r.found.free && !r.isCell(node.Name) {
			continue
		}
		r.used[index] = true
		if blank(node.Words) {
			if r.found.free {
				return errors.New("a node holds no words")
			}
			continue
		}
		r.nodes = append(r.nodes, index)
		r.found.objects = append(r.found.objects, object{words: node.Words, at: *node.Centre, look: lookOf(&node)})
	}
	if r.found.free {
		return r.apart()
	}
	return nil
}

// apart refuses nodes that are no objects side by side: a frame around others, a picture in a node.
func (r *tikzReader) apart() error {
	if len(r.nodes) < 2 {
		return errNoDiagram
	}
	for one, index := range r.nodes {
		for other := range r.nodes {
			if one != other && borderDistance(&r.record.Nodes[index], r.found.objects[other].at) == 0 {
				return errors.New("a node stands around another one")
			}
		}
	}
	return nil
}

// maxShort is the gap an arrow may leave before its object, in points.
const maxShort = 8

func (r *tikzReader) paths() error {
	before := 0
	for index := range r.record.Paths {
		path := &r.record.Paths[index]
		if path.Extra == "pre" && path.First == "" && path.Last == "" && colourName(path.Stroke) == "white" {
			continue // the white band of an arrow that crosses over another
		}
		if path.After < before || path.After > len(r.record.Nodes) {
			return errors.New("the record is damaged")
		}
		if path.Extra != "" || path.Marked {
			return errors.New("something is painted on an arrow")
		}
		start, end := gap(path.First), gap(path.Last)
		path.Short[0], path.Short[1] = path.Short[0]+start, path.Short[1]+end
		if max(path.Short[0], path.Short[1]) > maxShort {
			return errors.New("an arrow is drawn shorter than it goes")
		}
		first := before
		before = path.After
		if path.Faint {
			continue // it only keeps a place
		}
		pieces := path.pieces()
		if r.shared(pieces, first) {
			return errors.New("a label stands where two lines cross")
		}
		for at := range pieces {
			if err := r.piece(&pieces[at], first); err != nil {
				return err
			}
		}
	}
	return nil
}

// shared tells that a label stands on more than one line of a path: which of them it names is not known.
func (r *tikzReader) shared(pieces []Path, first int) bool {
	if len(pieces) < 2 {
		return false
	}
	for index := first; index < pieces[0].After && index < len(r.record.Nodes); index++ {
		node, on := &r.record.Nodes[index], 0
		for at := range pieces {
			if node.Name == "" && !r.used[index] && !blank(node.Words) && pieces[at].near(node.At) {
				on++
			}
		}
		if on > 1 {
			return true
		}
	}
	return false
}

// through tells that a line goes over an object between its ends: it may join that one too.
func (r *tikzReader) through(path *Path, from, to int) bool {
	points := path.flat()
	for object, index := range r.nodes {
		if object == from || object == to {
			continue
		}
		if path.near(r.found.objects[object].at) || slices.ContainsFunc(points, func(at Point) bool { return borderDistance(&r.record.Nodes[index], at) == 0 }) {
			return true
		}
	}
	return false
}

// piece reads one unbroken line of a path with the labels that stand on it.
func (r *tikzReader) piece(path *Path, before int) error {
	labels := r.labels(path, before)
	if !strings.Contains(path.How, "draw") {
		if len(labels) > 0 || strings.Contains(path.How, "fill") {
			return errors.New("something stands where no arrow is drawn")
		}
		return nil
	}
	if r.found.free && len(path.Parts) > waveParts {
		return errors.New("a line is drawn with many bends")
	}
	drawn, err := tikzStyle(path)
	if err != nil {
		return err
	}
	from, to := r.nodeAt(path.Parts[0].At), r.nodeAt(path.Parts[len(path.Parts)-1].At)
	if from < 0 || to < 0 || path.Parts[len(path.Parts)-1].Kind == "closepath" {
		return errLooseEnd
	}
	if r.nearest(path.Parts[0].At) != from || r.nearest(path.Parts[len(path.Parts)-1].At) != to {
		return errLooseEnd
	}
	if r.nearest(path.turned().back(path.Short[0])) != from || r.nearest(path.back(path.Short[1])) != to {
		return errors.New("an arrow is drawn shorter than it goes")
	}
	if r.through(path, from, to) {
		return errors.New("a line goes through an object")
	}
	r.found.joins = append(r.found.joins, join{from: from, to: to, style: drawn, labels: labels, colour: path.Stroke, width: path.Width})
	return nil
}

// pieces parts a path where it lifts the pen: (a) -- (b) -- (c) joins three nodes with two lines. Arrow tips stand on the last one only.
func (p *Path) pieces() []Path {
	var pieces []Path
	for _, part := range p.Parts {
		if part.Kind == "moveto" || len(pieces) == 0 {
			if count := len(pieces); count > 0 && len(pieces[count-1].Parts) == 1 {
				pieces = pieces[:count-1]
			}
			piece := *p
			piece.Parts, piece.First, piece.Last = nil, "", ""
			pieces = append(pieces, piece)
		}
		last := &pieces[len(pieces)-1]
		last.Parts = append(last.Parts, part)
	}
	if count := len(pieces); count > 1 && len(pieces[count-1].Parts) == 1 {
		pieces = pieces[:count-1]
	}
	if count := len(pieces); count > 0 {
		pieces[count-1].First, pieces[count-1].Last = p.First, p.Last
	}
	return pieces
}

// labels takes the nodes that were set while a path was built and stand on it.
func (r *tikzReader) labels(path *Path, before int) [][]Piece {
	var labels [][]Piece
	for index := before; index < path.After && index < len(r.record.Nodes); index++ {
		node := &r.record.Nodes[index]
		if r.used[index] || node.Name != "" || !path.near(node.At) {
			continue
		}
		r.used[index] = true
		if !blank(node.Words) {
			labels = append(labels, node.Words)
		}
	}
	return labels
}

func (r *tikzReader) leftover() error {
	for index, node := range r.record.Nodes {
		if !r.used[index] && !blank(node.Words) {
			return errors.New("words stand beside the objects and the arrows")
		}
	}
	return nil
}

// nodeAt is the object at whose border a path ends, -1 when it is none.
func (r *tikzReader) nodeAt(at Point) int {
	best, near := -1, onBorder
	if r.found.free {
		near = atBorder
	}
	for object, index := range r.nodes {
		if far := borderDistance(&r.record.Nodes[index], at); far < near {
			best, near = object, far
		}
	}
	return best
}

// nearest is the object whose border is nearest to a point, -1 when an empty node with a name stands there: an arrow that starts in the
// middle of another one starts at such a node, whatever object is near.
func (r *tikzReader) nearest(at Point) int {
	best, near := -1, math.Inf(1)
	for object, index := range r.nodes {
		if far := borderDistance(&r.record.Nodes[index], at); far < near {
			best, near = object, far
		}
	}
	for _, index := range r.empty {
		if far := borderDistance(&r.record.Nodes[index], at); far < near && far < atBorder {
			return -1
		}
	}
	return best
}

// borderDistance is 0 inside the node.
func borderDistance(node *Node, at Point) float64 {
	near, inside := math.Inf(1), false
	for index, corner := range node.Border {
		next := node.Border[(index+1)%len(node.Border)]
		near = math.Min(near, segmentDistance(corner, next, at))
		if (corner[1] > at[1]) != (next[1] > at[1]) && at[0] < corner[0]+float64((next[0]-corner[0])*(at[1]-corner[1]))/(next[1]-corner[1]) {
			inside = !inside
		}
	}
	if inside {
		return 0
	}
	return near
}

// near tells whether a point stands on the path.
func (p *Path) near(at Point) bool {
	points := p.flat()
	for index := 1; index < len(points); index++ {
		if segmentDistance(points[index-1], points[index], at) < onPath {
			return true
		}
	}
	return false
}

// curveSteps is how many straight pieces stand for one curve.
const curveSteps = 24

// flat is the path as straight pieces.
func (p *Path) flat() []Point {
	var points []Point
	for index := 0; index < len(p.Parts); index++ {
		part := p.Parts[index]
		if !strings.HasPrefix(part.Kind, "curvetosupporta") || index+2 >= len(p.Parts) || len(points) == 0 {
			points = append(points, part.At)
			continue
		}
		start, second, end := points[len(points)-1], p.Parts[index+1].At, p.Parts[index+2].At
		for step := 1; step <= curveSteps; step++ {
			points = append(points, bezier(start, part.At, second, end, float64(step)/curveSteps))
		}
		index += 2
	}
	return points
}

// back is the point a path reaches when it ends by so much earlier.
func (p *Path) back(by float64) Point {
	points := p.flat()
	for index := len(points) - 1; index > 0; index-- {
		end, before := points[index], points[index-1]
		if length := distance(before, end); length > by && length > 0 {
			along := by / length
			return Point{end[0] + float64((before[0]-end[0])*along), end[1] + float64((before[1]-end[1])*along)}
		}
		by -= distance(before, end)
	}
	return points[0]
}

// turned is the path from its end to its beginning, its curves as straight pieces.
func (p *Path) turned() *Path {
	points := p.flat()
	slices.Reverse(points)
	turned := &Path{Parts: make([]Part, len(points))}
	for index, at := range points {
		turned.Parts[index] = Part{Kind: "lineto", At: at}
	}
	return turned
}

func bezier(a, b, c, d Point, t float64) Point {
	var at Point
	for axis := range at {
		u := 1 - t
		at[axis] = float64(float64(u*u*u)*a[axis]) + float64(float64(3*u*u*t)*b[axis]) + float64(float64(3*u*t*t)*c[axis]) + float64(float64(t*t*t)*d[axis])
	}
	return at
}

func segmentDistance(a, b, at Point) float64 {
	length := distance(a, b)
	if length == 0 {
		return distance(a, at)
	}
	across, up := (b[0]-a[0])/length, (b[1]-a[1])/length
	along := float64((at[0]-a[0])*across) + float64((at[1]-a[1])*up)
	along = math.Max(0, math.Min(length, along))
	return distance(Point{a[0] + float64(along*across), a[1] + float64(along*up)}, at)
}

// waveParts is the number of parts above which an arrow of a commutative diagram is a wave.
const waveParts = 12

// tikzStyle reads how a path is drawn; only the arrow tips tikz-cd knows have a meaning.
func tikzStyle(path *Path) (style, error) {
	drawn := style{double: path.Inner > 0}
	if path.Dash != "" {
		drawn.line = "dashed"
		first, _, _ := strings.Cut(path.Dash, ",")
		if on, err := strconv.ParseFloat(strings.TrimSuffix(first, "pt"), 64); err == nil && on <= 1 {
			drawn.line = "dotted"
		}
	}
	if len(path.Parts) > waveParts {
		drawn.line = "wavy"
	}
	if oddTip(path.First) || oddTip(path.Last) {
		return drawn, errors.New("an arrow head is turned, halved or one of several")
	}
	if aside(path.First) || aside(path.Last) {
		return drawn, errors.New("a line ends in a mark that is no arrow head")
	}
	start, end := tipName(path.First), tipName(path.Last)
	if plainTip(start) {
		start = ">"
	}
	if plainTip(end) {
		end = ">"
	}
	switch {
	case start == "" || start == "tikzcd cap" || start == "tikzcd implies cap":
	case strings.HasSuffix(start, "hook"):
		drawn.hooked = true
	case start == "tikzcd bar" || start == "tikzcd implies bar":
		drawn.barred = true
	case start == "tikzcd to" || start == ">" || start == "tikzcd implies":
		drawn.back = 1
	case start == "tikzcd to reversed":
		drawn.tailed = true
	default:
		return drawn, fmt.Errorf("the tail %q of an arrow is not known", start)
	}
	switch end {
	case "", "tikzcd cap", "tikzcd implies cap":
	case "tikzcd to", ">", "tikzcd implies":
		drawn.heads = 1
	case "tikzcd double to":
		drawn.heads = 2
	default:
		return drawn, fmt.Errorf("the head %q of an arrow is not known", end)
	}
	return drawn, nil
}

// oddTip tells that the options of a tip change what it means, or that there is more than one.
func oddTip(tip string) bool {
	if name := tipName(tip); strings.HasPrefix(name, "tikzcd") && name != "tikzcd to" {
		// Of tikz-cd's own tips only the plain one is what the author made of it (arrow style=tikz); the others are known by name.
		tip, _, _ = strings.Cut(tip, " = ")
	}
	return strings.Contains(tip, "arrowreversed") || strings.Contains(tip, "harpoon") || strings.Contains(tip, "swap") || slices.ContainsFunc(strings.Split(tip, " = "), func(said string) bool {
		return strings.Count(said, `\pgf@arrow@handle`) > 1
	})
}

// aside tells that an arrow head of the author's (>=...) is a circle, a bar or the like, which points nowhere.
func aside(tip string) bool {
	if name := tipName(tip); name != "tikzcd to" && !plainTip(name) && name != ">" && name != "<" {
		return false // a mark with a name of its own is known by that, or refused
	}
	handles := tipHandle.FindAllStringSubmatch(tip, -1)
	return len(handles) > 0 && !plainTip(handles[len(handles)-1][1])
}

var tipGap = regexp.MustCompile(`\\pgfarrowslinewidthdependent \{(-?[\d.]+)pt\}\{[^{}]*\}\{[^{}]*\}\\pgfarrowsep`)

// gap is how far before the end of its path an arrow head stands (Stealth[sep=...]).
func gap(tip string) float64 {
	if strings.HasPrefix(tipName(tip), "tikzcd") && tipName(tip) != "tikzcd to" || !strings.Contains(tip, `\pgfarrowsep`) {
		return 0
	}
	found := tipGap.FindStringSubmatch(tip)
	if found == nil {
		return math.Inf(1)
	}
	by, _ := strconv.ParseFloat(found[1], 64)
	return by
}

var angled = regexp.MustCompile(`^(angle|triangle) \d+$`)

// plainTip tells that a tip is one of TikZ's arrow heads, whatever its look.
func plainTip(name string) bool {
	return angled.MatchString(name) || slices.Contains([]string{"Latex", "latex", "latex'", "Stealth", "stealth", "stealth'", "Triangle", "to", "To", "Implies", "implies",
		"Computer Modern Rightarrow"}, name)
}

var tipHandle = regexp.MustCompile(`\\pgf@arrow@handle \{([^{}]*)\}`)

var tipMeans = regexp.MustCompile(`\\pgf@ar@means@(.*?) ?\}`)

// tipName is the name of a recorded arrow tip.
func tipName(tip string) string {
	if name := tipMeans.FindStringSubmatch(tip); name != nil {
		return name[1]
	}
	if name := tipHandle.FindStringSubmatch(tip); name != nil {
		return name[1]
	}
	return tip
}
