package typstmath

import (
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// amsmath sets \iint and its kin as integral signs pulled together, by 9 mu in a display and 6 mu in a line. The space before them, 9 or
// 7 mu, stands in the sign and is taken back before it. The writer leaves out all space to the left, and so the signs stood loose behind
// a gap (books/0001, "Multiple integral signs").

const (
	leastIntegralLead = 3.8 // 7 mu, in points at 10pt
	mostIntegralLead  = 5.1 // 9 mu
)

// integralsAt writes two or more integral signs LaTeX pulled together at a position, with the space between them.
func (m *MathWriter) integralsAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	at := index
	if index == 0 {
		at = integralLead(nodes)
	}
	if at >= len(nodes) || !integral(nodes[at]) {
		return "", 0, false
	}
	back, next := nextIntegral(nodes, at)
	if next == 0 {
		return "", 0, false // told before anything is written: a limit holds integrals of its own
	}
	written, last := []string{m.nodeAt(nodes, at)}, at
	for next > 0 {
		written = append(written, "#h("+formatPt(back/10)+"em)", m.nodeAt(nodes, next))
		last = next
		back, next = nextIntegral(nodes, last)
	}
	return strings.Join(written, " "), last - index + 1, true
}

// nextIntegral is the place of the integral sign that is pulled to the one at a place, with the space taken back between them; 0 for none.
func nextIntegral(nodes []*xmltree.Node, at int) (back float64, next int) {
	next = at + 1
	for next < len(nodes) && nodes[next].Name == "mspace" && negativeSpace(nodes[next]) {
		back += Length(nodes[next].Attrs["width"])
		next++
	}
	if back == 0 || next >= len(nodes) || !integral(nodes[next]) {
		return 0, 0
	}
	return back, next
}

// integralLead is the place behind the space that a multiple integral begins with, 0 for any other beginning.
func integralLead(nodes []*xmltree.Node) int {
	width, at := 0.0, 0
	for at < len(nodes) && nodes[at].Name == "mspace" && nodes[at].Attrs["mathbackground"] == "" && !negativeSpace(nodes[at]) {
		width += Length(nodes[at].Attrs["width"])
		at++
	}
	if width < leastIntegralLead || width > mostIntegralLead {
		return 0
	}
	return at
}

// integral tells whether a node is an integral sign, alone or with its limits.
func integral(node *xmltree.Node) bool {
	if inner := node.Elements(); len(inner) > 0 && (node.Name == "msub" || node.Name == "msup" || node.Name == "msubsup") {
		node = inner[0]
	}
	return node.Name == "mo" && strtext.Strip(node.Content()) == "∫"
}
