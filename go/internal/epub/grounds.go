package epub

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// blackInk is the colour of a rule that names none, where it is a ground behind text.
const blackInk = "#000000"

// markGrounds gives a ground without a colour (the rule TeX draws behind the text of a black
// \colorbox) the marks of any author fill, when visible text is printed on it; on the page it is
// painted in the text colour, a solid bar behind the same colour. A box with nothing on it (a QED
// square, a blackened blank) stays painted.
func markGrounds(root *pagetree.Node) {
	root.Walk(func(n *pagetree.Node) {
		for index, child := range n.Children {
			if isBlankGround(child) && printedOn(n.Children[index+1:]) {
				markFill(child)
			}
		}
	})
}

// isBlankGround reports a ground rule that names no colour.
func isBlankGround(n *pagetree.Node) bool {
	kind, _ := n.Attr("data-kind")
	_, coloured := n.Attr("data-color")
	return kind == "rule" && !coloured && isGround(n)
}

func markFill(rule *pagetree.Node) {
	name := strings.TrimPrefix(blackInk, "#")
	style, _ := rule.Attr("style")
	rule.SetAttr("style", strings.Replace(style, "background:currentColor", "background:var(--fill-"+name+",transparent)", 1))
	rule.SetAttr("data-color", blackInk)
	rule.SetAttr("data-fill-box", name)
}

// printedOn reports visible text on a black ground before the spans after it, up to the next rule:
// a formula set right on it (formulas carry no fill mark), or text the page marks as on that fill.
func printedOn(after []*pagetree.Node) bool {
	if len(after) > 0 && isFormula(after[0]) {
		return true
	}
	for _, span := range after {
		if kind, _ := span.Attr("data-kind"); kind == "rule" {
			return false
		}
		if hasTextOnFill(span, strings.TrimPrefix(blackInk, "#")) {
			return true
		}
	}
	return false
}

// unjoined lists spans with the children of each nowrap wrapper (data-join) and of each citation
// link's run (data-citation-run) of each reference's (data-reference-run) and of each web link's (data-web-run) in its place.
func unjoined(spans []*pagetree.Node) []*pagetree.Node {
	result := []*pagetree.Node{}
	for _, span := range spans {
		if hasAttr(span, "data-join") || hasAttr(span, "data-citation-run") || hasAttr(span, "data-reference-run") ||
			hasAttr(span, "data-web-run") {
			result = append(result, unjoined(span.Children)...)
			continue
		}
		result = append(result, span)
	}
	return result
}

func isFormula(n *pagetree.Node) bool {
	kind, _ := n.Attr("data-kind")
	return kind == "math"
}

func hasTextOnFill(span *pagetree.Node, fill string) bool {
	found := false
	span.Walk(func(n *pagetree.Node) {
		box, _ := n.Attr("data-fill-box")
		text, _ := n.Attr("data-fill")
		found = found || (box == fill || text == fill) && strings.TrimSpace(n.TextContent()) != ""
	})
	return found
}

// isGround reports whether a rule of the page has the geometry of a fill behind the following
// text (contrast.FillOfSpan).
func isGround(n *pagetree.Node) bool {
	sizes := map[string]any{}
	for _, key := range []string{"width_sp", "height_sp", "depth_sp", "margin_left_sp", "margin_right_sp"} {
		value, _ := n.Attr("data-" + strings.ReplaceAll(key, "_", "-"))
		size, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return false
		}
		sizes[key] = size
	}
	color := blackInk
	return contrast.FillOfSpan(&paperdoc.Span{Type: "rule", Color: &color, Extra: sizes}) != ""
}
