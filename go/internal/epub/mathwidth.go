package epub

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathwidth"
	"github.com/sarielhp/relatex/internal/pagetree"
)

// The EPUB holds no script, so which formulas are wider than a narrow page is estimated from their MathML when it is
// written. Widths are in thousandths of the text size; the letters have about their widths in Latin Modern Math and
// STIX Two Math, the page's math fonts. The estimate was measured against Chromium at 320 CSS px (decision 094).

// narrowColumn is the width in CSS px of the page's text in a view 320 px wide, the narrowest that readers must allow
// for (WCAG 1.4.10), without the body's padding.
const narrowColumn = 296

// isWide estimates whether a formula is wider than its column of a narrow view, where its box scrolls. The bound errs
// on the side of a needless tab stop: of 1728 displays measured in twelve documents it misses none of the 1259 that
// overflow, and takes 88 of the 469 that fit.
func isWide(box *pagetree.Node, column int) bool {
	width := max(boxWidth(box), sharedRow(box)) * 16 / 1000
	return width*27/25+16 > column
}

// rowShare is the width in em that the rows of one alignment, each a display of its own, have in common.
var rowShare = regexp.MustCompile(`--row:\s*(\d+(?:\.\d+)?)em`)

// sharedRow is that width of a row: one that holds only its number is as wide as the others (papers6/0998); 0 for any other display.
func sharedRow(box *pagetree.Node) int {
	style, _ := box.Attr("style")
	found := rowShare.FindStringSubmatch(style)
	if _, aligned := box.Attr("data-aligned-row"); !aligned || found == nil {
		return 0
	}
	width, err := strconv.ParseFloat(found[1], 64)
	if err != nil {
		return 0
	}
	return int(width * 1000)
}

// boxWidth is the width of a formula's box: its formula, and the 5rem of a printed number that stands before the
// formula or beside one that is not a block. A number after a block formula lets it reach over its place.
func boxWidth(box *pagetree.Node) int {
	width, label := 0, 0
	for _, child := range mathwidth.Elements(box) {
		if kind, _ := child.Attr("data-kind"); kind == "text" {
			label = 5000
			if holdsBlock(box) && width > 0 {
				label = 0
			}
			continue
		}
		width += contentWidth(child)
	}
	return width + label
}

func contentWidth(n *pagetree.Node) int {
	switch n.Name {
	case "":
		return mathwidth.Text(n.Text)
	case "math":
		return mathwidth.Reach(n)
	}
	width := 0
	for _, child := range n.Children {
		width += contentWidth(child)
	}
	return width
}

func holdsBlock(box *pagetree.Node) bool {
	block := false
	box.Walk(func(n *pagetree.Node) {
		display, _ := n.Attr("display")
		block = block || n.Name == "math" && display == "block"
	})
	return block
}

// indentOf is what a list, a theorem or another block takes of the width of the text in it, by the page's stylesheet.
func indentOf(n *pagetree.Node) int {
	class, _ := n.Attr("class")
	classes := strings.Fields(class)
	switch {
	case n.Name == "ol" || n.Name == "ul" || n.Name == "dd" && !slices.Contains(classes, "description-body"):
		return 40
	case n.Name == "blockquote":
		return 80
	case slices.Contains(classes, "theorem") || slices.Contains(classes, "proof"):
		return 39
	case slices.Contains(classes, "framed"):
		return 34
	}
	return 0
}
