package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// retargetRows points the finished page's links to a row of a formula at the display holding it.
// A screen reader reads a formula as one object, so its reading position does not follow focus
// onto a row inside it, while it does move to the named display. Every display holds one row; a
// display of several would keep its links. The link records the row it means in data-row-target,
// and the row keeps its id, where a fragment from an earlier export still lands.
func (p *Paper) retargetRows(page string) string {
	var links []string
	for id, node := range p.doc.Nodes {
		if node == nil || node.Type != "display_math" {
			continue
		}
		if row := p.targetRow(node); row != "" {
			links = append(links, `href="#`+row+`"`, `href="#`+id+`" data-row-target="`+row+`"`)
		}
	}
	return strings.NewReplacer(links...).Replace(page)
}

// targetRow is the display's only row when a verified label targets it, else "".
func (p *Paper) targetRow(node *paperdoc.Node) string {
	var rows []string
	for _, span := range node.Content {
		if span.Type == "math" && span.Node != nil {
			rows = append(rows, p.node(*span.Node).Children...)
		}
	}
	if len(rows) == 1 && p.focusTarget(rows[0]) {
		return rows[0]
	}
	return ""
}
