package epub

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/pagetree"
)

// A formula's parts keep the author's colours in the package as words do (decision 208): a hue readable on a white page
// and a near-black one, or on the author's ground. A black part is the reader's own text colour, which nothing can name
// inside an element with a colour; so a colour stands only on elements without a black part.

// paintParts writes the colours of a formula's parts on the ground behind it ("" the reader's page).
func (p *painter) paintParts(math *pagetree.Node, ground string) {
	coloured := false
	p.paintCells(math)
	math.Walk(func(n *pagetree.Node) { coloured = coloured || n != math && inkVariable(n) != "" })
	if !coloured && inkVariable(math) == "" {
		return
	}
	inks := map[*pagetree.Node]string{}
	common := p.partInks(math, ground, "", inks)
	p.placeInks(math, common, inks)
}

// paintCells gives the letters in the painted cells of a formula's arrays (colortbl) the ink that reads on the cell's ground, black
// included: the ground stays when the reader's page is dark.
func (p *painter) paintCells(math *pagetree.Node) {
	math.Walk(func(cell *pagetree.Node) {
		ground := cellGround(cell)
		if ground == "" {
			return
		}
		cell.Walk(func(n *pagetree.Node) {
			if n == cell || inkVariable(n) != "" {
				setColours(n, inkOn(p.sourceInk(n), ground), "")
			}
		})
	})
}

// cellGround is the ground of a painted cell of a formula's array, as its hex digits; "" for any other element.
func cellGround(n *pagetree.Node) string {
	if n.Name != "mtd" {
		return ""
	}
	style, _ := n.Attr("style")
	for declaration := range strings.SplitSeq(style, ";") {
		if color, ok := strings.CutPrefix(declaration, "background-color:#"); ok {
			return color
		}
	}
	return ""
}

// partInks finds what each element of a formula shows its ink in: the CSS colour all of it has, "" for black, mixedInk
// for several, noInk for none. outer is the colour the element inherits.
func (p *painter) partInks(n *pagetree.Node, ground, outer string, inks map[*pagetree.Node]string) string {
	if inkVariable(n) != "" {
		outer = p.partInk(n, ground)
	}
	common := noInk
	_, rule := n.Attr("mathbackground")
	text := ""
	if !slices.ContainsFunc(n.Children, func(child *pagetree.Node) bool { return child.Name != "" }) {
		text = n.TextContent()
	}
	if mathml.DrawsInk(n.Name, text, rule) {
		common = outer
	}
	for _, child := range n.Children {
		if child.Name == "" || child.Name == "annotation" || cellGround(child) != "" {
			continue
		}
		switch own := p.partInks(child, ground, outer, inks); {
		case common == noInk:
			common = own
		case own != noInk && own != common:
			common = mixedInk
		}
	}
	inks[n] = common
	return common
}

const (
	noInk    = "none"
	mixedInk = "mixed"
)

// partInk is the CSS colour of a coloured element on the ground, "" when it is the text's own there.
func (p *painter) partInk(n *pagetree.Node, ground string) string {
	source := p.sourceInk(n)
	if ground != "" {
		if ink := inkOn(source, ground); ink != inkOn("", ground) {
			return ink
		}
		return ""
	}
	if _, hue := readerShade(source); !hue {
		return ""
	}
	if name, ok := strings.CutPrefix(strings.TrimSuffix(inkVariable(n), ")"), "var("); ok && p.palette.fillInks[name] != "" {
		return inkVariable(n)
	}
	shade, _ := readerShade(source)
	return shade
}

// placeInks writes each colour on the outermost elements that have it alone and removes the page's. A line of a
// fraction or radical whose parts differ from it is drawn in the text's colour.
func (p *painter) placeInks(n *pagetree.Node, common string, inks map[*pagetree.Node]string) {
	if inkVariable(n) != "" {
		cutInk(n)
	}
	if common != mixedInk && common != noInk && common != "" {
		setColours(n, common, "")
	}
	for _, child := range n.Children {
		if child.Name == "" || cellGround(child) != "" {
			continue
		}
		own := inks[child]
		if common != mixedInk {
			own = noInk
		}
		p.placeInks(child, own, inks)
	}
}

// cutInk removes a node's own text colour.
func cutInk(n *pagetree.Node) {
	setColours(n, "", "")
	if style, _ := n.Attr("style"); style == "" {
		n.Attrs = slices.DeleteFunc(n.Attrs, func(a pagetree.Attribute) bool { return a.Name == "style" })
	}
}
