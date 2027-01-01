package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The outer upright lines of an array that is all of a display, \begin{array}{|c|c|}, are the first and the last box of the display's own
// line, and the reading left each as a paragraph before and behind the formula, which draws them itself. Such a paragraph holds nothing
// but upright rules and is of the same flow item as the formula beside it.

// dropFormulaRules takes these paragraphs out of the document.
func (s *Source) dropFormulaRules(document *paperdoc.Document) {
	removed := map[string]bool{}
	for _, node := range document.Nodes {
		if node == nil {
			continue
		}
		for at, id := range node.Children {
			beside := node.Children[max(at-1, 0):min(at+2, len(node.Children))]
			if uprightRules(document.Nodes[id]) && slices.ContainsFunc(beside, func(other string) bool {
				return drawsRulesOf(document, document.Nodes[other], document.Nodes[id])
			}) {
				removed[id] = true
			}
		}
	}
	dropBlocks(document, removed)
}

// dropBlocks takes blocks out of the document.
func dropBlocks(document *paperdoc.Document, removed map[string]bool) {
	if len(removed) == 0 {
		return
	}
	drop := func(id string) bool { return removed[id] }
	for id := range removed {
		delete(document.Nodes, id)
	}
	for _, node := range document.Nodes {
		if node != nil {
			node.Children = slices.DeleteFunc(node.Children, drop)
		}
	}
	document.BlockOrder = slices.DeleteFunc(document.BlockOrder, drop)
	document.MainBlockOrder = slices.DeleteFunc(document.MainBlockOrder, drop)
}

// uprightRules: a paragraph of nothing but rules that are higher than wide.
func uprightRules(node *paperdoc.Node) bool {
	at := marks(node)
	return len(at) > 0 && !slices.ContainsFunc(at, func(index int) bool {
		span := node.Content[index]
		return span.Type != "rule" || span.WidthSP == nil || span.HeightSP == nil || span.DepthSP == nil ||
			*span.WidthSP >= *span.HeightSP+*span.DepthSP
	})
}

// drawsRulesOf: the display is of the flow items of the paragraph, and its formula draws rules.
func drawsRulesOf(document *paperdoc.Document, display, rules *paperdoc.Node) bool {
	if display == nil || display.Type != "display_math" || !sameFlowItems(flowOf(rules), flowOf(display)) {
		return false
	}
	return slices.ContainsFunc(display.Content, func(span *paperdoc.Span) bool {
		if span.Type != "math" || span.Node == nil {
			return false
		}
		formula := document.Nodes[*span.Node]
		return formula != nil && formula.MathML != nil && strings.Contains(*formula.MathML, "mathbackground=")
	})
}

// sameFlowItems: every item of the first runs is one of the others.
func sameFlowItems(runs, others [][3]int64) bool {
	return len(runs) > 0 && !slices.ContainsFunc(runs, func(run [3]int64) bool {
		return !slices.ContainsFunc(others, func(other [3]int64) bool { return other[0] == run[0] })
	})
}
