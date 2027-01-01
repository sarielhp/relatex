package paperdoc

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// RuleAfter is a horizontal dividing rule printed in the PDF after a block, in the space before
// the following block: width as a share of the column in (0, 1], thickness in pt in (0, 1.5],
// and alignment ("center" or "left").
type RuleAfter struct {
	Width       float64
	ThicknessPt float64
	Align       string
}

// Map serializes RuleAfter as its JSON object.
func (r *RuleAfter) Map() map[string]any {
	return map[string]any{"width": r.Width, "thickness_pt": r.ThicknessPt, "align": r.Align}
}

func (node *Node) readRuleAfter(f *fields) {
	raw, ok := f.rest["rule_after"].(map[string]any)
	if !ok {
		return
	}
	if len(raw) != 3 {
		return
	}
	width, okW := canonjson.AsNumber(raw["width"])
	thickness, okT := canonjson.AsNumber(raw["thickness_pt"])
	align, okA := raw["align"].(string)
	if !okW || !okT || !okA {
		return
	}
	node.RuleAfter = &RuleAfter{Width: width, ThicknessPt: thickness, Align: align}
	delete(f.rest, "rule_after")
}

// ruledTypes are the blocks a dividing rule stands behind. A float has it when the document has the float between the text and the block
// after the rule, and print has it elsewhere.
var ruledTypes = []string{"paragraph", "heading", "figure_float", "table_float"}

// validateRuleAfterDoc checks rule_after, the size of a formula, the close paragraphs and the panels on every node of doc.
func validateRuleAfterDoc(doc *Document) {
	if doc == nil {
		return
	}
	for _, id := range sortedKeys(doc.Nodes) {
		validateRuleAfter(doc.Nodes[id])
		validateTextSize(doc.Nodes[id])
		validateClose(doc, id)
		validatePanels(doc, id)
	}
}

func validateRuleAfter(node *Node) {
	if node == nil {
		return
	}
	if hasExtraKey(node.Extra, "rule_after") {
		fail("Invalid rule_after")
	}
	if node.RuleAfter == nil {
		return
	}
	if !slices.Contains(ruledTypes, node.Type) {
		fail("Only a paragraph, heading or float has a rule after")
	}
	r := node.RuleAfter
	if !finiteInRange(r.Width, 1) || !finiteInRange(r.ThicknessPt, 1.5) || (r.Align != "center" && r.Align != "left") {
		fail("Invalid rule_after")
	}
}

func finiteInRange(v, upper float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 && v <= upper
}
