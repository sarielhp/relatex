package typstmath

import (
	"slices"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// fixedArrow writes an arrow over a base that keeps its own width: the accent \vec as unicode-math has it, or a sign that \overset
// puts there (\overset{\leftrightarrow}{\partial}), which has the spaces of an operator stated. False for an arrow that stretches.
func (m *MathWriter) fixedArrow(element, base, mark *xmltree.Node) (string, bool) {
	text := strtext.Strip(mark.Content())
	if element.Attrs["accent"] == "true" || mark.Attrs["stretchy"] != "false" || mark.Name != "mo" && mark.Name != "mi" || !fixedArrowAccent(text) {
		return "", false
	}
	name, _ := accentName(mark, true)
	written := argument(m.node(base))
	if _, spaced := mark.Attrs["lspace"]; !spaced && name == "arrow" {
		if unwrapSole(base).Name == "mi" {
			return m.drawnAccent(name, base), true
		}
		return name + "(size: #0pt, " + written + ")", true // the shortest one: Typst's reaches over all of the base
	}
	// The empty tr and b give the construct the arrow's width, so scripts after it stand past the arrow, not past the base. A base with
	// a script of its own takes the arrow for another script, beside it, unless it is one with limits.
	if slices.Contains([]string{"msup", "msub", "msubsup"}, unwrapSole(base).Name) && !strings.HasPrefix(written, "limits(") {
		written = "limits(" + written + ")"
	}
	return "attach(" + written + ", t: " + argument(operator(text)) + ", tr: \"\", b: \"\")", true
}
