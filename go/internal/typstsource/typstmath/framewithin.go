package typstmath

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// frameBox writes what stands in a frame.
func (m *MathWriter) frameBox(body func() string) string {
	text := m.sized(min(m.size, textSize), body)
	if m.size == displaySize {
		text = "display(" + argument(text) + ")"
	}
	return "#box(stroke: " + drawnLength(ruleStroke) + ", inset: " + drawnLength(frameInset) +
		")[#set par(leading: 0pt);$" + text + "$]\"\""
}

// innerFrame is a frame set within another one: the place from its left line to its right one.
type innerFrame struct{ left, right float64 }

// framesWithin: an \fbox of words with other ones in it, \fbox{(\fbox{$R$} or \fbox{$S$})} (books/0014). The words and the lines of all the
// frames are in one stack. False unless every line is one of a frame, and everything stands on the baseline.
func (m *MathWriter) framesWithin(stack *xmltree.Node) (string, bool) {
	edges, sides, inner := []stackRule{}, []stackRule{}, []stackRule{}
	for _, rule := range stackRules(stack) {
		switch {
		case frameEdge(rule, stack):
			edges = append(edges, rule)
		case rule.upright() && math.Abs(rule.height-stackHeight(stack)) <= lineTolerance && outermost(rule, stack):
			sides = append(sides, rule)
		default:
			inner = append(inner, rule)
		}
	}
	if len(edges) != 2 || len(sides) != 2 || !frameSides(sides, stack) {
		return "", false
	}
	frames, ok := innerFrames(inner)
	chunks := slices.DeleteFunc(slices.Clone(unwrapSingle(stack).Elements()), func(chunk *xmltree.Node) bool { return unwrapSingle(chunk).Name == "mspace" })
	if !ok || slices.ContainsFunc(chunks, func(chunk *xmltree.Node) bool { return !positionedChunk(chunk) || Length(chunk.Attrs["voffset"]) != 0 }) {
		return "", false
	}
	return m.frameBox(func() string { return m.framedRow(chunks, frames) }), true
}

// outermost reports whether a line stands at the left or the right edge of the stack.
func outermost(rule stackRule, stack *xmltree.Node) bool {
	return math.Abs(rule.x) < columnTolerance || math.Abs(rule.x+rule.width-Length(stack.Attrs["width"])) < columnTolerance
}

// innerFrames puts lines together to frames side by side, each of two upright ones of one height and the two across them.
func innerFrames(rules []stackRule) ([]innerFrame, bool) {
	uprights := slices.DeleteFunc(slices.Clone(rules), func(rule stackRule) bool { return !rule.upright() })
	across := slices.DeleteFunc(slices.Clone(rules), func(rule stackRule) bool { return rule.upright() })
	if len(uprights) == 0 || len(uprights)%2 != 0 || len(across) != len(uprights) {
		return nil, false
	}
	slices.SortFunc(uprights, func(a, b stackRule) int { return cmp.Compare(a.x, b.x) })
	frames := []innerFrame{}
	for index := 0; index < len(uprights); index += 2 {
		left, right := uprights[index], uprights[index+1]
		lines := 0
		for _, line := range across {
			if math.Abs(line.x-left.x) < columnTolerance && math.Abs(line.x+line.width-right.x-right.width) < columnTolerance {
				lines++
			}
		}
		if lines != 2 || math.Abs(left.height-right.height) > drawnTolerance || math.Abs(left.foot-right.foot) > drawnTolerance {
			return nil, false
		}
		frames = append(frames, innerFrame{left.x, right.x})
	}
	return frames, true
}

// framedRow writes the pieces of a line, those within an inner frame in a frame of their own.
func (m *MathWriter) framedRow(chunks []*xmltree.Node, frames []innerFrame) string {
	at := func(chunk *xmltree.Node) int {
		place := Length(chunk.Attrs["lspace"])
		return slices.IndexFunc(frames, func(frame innerFrame) bool { return place >= frame.left && place < frame.right })
	}
	parts := []string{}
	for start := 0; start < len(chunks); {
		end := start + 1
		for end < len(chunks) && at(chunks[end]) == at(chunks[start]) {
			end++
		}
		write := func() string { return m.sequence(chunks[start:end]) }
		if at(chunks[start]) >= 0 {
			parts = append(parts, m.frameBox(write))
		} else {
			parts = append(parts, write())
		}
		start = end
	}
	return strings.Join(parts, " ")
}
