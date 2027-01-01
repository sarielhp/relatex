package html

import (
	"math"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

const printedRuleCSS = `hr.printed-rule { color: inherit; border: 0; border-top-style: solid; border-top-color: currentColor; height: 0; max-width: 100%; margin-top: 1rem; margin-bottom: 1rem; }
`

func printedRuleStyle(doc *paperdoc.Document) string {
	if doc == nil {
		return ""
	}
	for _, node := range doc.Nodes {
		if node != nil && node.RuleAfter != nil {
			return printedRuleCSS
		}
	}
	return ""
}

func printedRuleHTML(rule *paperdoc.RuleAfter) string {
	if rule == nil {
		return ""
	}
	width := strconv.FormatFloat(math.Round(rule.Width*1000)/10, 'f', -1, 64)
	px := max(1.0, math.Round(rule.ThicknessPt*96.0/72.0*100)/100)
	thickness := strconv.FormatFloat(px, 'f', -1, 64)
	margins := "margin-left:0;margin-right:auto"
	if rule.Align == "center" {
		margins = "margin-left:auto;margin-right:auto"
	}
	return `<hr role="presentation" class="printed-rule" style="width:` + width + `%;border-top-width:` + thickness + `px;` + margins + `"/>`
}
