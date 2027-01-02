package mathml

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// The strokes of the cancel package. \cancel{x} sets a line of LaTeX's picture font over x. The collector's
// MathML keeps the line as empty boxes of the glyphs' sizes, which show and say nothing, so the formula reads as
// if x stood there alone. Where TeX's own geometry proves the construction, the document writes MathML's element for
// it: <menclose notation="updiagonalstrike">.

// The notations of a stroke: \cancel rises to the right, \bcancel falls, \xcancel has both (\cancelto: arrowstrokes.go).
const (
	StrikeElement = "menclose"
	StrikeUp      = "updiagonalstrike"
	StrikeDown    = "downdiagonalstrike"
)

// StrikeCSS draws the strokes where the browser does not. Chromium lays menclose out as a row and draws nothing;
// Firefox and WebKit draw it themselves and are left out by a property only they know. The stroke is a gradient from corner to corner in the
// element's own colour, so it follows the dark theme, and it is printed although backgrounds are not. Forced colours remove every
// gradient, so a struck part opts out of them and takes their text colour itself. The arrow of \cancelto has a
// triangle in its upper right corner for a head. The
// padding is TeX's: a stroke passes above and below a low letter.
const StrikeCSS = "@supports not ((-moz-appearance:none) or (font:-apple-system-body)){" +
	"menclose{padding-block:.15em;-webkit-print-color-adjust:exact;print-color-adjust:exact;" +
	"--stroke:transparent calc(50% - .04em),currentColor calc(50% - .02em),currentColor calc(50% + .02em),transparent calc(50% + .04em);" +
	"--rise:linear-gradient(to bottom right,var(--stroke));--fall:linear-gradient(to top right,var(--stroke))}" +
	"menclose[notation=\"" + StrikeUp + "\"]{background-image:var(--rise)}" +
	"menclose[notation=\"" + StrikeDown + "\"]{background-image:var(--fall)}" +
	"menclose[notation=\"" + StrikeUp + " " + StrikeDown + "\"]{background-image:var(--rise),var(--fall)}" +
	"menclose[notation=\"" + StrikeArrow + "\"]{background-image:linear-gradient(to bottom left,currentColor 50%,transparent 50%),var(--rise);" +
	"background-size:.4em .4em,100% 100%;background-position:right top,left top;background-repeat:no-repeat}" +
	"@media (forced-colors:active){menclose,menclose *{forced-color-adjust:none;color:CanvasText!important}}}"

// LineGlyph is a glyph of LaTeX's line fonts that TeX shipped in a formula: a piece of a slanted line in the box
// Width by Height whose lower left corner is at X, Y, in big points, Y growing upwards. Up is whether it rises, and
// Code is its place in the font.
type LineGlyph struct {
	X, Y, Width, Height float64
	Up                  bool
	Code                int64
}

// Strike is a struck part of a rewritten formula with the glyphs of its strokes, by their place in the list.
type Strike struct {
	Element *Node
	Glyphs  []int
}

const (
	// strokeTolerance is the rounding of two printed positions, in points.
	strokeTolerance = 0.02
)

// ReadStrikes writes the struck parts of a formula as menclose, in place, and lists them in document order. Each
// stroke must be drawn by the glyphs TeX shipped, from the first not yet read on, and stand in the middle of what it strikes. all
// is whether every glyph belongs to a struck part: the line of the author's own, for one, does not.
func ReadStrikes(root *Node, glyphs []LineGlyph) (strikes []Strike, all bool) {
	reader := &strikeReader{glyphs: glyphs}
	reader.read(root)
	reader.sort(root)
	used := 0
	for _, strike := range reader.strikes {
		used += len(strike.Glyphs)
	}
	return reader.strikes, used == len(glyphs)
}

type strikeReader struct {
	glyphs  []LineGlyph
	next    int
	strikes []Strike
}

func (r *strikeReader) read(node *Node) {
	if box, ok := readStrikeBox(node); ok {
		if glyphs := r.shipped(box.strokes); glyphs != nil {
			box.write(node)
			r.strikes = append(r.strikes, Strike{Element: node, Glyphs: glyphs})
		}
	}
	if box, ok := readArrowBox(node); ok {
		if glyphs := r.shipped([]stroke{box.line}); glyphs != nil {
			r.strikes = append(r.strikes, Strike{Element: box.write(node), Glyphs: glyphs})
		}
	}
	for _, child := range shippedChildren(node) {
		r.read(child)
	}
}

// sort puts the strikes, found in the order TeX ships them, in document order.
func (r *strikeReader) sort(root *Node) {
	places := map[*Node]int{}
	var walk func(node *Node)
	walk = func(node *Node) {
		places[node] = len(places)
		for _, child := range node.Elements() {
			walk(child)
		}
	}
	walk(root)
	slices.SortFunc(r.strikes, func(a, b Strike) int { return places[a.Element] - places[b.Element] })
}

// shipped finds the glyphs that drew the strokes, one run from the first unread glyph on, and reads past them; nil when there are none.
func (r *strikeReader) shipped(strokes []stroke) []int {
	for start := r.next; start < len(r.glyphs); start++ {
		at, matched := start, true
		for _, line := range strokes {
			matched = matched && line.drawnBy(r.glyphs[at:])
			if !matched {
				break
			}
			at += len(line.pieces)
		}
		if !matched {
			continue
		}
		r.next = at
		glyphs := make([]int, 0, at-start)
		for index := start; index < at; index++ {
			glyphs = append(glyphs, index)
		}
		return glyphs
	}
	return nil
}

// stroke is one line over a box: its glyph pieces, placed from its left end and from the line's lower end.
type stroke struct {
	pieces []LineGlyph
	up     bool
	// arrow is a line with a head, which begins back before the struck part (arrowstrokes.go).
	arrow bool
	back  float64
}

// drawnBy is whether the first glyphs are the pieces of this line: the same sizes and direction, one after the other
// at the same distances.
func (s stroke) drawnBy(glyphs []LineGlyph) bool {
	if len(glyphs) < len(s.pieces) {
		return false
	}
	for index, piece := range s.pieces {
		glyph := glyphs[index]
		if glyph.Up != s.up || !near(glyph.Width, piece.Width) || !near(glyph.Height, piece.Height) ||
			!near(glyph.X-glyphs[0].X, piece.X-s.pieces[0].X) || !near(glyph.Y-glyphs[0].Y, piece.Y-s.pieces[0].Y) {
			return false
		}
	}
	return !s.arrow || arrowShaped(glyphs[:len(s.pieces)], s.back)
}

func near(left, right float64) bool { return math.Abs(left-right) <= strokeTolerance }

// strikeBox is the construction of \cancel: one or two strokes and what they strike.
type strikeBox struct {
	strokes []stroke
	content []*Node
}

// write makes node the menclose around what is struck. TeX sets that at the place and in the size it has without the
// strokes, so the boxes that held both go.
func (b strikeBox) write(node *Node) {
	notations := make([]string, 0, len(b.strokes))
	for _, line := range b.strokes {
		notations = append(notations, map[bool]string{true: StrikeUp, false: StrikeDown}[line.up])
	}
	node.Name = StrikeElement
	node.Attrs = []Attribute{{Name: "notation", Value: strings.Join(notations, " ")}}
	node.Children = []*Node{{Name: "mrow", Namespace: node.Namespace, Children: b.content}}
}

// readStrikeBox reads the box \cancel sets: the strokes' boxes, then the box of the struck part, all without width in
// one row, in a box of the struck part's width that is raised or lowered to where the part stands without strokes. With the option
// makeroom the box is as wide as the wider of the two, and each is centred in it.
func readStrikeBox(node *Node) (strikeBox, bool) {
	width, raised := length(node, "width"), 0.0
	if node.Name != "mpadded" || width <= 0 {
		return strikeBox{}, false
	}
	if inner := onlyChild(node); inner != nil && inner.Name == "mpadded" && near(length(inner, "width"), width) {
		raised, node = length(node, "voffset"), inner
	}
	row := onlyChild(node)
	if row == nil || row.Name != "mrow" || len(row.Elements()) < 2 {
		return strikeBox{}, false
	}
	parts := row.Elements()
	struck, ok := readStruck(parts[len(parts)-1])
	ok = ok && near(float64(2*struck.left)+struck.own, width)
	// The part's own box is lowered by as much as the outer box is raised.
	if !ok || !near(raised, struck.height-struck.boxHeight) {
		return strikeBox{}, false
	}
	box := strikeBox{content: struck.content}
	middle := float64((struck.height-struck.depth)/2) - raised
	for parts = parts[:len(parts)-1]; len(parts) > 0; {
		line, count, ok := readStroke(parts, width, middle)
		if !ok {
			return strikeBox{}, false
		}
		box.strokes, parts = append(box.strokes, line), parts[count:]
	}
	valid := len(box.strokes) == 1 || len(box.strokes) == 2 && box.strokes[0].up && !box.strokes[1].up
	return box, valid && drawsText(struck.content)
}

// struckPart is what a stroke strikes: its content and its size, the height of the box it is centred in, where its
// box begins in the row and how wide it is.
type struckPart struct {
	content                  []*Node
	height, depth, boxHeight float64
	left, own                float64
}

// readStruck reads the box that holds the struck part: boxes of the part's own size around its elements.
func readStruck(place *Node) (struckPart, bool) {
	centred, own := placed(place), 0.0
	if centred != nil {
		own = length(centred, "width")
	}
	if own <= 0 || !near(length(place, "voffset"), 0) {
		return struckPart{}, false
	}
	part := struckPart{boxHeight: length(centred, "height"), left: length(place, "lspace"), own: own}
	natural := onlyChild(rowOf(onlyChild(centred)))
	if natural == nil || natural.Name != "mpadded" || !near(length(natural, "width"), own) {
		return struckPart{}, false
	}
	place = onlyChild(rowOf(natural))
	inner := placed(place)
	if inner == nil || !near(length(inner, "width"), own) {
		return struckPart{}, false
	}
	// TeX centres the box around the part, which moves the part in it by as much as the box is higher or lower.
	part.height, part.depth = length(inner, "height"), length(inner, "depth")
	if moved := length(place, "voffset"); !near(length(natural, "height")-moved, part.height) || !near(length(natural, "depth")+moved, part.depth) {
		return struckPart{}, false
	}
	row := rowOf(onlyChild(inner))
	if row == nil {
		return struckPart{}, false
	}
	part.content = row.Elements()
	return part, true
}

// readStroke reads one stroke at the start of parts: a box with the glyphs of its line, and after it each glyph but the
// first once more, beside the box. The line stands in the middle of the struck part. A line as wide as the row (makeroom) is in one box more,
// and its glyphs do not come again.
func readStroke(parts []*Node, width, middle float64) (line stroke, count int, ok bool) {
	place, base := parts[0], length(parts[0], "voffset")
	centred := placed(place)
	if centred != nil && near(length(place, "lspace"), 0) {
		if place = onlyChild(centred); !isPlace(place) {
			return stroke{}, 0, false
		}
		base += length(place, "voffset")
	}
	box := onlyChild(rowOf(place))
	pieces := rowOf(box)
	if !isPlace(place) || pieces == nil || box.Name != "mpadded" {
		return stroke{}, 0, false
	}
	for _, place := range pieces.Elements() {
		glyph, drawn := lineGlyph(place)
		if !drawn {
			return stroke{}, 0, false
		}
		line.pieces = append(line.pieces, glyph)
	}
	if len(line.pieces) == 0 {
		return stroke{}, 0, false
	}
	height, depth := length(box, "height"), length(box, "depth")
	line.up = height > 0
	if (height > 0) == (depth > 0) {
		return stroke{}, 0, false
	}
	left := length(place, "lspace")
	if centred != nil {
		count, base = 1, base+length(centred, "height")-height
	} else {
		// The place is that of the line's first glyph across the row, and the box's own origin in height.
		count, left = len(line.pieces), left-line.pieces[0].X
	}
	if !repeats(parts, count) {
		return stroke{}, 0, false
	}
	return line, count, near(left+float64(length(box, "width")/2), float64(width/2)) && near(base+float64((height-depth)/2), middle)
}

// repeats is whether the parts after the first, up to count, are glyphs of a line.
func repeats(parts []*Node, count int) bool {
	return len(parts) >= count && !slices.ContainsFunc(parts[1:count], func(part *Node) bool {
		_, drawn := lineGlyph(part)
		return !drawn
	})
}

// lineGlyph is a glyph of a line font as the collector writes it: a box of its size and nothing in it, at its place.
func lineGlyph(place *Node) (LineGlyph, bool) {
	space := onlyChild(place)
	if !isPlace(place) || space == nil || space.Name != "mspace" || len(space.Attrs) != 3 {
		return LineGlyph{}, false
	}
	glyph := LineGlyph{X: length(place, "lspace"), Y: length(place, "voffset"), Width: length(space, "width"), Height: length(space, "height")}
	return glyph, glyph.Width > 0 && glyph.Height > 0 && length(space, "depth") == 0
}

// isPlace is whether an element is a box without size, which puts what it holds at a place.
func isPlace(node *Node) bool {
	return node != nil && node.Name == "mpadded" && node.Attr("width") == "0pt" && node.Attr("height") == "0pt" && node.Attr("depth") == "0pt"
}

// placed is the box in a place.
func placed(place *Node) *Node {
	if !isPlace(place) {
		return nil
	}
	if box := onlyChild(place); box != nil && box.Name == "mpadded" {
		return box
	}
	return nil
}

// rowOf is the row that is all a box holds.
func rowOf(node *Node) *Node {
	if row := onlyChild(node); row != nil && row.Name == "mrow" {
		return row
	}
	return nil
}

func onlyChild(node *Node) *Node {
	if node == nil {
		return nil
	}
	if children := node.Elements(); len(children) == 1 {
		return children[0]
	}
	return nil
}

// length is an attribute's length in the collector's points, 0 when it has none.
func length(node *Node, name string) float64 {
	value, err := strconv.ParseFloat(strings.TrimSuffix(node.Attr(name), "pt"), 64)
	if err != nil {
		return 0
	}
	return value
}

// drawsText is whether elements print a character.
func drawsText(nodes []*Node) bool {
	return slices.ContainsFunc(nodes, func(node *Node) bool {
		var text strings.Builder
		node.writeText(&text)
		return strings.TrimSpace(text.String()) != ""
	})
}
