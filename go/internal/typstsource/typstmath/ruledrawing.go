package typstmath

import (
	"math"
	"slices"
	"strconv"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// minDrawnRules is how many rules make a drawing: the four sides of a box. Fewer are a stroke, an overline or a
// fraction bar, which have forms of their own.
const minDrawnRules = 4

// drawnTolerance is how far a drawing's height and its box's may be apart, in points, and still be one length.
const drawnTolerance = 0.5

// baselineFoot lets a formula in a line end at its baseline, by which an entry is placed. In a table cell a line reaches below it by the
// row's depth, and without leading also by the depth of the brackets in it (the trees of papers/0229).
const baselineFoot = `#set text(bottom-edge: "baseline"); #set par(leading: 1em); `

// drawnRule is a filled rule of a drawing: its left and top edges from the drawing's origin (y grows downward from
// the baseline), its size and its colour.
type drawnRule struct {
	x, y, width, height float64
	fill                string
}

// drawnEntry is what stands in a box of a drawing (a number of a Young tableau): its left edge and its baseline.
type drawnEntry struct {
	x, y  float64
	nodes []*xmltree.Node
}

// drawing is a picture made of rules, with the entries of its boxes.
type drawing struct {
	rules   []drawnRule
	entries []drawnEntry
}

// ruleDrawing: a picture drawn with rules in a formula (the boxes of a Young diagram, a tableau's with their
// entries, papers/0187) as a Typst box of the picture's size, each rule and entry in its place. False for anything
// else.
func (m *MathWriter) ruleDrawing(element *xmltree.Node) (string, bool) {
	drawn := &drawing{}
	if !drawn.collect(element, 0, 0) || !drawn.boxed() && !drawn.blankLine(Length(element.Attrs["width"])) {
		return "", false
	}
	return m.drawn(element, drawn), true
}

// drawn writes a drawing as the box of the element, each rule and entry in its place.
func (m *MathWriter) drawn(element *xmltree.Node, drawn *drawing) string {
	height, depth := Length(element.Attrs["height"]), Length(element.Attrs["depth"])
	top, bottom := drawn.rules[0].y, drawn.rules[0].y+drawn.rules[0].height
	for _, rule := range drawn.rules {
		top, bottom = min(top, rule.y), max(bottom, rule.y+rule.height)
	}
	if height+depth <= 0 {
		height, depth = -top, bottom
	}
	// \vcenter moves the drawing with its box, and the MathML records the move of the box alone: rules that fill the
	// box's height hang from its top.
	edge := -height
	if math.Abs(bottom-top-(height+depth)) < drawnTolerance {
		edge = top
	}
	var markup strings.Builder
	for _, rule := range drawn.rules {
		markup.WriteString("#place(top + left, dx: " + drawnLength(rule.x) + ", dy: " + drawnLength(rule.y-edge) +
			", rect(width: " + drawnLength(rule.width) + ", height: " + drawnLength(rule.height) + ", fill: " + drawnFill(rule.fill) + "))")
	}
	if len(drawn.entries) > 0 {
		markup.WriteString(baselineFoot)
	}
	for _, entry := range drawn.entries {
		markup.WriteString("#place(bottom + left, dx: " + drawnLength(entry.x) + ", dy: " + drawnLength(entry.y-edge-(height+depth)) +
			", " + m.drawnFormula(entry.nodes) + ")")
	}
	return "#box(width: " + drawnLength(Length(element.Attrs["width"])) + ", height: " + drawnLength(height+depth) +
		", baseline: " + drawnLength(depth) + ")[" + markup.String() + "]"
}

// drawnFormula writes an entry, in the size its font states (the name of a rule of inference in \tiny).
func (m *MathWriter) drawnFormula(nodes []*xmltree.Node) string {
	text := m.sized(textSize, func() string { return m.sequence(nodes) })
	if len(nodes) == 1 {
		if scale := statedScale(unwrapSingle(nodes[0])); scale != 1 {
			return "text(size: " + strconv.FormatFloat(scale, 'f', -1, 64) + "em, $" + text + "$)"
		}
	}
	return "$" + text + "$"
}

// boxed: every entry has the four sides of its box, or the rules above and below it (a tabloid, a tableau without
// its upright rules); a drawing without entries is one box at least, or a sign of a line and uprights on it.
func (d *drawing) boxed() bool {
	entries := len(d.entries)
	if len(d.rules) >= minDrawnRules*max(1, entries) && crossing(d.rules) {
		return true
	}
	return entries > 1 && len(d.rules) >= 2*entries || entries == 0 && standing(d.rules)
}

// blankLine reports one line in a box with room for it (\hbox to 3cm{\hrulefill}, a \rule in a \text): a line to write on. A stroke
// over other signs stands in a box of no size.
func (d *drawing) blankLine(room float64) bool {
	return len(d.rules) == 1 && len(d.entries) == 0 && lineAlone(d.rules[0]) && d.rules[0].x > -drawnTolerance &&
		d.rules[0].x+d.rules[0].width < room+drawnTolerance
}

// minBlankLine is how long a rule is at least that is a line of its own and no part of a sign.
const minBlankLine = 10.0

func lineAlone(rule drawnRule) bool { return rule.width >= minBlankLine && rule.width >= 4*rule.height }

// rowOf is the signs of a box, each line that stands beside them (\hbox{Name \hrulefill}) as a sign of the row: TeX places it like the
// words of the box, and no other sign begins over it, as the words of an underlined text do.
func rowOf(element *xmltree.Node) []*xmltree.Node {
	nodes := element.Elements()
	if len(nodes) == 1 && nodes[0].Name == "mrow" {
		nodes = nodes[0].Elements()
	}
	row, lines := slices.Clone(nodes), false
	for at, node := range nodes {
		if rule := placedLine(node); rule != nil && !begunOver(nodes, at, Length(rule.Attrs["width"])) {
			row[at], lines = rule, true
		}
	}
	if !lines {
		return element.Elements()
	}
	return row
}

// placedLine is the line a moved box of no size holds alone, on the baseline; nil for anything else.
func placedLine(node *xmltree.Node) *xmltree.Node {
	if !placedAlone(node) || Length(node.Attrs["voffset"]) != 0 || len(node.Elements()) != 1 {
		return nil
	}
	rule := node.Elements()[0]
	if fill := rule.Attrs["mathbackground"]; rule.Name != "mspace" || fill == "" || lineInRow(rule, fill) == "" {
		return nil
	}
	return rule
}

// begunOver reports a sign that begins where the line at the index, as wide as given, is drawn.
func begunOver(nodes []*xmltree.Node, line int, width float64) bool {
	from := Length(nodes[line].Attrs["lspace"])
	return slices.ContainsFunc(nodes, func(node *xmltree.Node) bool {
		at := Length(node.Attrs["lspace"])
		empty := node.Name == "mspace" && node.Attrs["mathbackground"] == ""
		return node != nodes[line] && !empty && at > from-drawnTolerance && at < from+width-drawnTolerance
	})
}

// standing reports a line with an upright on it, away from its ends (the independence sign of papers/0059). The upright
// at the end of a line is the side of a box, whose other rules the MathML has lost.
func standing(rules []drawnRule) bool {
	return slices.ContainsFunc(rules, func(line drawnRule) bool {
		return line.width > line.height && slices.ContainsFunc(rules, func(upright drawnRule) bool {
			return upright.height > upright.width && upright.x > line.x+columnTolerance && upright.x+upright.width < line.x+line.width-columnTolerance
		})
	})
}

// collect gathers the rules and entries under the node, whose own origin is at x, y; false when the node holds
// characters outside an entry's place (a box of no size, moved to where the entry stands).
func (d *drawing) collect(node *xmltree.Node, x, y float64) bool {
	switch node.Name {
	case "mspace":
		fill, filled := node.Attrs["mathbackground"]
		height := Length(node.Attrs["height"])
		rule := drawnRule{x: x, y: y - height, width: Length(node.Attrs["width"]), height: height + Length(node.Attrs["depth"]), fill: fill}
		if filled && rule.width > 0 && rule.height > 0 {
			d.rules = append(d.rules, rule)
		}
		return true
	case "mpadded":
		x, y = x+Length(node.Attrs["lspace"]), y-Length(node.Attrs["voffset"])
	case "mrow":
	default:
		return false
	}
	inside, at := drawing{}, x
	for _, child := range node.Elements() {
		if !inside.collect(child, at, y) {
			if !placedAlone(node) {
				return false
			}
			d.entries = append(d.entries, drawnEntry{x: x, y: y, nodes: node.Elements()})
			return true
		}
		at += advance(child)
	}
	d.rules = append(d.rules, inside.rules...)
	d.entries = append(d.entries, inside.entries...)
	return true
}

// placedAlone: a box of no size, whose content stands where the box is moved to.
func placedAlone(node *xmltree.Node) bool {
	return node.Name == "mpadded" && Length(node.Attrs["width"]) == 0 && Length(node.Attrs["height"]) == 0 && Length(node.Attrs["depth"]) == 0
}

// advance is how far a rule, a space or a padded box moves what follows it.
func advance(node *xmltree.Node) float64 {
	if node.Name != "mrow" {
		return Length(node.Attrs["width"])
	}
	total := 0.0
	for _, child := range node.Elements() {
		total += advance(child)
	}
	return total
}

// crossing: the rules run both ways, as the sides of a box do.
func crossing(rules []drawnRule) bool {
	across, down := false, false
	for _, rule := range rules {
		across = across || rule.width > rule.height
		down = down || rule.height > rule.width
	}
	return across && down
}

func drawnFill(color string) string {
	if color == "#000000" {
		return "black"
	}
	return "rgb(" + strtext.TypstString(color) + ")"
}

// drawnLength is a length of TeX points in Typst's.
func drawnLength(texPoints float64) string {
	return strconv.FormatFloat(strtext.RubyRound(texPoints*72/72.27), 'f', -1, 64) + "pt"
}
