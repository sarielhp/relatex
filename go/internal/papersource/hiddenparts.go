package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/formulatex"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Parts of a formula in the paper's white are room, not signs: \mathbb{H}(\Gamma)_{\textcolor{white}{D}} := … lines a display up as \phantom
// does (papers3/0582). The words an author hid so are invisible on the page (decision 113); hideWhiteParts makes such a part of a formula an
// mphantom, which every output draws as room and none says.

// undrawnParents are the elements whose children have places of their own: a cell cannot be wrapped, what is in it can.
var undrawnParents = []string{"mtable", "mtr", "mlabeledtr"}

func hideWhiteParts(document *paperdoc.Document, unreadGrounds map[string]bool) {
	hidden := provenHidden(document, unreadGrounds)
	if len(hidden) == 0 {
		return
	}
	changed := false
	for _, node := range document.Nodes {
		if node != nil && node.Type == "math" && node.MathML != nil && len(node.MathGrounds) == 0 {
			changed = hideParts(node, hidden) || changed
		}
	}
	if changed {
		keepFormerFormulas(document)
	}
}

// provenHidden are the inks nothing is painted behind in the whole paper: hidden for words, set on no fill of the author, and with no ground
// behind them in the PDF, known or not (an image). Otherwise a white part may well be read, on the ground of a box the document does not know.
func provenHidden(document *paperdoc.Document, unreadGrounds map[string]bool) map[string]bool {
	hidden, backdrops := contrast.HiddenOf(document), contrast.DocumentBackdropsOf(document)
	paint, _ := document.Extra["text_paint"].(map[string]any)
	inks := contrast.InksOf(document)
	for ink := range hidden {
		if paint["canvas"] != nil || unreadGrounds[ink] || len(backdrops[ink]) > 0 || len(contrast.PageKinds(inks[ink])) != len(inks[ink]) {
			delete(hidden, ink)
		}
	}
	return hidden
}

// hideParts wraps a formula's hidden parts, and reports whether it did. A formula that is hidden as a whole, or has a hidden part with another
// colour in it, stays.
func hideParts(node *paperdoc.Node, hidden map[string]bool) (changed bool) {
	paths := []string{}
	for _, ink := range node.MathColors {
		if hidden[ink.Color] {
			paths = append(paths, ink.Path)
		}
	}
	if len(paths) == 0 || slices.ContainsFunc(node.MathColors, func(ink mathml.Ink) bool {
		return slices.ContainsFunc(paths, func(path string) bool { return path == "/math" || strings.HasPrefix(ink.Path, path+"/") })
	}) {
		return false
	}
	root := mathml.ParsePaper(*node.MathML)
	parts, places := []*mathml.Node{}, map[string]*mathml.Node{}
	parents := map[*mathml.Node]*mathml.Node{}
	mathml.VisitPaths(root, nodeName, func(element *mathml.Node, path string) {
		places[path] = element
		for _, child := range element.Elements() {
			parents[child] = element
		}
		if slices.Contains(paths, path) {
			parts = append(parts, element)
		}
	})
	for _, part := range parts {
		hideElement(part, parents[part])
	}
	node.MathColors = slices.DeleteFunc(node.MathColors, func(ink mathml.Ink) bool { return hidden[ink.Color] })
	followPaths(node, root, places)
	var builder strings.Builder
	writeMathMLNode(&builder, root)
	if node.MathMLFormer == "" {
		node.MathMLFormer = *node.MathML
	}
	node.MathML = new(builder.String())
	if formula, err := formulatex.Write(*node.MathML); err == nil && node.FormulaTeX != nil {
		node.FormulaTeX["text"] = formula.Text // the same TeX, the part in a \phantom
	}
	return true
}

// followPaths rewrites the places recorded for the elements of a formula (their colours, the rows of its arrays) after it was changed.
func followPaths(node *paperdoc.Node, root *mathml.Node, places map[string]*mathml.Node) {
	now := map[*mathml.Node]string{}
	mathml.VisitPaths(root, nodeName, func(element *mathml.Node, path string) { now[element] = path })
	for index, ink := range node.MathColors {
		node.MathColors[index].Path = now[places[ink.Path]]
	}
	node.MathColors = canonicalInks(node.MathColors, root)
	for index, row := range node.ArrayRows {
		node.ArrayRows[index].Path = now[places[row.Path]]
	}
}

// canonicalInks are the colours on the outermost elements that have them alone, nil without one.
func canonicalInks(colors []mathml.Ink, root *mathml.Node) []mathml.Ink {
	if len(colors) == 0 {
		return nil
	}
	inks := []mathml.Ink{}
	for _, token := range mathml.InkTokens(root) {
		inks = append(inks, mathml.Ink{Path: token.Path, Color: mathml.InkAt(colors, token.Path)})
	}
	return mathml.HoistInks(inks)
}

func nodeName(node *mathml.Node) string { return node.Name }

// hideElement puts an element into an mphantom: a table, its rows and cells keep their places, and what the cells hold goes into one each. A
// script becomes one of nothing behind its base, for a reader says an empty index, and a bracket with one closes no pair for it.
func hideElement(element, parent *mathml.Node) {
	whole := element.Name == "mtable" && len(parent.Elements()) > 1 // a sign among others (an arrow over letters), not the lines of a display
	if !whole && (element.Name == "mtd" || slices.Contains(undrawnParents, element.Name)) {
		for _, child := range element.Elements() {
			hideElement(child, element)
		}
		return
	}
	hidden := &mathml.Node{Name: "mphantom", Children: []*mathml.Node{element}}
	if (parent.Name == "msub" || parent.Name == "msup") && parent.Elements()[1] == element {
		base := parent.Elements()[0]
		hidden.Children = []*mathml.Node{{Name: parent.Name, Children: []*mathml.Node{{Name: "mrow"}, element}}}
		parent.Name, parent.Attrs, parent.Children = "mrow", nil, []*mathml.Node{base, hidden}
		return
	}
	parent.Children[slices.Index(parent.Children, element)] = hidden
}
