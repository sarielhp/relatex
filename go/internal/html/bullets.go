package html

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// bulletSigns are the shapes a list sets before each item. A sign that may say something of the item (an arrow, a check
// mark, a plus or minus) is none of them.
const bulletSigns = "•∙·⋅◦∘○●▶▷►▻▸▹▲△■□▪▫◆◇⋄♦★☆⋆∗*"

var markupTag = regexp.MustCompile(`<[^>]*>`)

// bulletLabels are the formulas that are the bullets of a list: each item of the list opens with the same lone shape,
// set in math (beamer's triangle, LaTeX's $\bullet$). A reader hears a formula at each item, "black right pointing
// triangle", where the list itself says that an item starts.
func bulletLabels(doc *paperdoc.Document) map[string]bool {
	found := map[string]bool{}
	for _, node := range doc.Nodes {
		if node == nil || node.Type != "unordered_list" && node.Type != "ordered_list" {
			continue
		}
		labels, sign := []string{}, ""
		for _, child := range node.Children {
			formula, shape := itemBullet(doc, doc.Nodes[child])
			if shape == "" || sign != "" && shape != sign {
				labels = nil
				break
			}
			labels, sign = append(labels, formula), shape
		}
		for _, formula := range labels {
			found[formula] = true
		}
	}
	return found
}

// itemBullet is the formula an item's text opens with, and its sign, when that is a lone bullet.
func itemBullet(doc *paperdoc.Document, item *paperdoc.Node) (formula, sign string) {
	if item == nil || item.Type != "list_item" || len(item.Children) == 0 {
		return "", ""
	}
	first := doc.Nodes[item.Children[0]]
	if first == nil || len(first.Content) == 0 {
		return "", ""
	}
	label := first.Content[0]
	if label.Type != "math" || label.Node == nil {
		return "", ""
	}
	node := doc.Nodes[*label.Node]
	if node == nil || node.MathML == nil {
		return "", ""
	}
	sign = strings.TrimSpace(markupTag.ReplaceAllString(*node.MathML, ""))
	if len([]rune(sign)) != 1 || !strings.Contains(bulletSigns, sign) {
		return "", ""
	}
	return *label.Node, sign
}

// hiddenBullet hides the formula of a list's bullet from assistive technology; the page shows it as before.
func (p *Paper) hiddenBullet(html string, span *paperdoc.Span) string {
	if span.Type != "math" || span.Node == nil || !p.bullets[*span.Node] || strings.Count(html, "<math") != 1 {
		return html
	}
	html = strings.Replace(html, "<math", `<span aria-hidden="true"><math`, 1)
	return strings.Replace(html, "</math>", "</math></span>", 1)
}
