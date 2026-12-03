package figscan

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

const (
	// minRun is the fewest alike siblings that collapse into one node.
	minRun = 3
	// maxMembers is the most member positions a collapsed node keeps.
	maxMembers = 40
	// smallShape is the largest extent (normalized units) of a shape that groups like a mark.
	smallShape = 3.0
	// markStep is the resolution of a loose run's outline in normalized units.
	markStep = 0.5
	// markGrid is the number of grid points along each side of the largest small shape.
	markGrid = int(smallShape/markStep) + 1
	// maxMarkParts is the most parts a small shape that groups like a mark may have (a ring is two
	// circles, a cross two strokes, an asterisk three or four).
	maxMarkParts = 4
	// maxSeries is the most colours alike shapes may come in and still be one run per colour (the
	// series of a plot); in more, they are one run (a colour-mapped scatter).
	maxSeries = 12
	// shownColours is how many colours a run in several colours names.
	shownColours = 4
)

// collapse replaces, at every level, the alike siblings (same kind, shape, size and style; marks
// and small closed shapes such as dots and little squares) by one node standing for all of them,
// placed where the first was. Loose, it also groups small open shapes and shapes of a few parts
// (one-point dots, crosses, ticks, rings), and alike shapes in more than maxSeries colours form one
// run whatever their colour (a colour-mapped scatter): for a figure still over the size rule's
// budget, where a run says more than the shapes the rule would leave out. Fewer than minRun alike
// siblings stay as they are.
func collapse(nodes []*Node, loose bool) []*Node {
	for _, n := range nodes {
		if n.Kind == KindGroup {
			n.Children = collapse(n.Children, loose)
		}
	}
	nodes = mergeRepeats(nodes)
	keys := runKeys(nodes, loose)
	runs := map[string][]*Node{}
	for _, n := range nodes {
		if key := keys[n]; key != "" {
			runs[key] = append(runs[key], n)
		}
	}
	var out []*Node
	for _, n := range nodes {
		key := keys[n]
		members := runs[key]
		switch {
		case key == "" || len(members) < minRun:
			out = append(out, n)
		case members[0] == n:
			out = append(out, collapsed(members))
		}
	}
	return out
}

// runKeys is each node's run: its signature, or, loose, its signature without colour when alike
// shapes come in more than maxSeries colours.
func runKeys(nodes []*Node, loose bool) map[*Node]string {
	keys := map[*Node]string{}
	colours := map[string]*runColours{}
	for _, n := range nodes {
		key := signature(n, loose)
		if key == "" {
			continue
		}
		keys[n] = key
		if loose {
			if colours[key] == nil {
				colours[key] = newRunColours()
			}
			colours[key].add(n.Stroke, n.Fill)
		}
	}
	for n, key := range keys {
		if loose && max(len(colours[key].stroke), len(colours[key].fill)) > maxSeries {
			continue
		}
		keys[n] = n.Stroke + "|" + n.Fill + "|" + key
	}
	return keys
}

// runColours tracks which paints vary independently on a run.
type runColours struct {
	stroke, fill map[string]bool
}

func newRunColours() *runColours {
	return &runColours{map[string]bool{}, map[string]bool{}}
}

func (c *runColours) add(stroke, fill string) {
	c.stroke[stroke], c.fill[fill] = true, true
}

// mergeRepeats folds siblings that draw exactly the same thing (Ipe files often stack copies) into
// the first, counting the copies in Repeats.
func mergeRepeats(nodes []*Node) []*Node {
	first := map[string]*Node{}
	var out []*Node
	for _, n := range nodes {
		if n.Kind == KindGroup || n.Kind == KindText {
			out = append(out, n)
			continue
		}
		bare := *n
		bare.Layer = ""
		data, err := json.Marshal(&bare)
		if err != nil {
			// An unmarshalable node (a non-finite coordinate) cannot match another: keep it.
			out = append(out, n)
			continue
		}
		key := string(data) + curveIdentity(n.Parts)
		if earlier, ok := first[key]; ok {
			earlier.Repeats = max(earlier.Repeats, 1) + 1
			continue
		}
		first[key] = n
		out = append(out, n)
	}
	return out
}

// curveIdentity distinguishes traced cubics with the same printed vertices before grouping.
// Two such paths can bend in opposite directions between identical endpoints.
func curveIdentity(parts []Part) string {
	var key strings.Builder
	for i, p := range parts {
		if p.Shape != ShapeCurve || p.geometry == nil {
			continue
		}
		fmt.Fprintf(&key, "|%d:", i)
		for _, q := range p.geometry.points {
			fmt.Fprintf(&key, "%g,%g|", round1(q[0]), round1(q[1]))
		}
	}
	return key.String()
}

// signature is what siblings share apart from colour, or "" for a shape that never collapses.
// Small open and multipart shapes only collapse loose.
func signature(n *Node, loose bool) string {
	style := fmt.Sprintf("%t|%t|%g|%s|%g", n.Stroke != "", n.Fill != "", n.Pen, n.Dash, n.Opacity)
	if n.Kind == KindMark {
		return "mark|" + n.Shape + "|" + n.Size + "|" + style
	}
	if !loose && (len(n.Parts) != 1 || !n.Parts[0].Closed) {
		return ""
	}
	if shape := smallShapeKey(n, loose); shape != "" {
		return shape + "|" + style
	}
	return ""
}

// smallShapeKey compares a strict run by shape and size. A loose run also needs matching
// outlines relative to the whole shape's bounds, including multipart offsets.
func smallShapeKey(n *Node, loose bool) string {
	if n.Kind != KindPath || len(n.Parts) == 0 || len(n.Parts) > maxMarkParts || n.Arrows != "" {
		return ""
	}
	if !loose {
		p := n.Parts[0]
		points := outline(p)
		if len(points) == 0 {
			return ""
		}
		b := extent(points)
		if size(b) > smallShape {
			return ""
		}
		return fmt.Sprintf("small|%s|%.0f|%.0f", p.Shape, (b[2]-b[0])*2, (b[3]-b[1])*2)
	}
	box, ok := pathBounds(n.Parts)
	if !ok || size(box) > smallShape {
		return ""
	}
	var key strings.Builder
	key.WriteString("small|")
	for _, p := range n.Parts {
		fmt.Fprintf(&key, "%s|%t|%x|", p.Shape, p.Closed, outlineCells(p, box))
	}
	return key.String()
}

// outlineCells draws a part on the whole mark's half-unit grid (7 by 7).
// Retracing a line, reversing it or starting a loop at another vertex visits the same cells.
func outlineCells(p Part, box [4]float64) uint64 {
	var points []Point
	if p.geometry != nil {
		points = p.geometry.points
	} else {
		points = outline(p)
	}
	gridPoint := func(q Point) Point {
		return Point{math.Round((q[0] - box[0]) / markStep), math.Round((q[1] - box[1]) / markStep)}
	}
	first := gridPoint(points[0])
	prev := first
	cells := uint64(1) << (int(first[1])*markGrid + int(first[0]))
	draw := func(next Point) {
		dx, dy := next[0]-prev[0], next[1]-prev[1]
		steps := int(max(math.Abs(dx), math.Abs(dy)))
		for i := 1; i <= steps; i++ {
			x := int(math.Round(prev[0] + dx*float64(i)/float64(steps)))
			y := int(math.Round(prev[1] + dy*float64(i)/float64(steps)))
			cells |= 1 << (y*markGrid + x)
		}
		prev = next
	}
	for _, q := range points[1:] {
		draw(gridPoint(q))
	}
	if p.Closed {
		draw(first)
	}
	return cells
}

func pathBounds(parts []Part) ([4]float64, bool) {
	var box [4]float64
	for i, p := range parts {
		b, ok := partBounds(p)
		if !ok {
			return box, false
		}
		if i == 0 {
			box = b
		} else {
			box = unionBounds(box, b)
		}
	}
	return box, len(parts) > 0
}

// runShape names a run's member: "small polygon", "small dot" (a stroke of one point, drawn by
// the pen's cap), "small segment", "small open polyline", "small 2-part mark".
func runShape(n *Node) string {
	switch {
	case n.Kind != KindPath:
		return n.Shape
	case len(n.Parts) > 1:
		return fmt.Sprintf("small %d-part mark", len(n.Parts))
	case n.Parts[0].Closed:
		return "small " + n.Parts[0].Shape
	case len(n.Parts[0].Points) == 1:
		return "small dot"
	case n.Parts[0].Shape == ShapePolyline && len(n.Parts[0].Points) == 2:
		return "small segment"
	}
	return "small open " + n.Parts[0].Shape
}

// collapsed is one node for alike members: their count, positions and extent.
func collapsed(members []*Node) *Node {
	first := members[0]
	node := &Node{Kind: KindGroup, Layer: first.Layer, Shape: runShape(first), Style: first.Style, Size: first.Size}
	if copies := uniformCopies(members); copies > 1 {
		node.Copies = copies
	}
	for _, m := range members {
		weight := max(m.Repeats, 1)
		if node.Copies > 1 {
			weight = 1
		}
		node.painted = append(node.painted, runMember{center(m), weight, m.Stroke, m.Fill, m.contrast, m.fillShade})
	}
	node.recount()
	return node
}

// runMember keeps the paint and multiplicity at a position through page and legend clipping.
type runMember struct {
	point               Point
	weight              int
	stroke, fill        string
	contrast, fillShade float64
}

// recount keeps each distinct centre once for the writer and weights it by every drawing for the fit.
func (n *Node) recount() {
	n.Count, n.Positions, n.contrast, n.fillShade = 0, 0, 0, 0
	n.marks, n.weights = nil, nil
	index := make(map[Point]int)
	for _, m := range n.painted {
		at, seen := index[m.point]
		if !seen {
			at = len(n.marks)
			index[m.point] = at
			n.marks = append(n.marks, m.point)
			n.weights = append(n.weights, 0)
		}
		n.weights[at] += m.weight
		n.Count += m.weight
		n.contrast += m.contrast
		n.fillShade += m.fillShade
	}
	if len(n.marks) < n.Count {
		n.Positions = len(n.marks)
	}
	box := extent(n.marks)
	n.Box, n.Members = &box, nil
	if len(n.marks) <= maxMembers {
		n.Members = n.marks
	}
}

// center of a mark or a small shape.
func center(n *Node) Point {
	if n.Point != nil {
		return *n.Point
	}
	if len(n.Parts) == 1 && n.Parts[0].Shape == ShapeEllipse {
		return *n.Parts[0].Center
	}
	box := extent(nodePoints(n))
	for _, p := range n.Parts {
		if p.Shape == ShapeArc || p.Shape == ShapeCurve {
			box, _ = pathBounds(n.Parts)
			break
		}
	}
	return roundPoint(Point{(box[0] + box[2]) / 2, (box[1] + box[3]) / 2})
}

// uniformCopies is the number of copies every member is drawn with when it is the same for all of
// them (0 otherwise): a program that draws each mark twice, not data points that coincide.
func uniformCopies(members []*Node) int {
	copies := max(members[0].Repeats, 1)
	for _, m := range members[1:] {
		if max(m.Repeats, 1) != copies {
			return 0
		}
	}
	return copies
}

// setColours summarises only paints that vary among the surviving members. A constant fill
// or stroke keeps its name, including when the other paint varies.
func setColours(n *Node, palette styles) {
	members := n.painted
	if len(members) == 0 {
		return
	}
	c := newRunColours()
	for _, m := range members {
		c.add(m.stroke, m.fill)
	}
	n.Stroke, n.Fill = members[0].stroke, members[0].fill
	strokes, fills := len(c.stroke) > 1, len(c.fill) > 1
	if !strokes && !fills {
		return
	}
	if strokes {
		n.Stroke = "various"
	}
	if fills {
		n.Fill = "various"
	}
	counts := map[string]int{}
	for _, m := range members {
		if strokes {
			counts[m.stroke] += m.weight
		}
		if fills && (!strokes || m.fill != m.stroke) {
			counts[m.fill] += m.weight
		}
	}
	colours := slices.Collect(maps.Keys(counts))
	slices.SortFunc(colours, func(a, b string) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		return strings.Compare(a, b)
	})
	n.ColourCount = len(colours)
	n.Colours = colours[:min(len(colours), shownColours)]
	n.ColourRange = colourRange(colours, palette)
}

// colourRange is the darkest and lightest paint, or nil if any colour cannot be resolved.
func colourRange(colours []string, palette styles) []string {
	dark, light := colours[0], colours[0]
	highest, lowest := math.Inf(-1), math.Inf(1)
	for _, c := range colours {
		v, ok := colourContrast(c)
		if _, named := palette.colors[c]; named {
			rgb, resolved := palette.rgb(c)
			v, ok = contrastOf(rgb), resolved
		}
		if !ok {
			return nil
		}
		if v > highest {
			dark, highest = c, v
		}
		if v <= lowest {
			light, lowest = c, v
		}
	}
	return []string{dark, light}
}

// colourContrast is a colour name's contrast against white (contrastOf); ok is false for a name it
// cannot read.
func colourContrast(name string) (float64, bool) {
	var r, g, b int
	var percent float64
	switch {
	case name == "black":
		return contrastOf([3]float64{0, 0, 0}), true
	case name == "white":
		return contrastOf([3]float64{1, 1, 1}), true
	case len(name) == 7 && name[0] == '#':
		if _, err := fmt.Sscanf(name, "#%02x%02x%02x", &r, &g, &b); err != nil {
			return 0, false
		}
		return contrastOf([3]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255}), true
	case strings.HasPrefix(name, "gray "):
		if _, err := fmt.Sscanf(name, "gray %g%%", &percent); err != nil {
			return 0, false
		}
		return contrastOf([3]float64{percent / 100, percent / 100, percent / 100}), true
	}
	return 0, false
}
