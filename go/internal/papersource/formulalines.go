package papersource

import (
	"math"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// besideFormula is how far, in bp, a script stands above or below the line that goes on after it: less than one line from the next.
const besideFormula = 6

// insideFormula is whether the line goes on after the glyph, though it is the last of a line: a letter with a sub- and a superscript has a box
// with a line for each (\mathbb F_q^n, papers3/0790). A line TeX broke tells its skips and ends there.
func insideFormula(page glyphMapPage, at int) bool {
	g := page.Glyphs
	next := at + 1
	if g.Formula[at] == 0 || lineSkip(g.Flags[at]) != reading.SkipUnknown || next >= len(g.Text) {
		return false
	}
	return g.Formula[next] == g.Formula[at] || g.DX[next] >= 0 && math.Abs(bigPoints(g.DY[next])) < besideFormula
}

// formulaLines are the paragraphs that hold formulas and no text, by formula: no letter of a text tells whose line it is (\centerline{$x = y$}).
func formulaLines(document *paperdoc.Document) map[string]string {
	found := map[string]string{}
	for id, node := range document.Nodes {
		if node == nil || node.Type != "paragraph" {
			continue
		}
		formulas := []string{}
		for _, span := range node.Content {
			if span.Node != nil && span.Type == "math" {
				formulas = append(formulas, *span.Node)
			} else if span.Text == nil || strings.TrimSpace(*span.Text) != "" {
				formulas = nil
				break
			}
		}
		for _, formula := range formulas {
			found[formula] = id
		}
	}
	return found
}
