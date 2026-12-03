package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// blockStyle is the stylesheet of beamer blocks (decision 083, amendment 1): a block is a theorem
// box whose border names its family, alerted or example; its text keeps the PDF's own styles.
const blockStyle = `.block-alerted { border-left-color: var(--alert); }
.block-example { border-left-color: var(--proof); }
`

var blockFamilies = []string{"block", "alerted", "example"}

// BlockFamilyNode is a beamer block's template family (block, alerted, example), or "" for a node
// that is no block. A family relatex does not know reads as a plain block.
func BlockFamilyNode(node *paperdoc.Node) string {
	if node == nil || node.Type != "theorem" || node.Semantics == nil || node.Semantics.BeamerBlock == nil {
		return ""
	}
	family := *node.Semantics.BeamerBlock
	if slices.Contains(blockFamilies, family) {
		return family
	}
	return "block"
}

// blockCSS is blockStyle for a document holding a block, else nothing: a paper's page is unchanged.
func (p *Paper) blockCSS() string {
	for _, node := range p.doc.Nodes {
		if BlockFamilyNode(node) != "" {
			return blockStyle
		}
	}
	return ""
}

// blockUntitled: the block's title box was empty, so its first paragraph is body text.
func blockUntitled(node *paperdoc.Node) bool {
	if node == nil || node.Semantics == nil {
		return false
	}
	untitled, _ := node.Semantics.Extra["untitled"].(bool)
	return untitled
}

// blockFamilyNames are the names of an untitled block by its family (decision 167 amendment 4).
var blockFamilyNames = map[string]string{"block": "Block", "alerted": "Alert block", "example": "Example block"}

// blockNode renders a beamer block: a group named by its first paragraph, the block's title; an
// untitled block in an English page is named by its family.
func (p *Paper) blockNode(identifier string, node *paperdoc.Node, family string) string {
	classes := "theorem block"
	if family != "block" {
		classes += " block-" + family
	}
	label := ""
	if blockUntitled(node) && p.english() {
		label = " role=\"group\" aria-label=\"" + blockFamilyNames[family] + "\""
	}
	if len(node.Children) > 0 && !blockUntitled(node) {
		if first := p.node(node.Children[0]); first.Type == "paragraph" {
			label = " role=\"group\" aria-labelledby=\"" + htmlkit.Escape(node.Children[0]) + "\""
			if p.hasBlockTitle(first) {
				label += ` data-relatex-repeat="beamer-title"`
			}
		}
	}
	return "<div id=\"" + identifier + "\" data-structure=\"theorem\" data-block-family=\"" + family +
		"\" class=\"" + classes + "\"" + label + ">" + p.children(node) + "</div>"
}

// A title box can contain only rules or spaces. Its reference still labels the group,
// but there is no name to announce a second time.
func (p *Paper) hasBlockTitle(title *paperdoc.Node) bool {
	for _, span := range title.Content {
		if span.Text != nil && strings.TrimSpace(*span.Text) != "" {
			return true
		}
		if span.Type == "image" && span.Alt != nil && strings.TrimSpace(*span.Alt) != "" {
			return true
		}
		if span.Type == "math" && span.Node != nil {
			node := p.node(*span.Node)
			if node.MathML != nil && visibleText(*node.MathML) != "" {
				return true
			}
		}
	}
	return false
}
