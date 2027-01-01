package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
)

// A math node's descendants are presentational to some readers, and an href inside MathML takes
// no keyboard focus. A reference a formula prints is linked right after it.
func (p *Paper) formulaLinks(id, formula string) string {
	node := p.node(id)
	if len(node.Content) == 0 {
		return ""
	}
	content, _ := node.Map()["content"].([]any)
	var links strings.Builder
	for _, link := range mathexport.CellReferences(mathexport.ParseRaw(formula), content, p.names().FormulaLink) {
		form := ""
		if link.Short {
			form = "short"
		}
		links.WriteString(`<a data-math-reference="` + form + `" href="#` + htmlkit.Escape(link.Target) +
			`" aria-label="` + htmlkit.Escape(link.Box) + `">` + htmlkit.Escape(link.Text) + "</a>")
	}
	return links.String()
}
