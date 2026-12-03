package figscan

import (
	"math"
	"strings"
	"unicode"
)

const (
	// legendReach is how far left of a legend label (normalized units) its swatch may sit.
	legendReach = 6.0
	// legendLine is how far above or below a legend label's point its swatch may sit.
	legendLine = 1.5
	// columnSlack is how far apart the left edges of a legend column's labels may be.
	columnSlack = 1.0
	// columnStep is the most a legend column's labels are apart vertically.
	columnStep = 10.0
)

// splitLegend takes out of every run the members that are legend swatches: a marker just left of
// a label, on its line, where the label is one of a column of left-aligned labels (a legend's
// entries; a lone label beside a data point is not one). They are counted in Legend, not Count.
func splitLegend(nodes []*Node, texts []*Node) {
	labels := legendLabels(texts)
	if len(labels) == 0 {
		return
	}
	for _, n := range flatten(nodes) {
		if n.Count > 0 && len(n.marks) > 0 {
			dropSwatches(n, labels)
		}
	}
}

// legendLabels are the points of worded labels (tick labels are numbers) that share a left edge
// with another label close above or below.
func legendLabels(texts []*Node) []Point {
	var out []Point
	for i, t := range texts {
		if t.Point == nil || !wordy(t) {
			continue
		}
		for j, u := range texts {
			if i != j && u.Point != nil && math.Abs(t.Point[0]-u.Point[0]) <= columnSlack &&
				math.Abs(t.Point[1]-u.Point[1]) <= columnStep && t.Point[1] != u.Point[1] {
				out = append(out, *t.Point)
				break
			}
		}
	}
	return out
}

func dropSwatches(n *Node, labels []Point) {
	before := n.Count
	removeMarks(n, func(p Point) bool { return !isSwatch(p, labels) })
	n.Legend = before - n.Count
}

// removeMarks keeps a run's members for which keep holds and recounts the run; a run that would
// lose every member is left as it is.
func removeMarks(n *Node, keep func(Point) bool) {
	kept := make([]runMember, 0, len(n.painted))
	for _, m := range n.painted {
		if keep(m.point) {
			kept = append(kept, m)
		}
	}
	if len(kept) == 0 || len(kept) == len(n.painted) {
		return
	}
	n.painted = kept
	n.recount()
}

func isSwatch(p Point, labels []Point) bool {
	for _, l := range labels {
		if left := l[0] - p[0]; left > 0 && left <= legendReach && math.Abs(l[1]-p[1]) <= legendLine {
			return true
		}
	}
	return false
}

func textNodes(nodes []*Node) []*Node {
	var out []*Node
	for _, n := range nodes {
		if n.Kind == KindText {
			out = append(out, n)
		}
	}
	return out
}

// wordy reports whether a label's text has a letter: a legend entry names something.
func wordy(t *Node) bool {
	return strings.IndexFunc(t.Printed+t.Text, unicode.IsLetter) >= 0
}

// dropOutside takes out of every run the members whose centre lies outside the figure's box: a
// program drew them, but the page clips them away, so a reader never sees them.
func dropOutside(nodes []*Node, figureExtent [2]float64) {
	inside := func(p Point) bool {
		return p[0] >= 0 && p[1] >= 0 && p[0] <= figureExtent[0] && p[1] <= figureExtent[1]
	}
	for _, n := range flatten(nodes) {
		if n.Count == 0 || len(n.marks) == 0 {
			continue
		}
		removeMarks(n, inside)
	}
}
