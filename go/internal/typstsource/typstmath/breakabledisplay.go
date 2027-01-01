package typstmath

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// oneEm: 1em of the formula's recorded 10pt base size in the model's big-point
// widths (LaTeX's 10pt is 10 * 72/72.27pt). A recorded space at least this wide
// (a \quad, or \qquad/mathpar's rule separator) is a break opportunity.
var oneEm = ten * 72 / 72.27

// breakableDisplay: an inline display style (mathparpagebreakable) whose top-level wide
// spaces separate rules that may break across lines. Typst cannot wrap display math and
// tall inline display fractions overlap adjacent lines, so the rules are laid out at their
// recorded gap widths in rows that wrap at the available width. A display whose recorded
// width already fits the text width is left to the ordinary writer unchanged.
func (m *MathWriter) breakableDisplay(nodes []*xmltree.Node) (string, bool) {
	type breakPoint struct {
		at, end int
		width   float64
	}
	breakPoints := []breakPoint{}
	for index := 0; index < len(nodes); {
		if nodes[index].Name != "mspace" {
			index++
			continue
		}
		width := 0.0
		negative := false
		end := index
		for end < len(nodes) && nodes[end].Name == "mspace" {
			value := Length(nodes[end].Attrs["width"])
			if value < 0 {
				negative = true
				break
			}
			width += value
			end++
		}
		if negative {
			index = end + 1
			continue
		}
		if width >= oneEm && index > 0 && end < len(nodes) {
			breakPoints = append(breakPoints, breakPoint{at: index, end: end, width: width})
		}
		index = end
	}
	if len(breakPoints) == 0 {
		return "", false
	}
	if width, recorded := recordedDisplayWidth(nodes); recorded && width <= m.textWidth() {
		return "", false
	}
	display := func(rule []*xmltree.Node) string {
		return m.sized(displaySize, func() string { return m.sequence(rule) })
	}
	parts := []string{}
	gaps := []string{}
	gapText := []string{}
	start := 0
	for _, point := range breakPoints {
		part := display(nodes[start:point.at])
		if part == "" {
			return "", false
		}
		parts = append(parts, strtext.TypstString("display("+argument(part)+")"))
		digits := formatPt(point.width)
		gaps = append(gaps, digits+"pt")
		gapText = append(gapText, strtext.TypstString(digits+"pt"))
		start = point.end
	}
	last := display(nodes[start:])
	if last == "" {
		return "", false
	}
	parts = append(parts, strtext.TypstString("display("+argument(last)+")"))
	m.displayCount++
	stateKey := strtext.TypstString("ltd-display-" + strconv.Itoa(m.displayCount))
	return "#{" +
		"let width-state = state(" + stateKey + ", 0pt); " +
		"layout(size => { width-state.update(size.width); none }); " +
		"context { " +
		"let width-available = width-state.get(); " +
		"let parts = (" + strings.Join(parts, ", ") + ",); " +
		"let gaps = (" + strings.Join(gaps, ", ") + ",); " +
		"let gap-text = (" + strings.Join(gapText, ", ") + ",); " +
		"let rows = (); let row = none; let used = 0pt; " +
		"for (i, part) in parts.enumerate() { " +
		"let part-width = measure(eval(part, mode: \"math\").body).width; " +
		"let gap = if i == 0 { 0pt } else { gaps.at(i - 1) }; " +
		"if row != none and used + gap + part-width > width-available { rows.push(row); row = none; }; " +
		"if row == none { row = part; used = part-width; } " +
		"else { row = row + \" #h(\" + gap-text.at(i - 1) + \") \" + part; used += gap + part-width; }; " +
		"}; " +
		"if row != none { rows.push(row); }; " +
		"eval(\"mat(delim: #none, align: #center, row-gap: #0.6em, \" + rows.join(\"; \") + \")\", mode: \"math\").body " +
		"} }", true
}

// recordedDisplayWidth: the display's recorded width from its top-level mpadded rules
// and mspace gaps; false when a child records no width.
func recordedDisplayWidth(nodes []*xmltree.Node) (float64, bool) {
	total := 0.0
	for _, node := range nodes {
		switch node.Name {
		case "mpadded":
			width := node.Attrs["width"]
			if width == "" {
				return 0, false
			}
			total += Length(width)
		case "mspace":
			total += Length(node.Attrs["width"])
		default:
			return 0, false
		}
	}
	return total, true
}

// textWidth: the container width a display is compared against.
func (m *MathWriter) textWidth() float64 {
	if m.TextWidth > 0 {
		return m.TextWidth
	}
	return pagesetup.TextWidthPt
}
