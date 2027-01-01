package epub

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/pagetree"
)

// One rule colours the package's text (decision 099, amendment 2026-12-21). For every visible
// leaf (text, formula, link, note mark, code) paintLeaves finds the author's ground behind it. A
// leaf on a ground gets an ink of its own that reads at 4.5:1 there, the source's when it does,
// else black or white, and carries the ground itself. A leaf on the reader's page takes no black
// or white of ours: it inherits, or keeps its hue (readerShade).

// emSP is half of the size of 10 pt text, the advance estimate of one character (contrast).
const halfEmSP = 327680.0

// groundRun is a fill box TeX drew before the text on it: its colour, width and what has been set.
type groundRun struct {
	fill       string
	width, pen float64
}

type painter struct {
	palette palette
	// formulas counts the formulas on a ground, whose ink the document does not record.
	formulas int
}

// paintLeaves colours the leaves below root and returns how many formulas got an ink chosen here.
func paintLeaves(root *pagetree.Node, colours palette) int {
	p := &painter{palette: colours}
	p.paint(root, "", pdfBlack)
	return p.formulas
}

// paint colours a node on the ground around it ("" the reader's page), with the source's ink there.
func (p *painter) paint(n *pagetree.Node, ground, source string) {
	if n.Name == "svg" || n.Name == "style" || n.Name == "script" || n.Name == "head" {
		return
	}
	if marked := p.markedGround(n); marked != "" {
		ground = marked
	}
	if ink := p.sourceInk(n); ink != "" {
		source = ink
	}
	if n.Name == "math" || isFormula(n) {
		p.paintFormula(n, ground)
		return
	}
	if hasOwnText(n) {
		p.paintLeaf(n, ground, source)
	}
	p.outlineAreas(n)
	p.paintChildren(n, ground, source)
}

// paintChildren colours a node's children, following the fill boxes drawn among them: a child is
// on the innermost box that still reaches it, else on the ground around the node.
func (p *painter) paintChildren(n *pagetree.Node, ground, source string) {
	runs := []*groundRun{}
	for _, child := range unjoined(n.Children) {
		if kind, _ := child.Attr("data-kind"); kind == "rule" {
			if run := p.newRun(child); run != nil {
				runs = append(runs, run)
			}
			continue
		}
		advance := advanceOf(child)
		behind := ground
		for _, run := range runs {
			if run.pen+float64(advance/2) <= run.width {
				behind = run.fill
			}
			run.pen += advance
		}
		if marked := p.markedGround(child); marked != "" && marked != behind {
			runs = append(runs, &groundRun{fill: marked})
		}
		p.paint(child, behind, source)
	}
}

// newRun is the run a fill box starts, nil for a rule that is none.
func (p *painter) newRun(rule *pagetree.Node) *groundRun {
	fill, ok := rule.Attr("data-fill-box")
	width := sizeAttr(rule, "data-width-sp")
	if !ok || fill == p.palette.canvas || width <= 0 {
		return nil
	}
	return &groundRun{fill: fill, width: width}
}

func sizeAttr(n *pagetree.Node, name string) float64 {
	value, _ := n.Attr(name)
	size, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return size
}

// advanceOf estimates how far a span moves along its line, in scaled points.
func advanceOf(n *pagetree.Node) float64 {
	if kind, _ := n.Attr("data-kind"); kind == "image" || n.Name == "img" || n.Name == "svg" {
		return sizeAttr(n, "data-width-sp")
	}
	return float64(utf8.RuneCountInString(visibleText(n))) * halfEmSP
}

// visibleText is the text a node prints: a formula's annotation is not printed.
func visibleText(n *pagetree.Node) string {
	if n.Name == "" {
		return n.Text
	}
	if n.Name == "annotation" || n.Name == "annotation-xml" {
		return ""
	}
	var text strings.Builder
	for _, child := range n.Children {
		text.WriteString(visibleText(child))
	}
	return text.String()
}

func hasOwnText(n *pagetree.Node) bool {
	for _, child := range n.Children {
		if child.Name == "" && strings.TrimSpace(child.Text) != "" {
			return true
		}
	}
	return false
}

// markedGround is the fill the page itself states for a node, "" for none: its fill box, its
// uncoloured text's fill or the fill its ink is adjusted for. The canvas is the reader's page.
func (p *painter) markedGround(n *pagetree.Node) string {
	fill, _ := n.Attr("data-fill-box")
	if text, ok := n.Attr("data-fill"); ok && fill == "" {
		fill = text
	}
	if _, ground, ok := strings.Cut(strings.TrimSuffix(inkVariable(n), ")"), "-on-"); ok {
		fill = ground
	}
	if kind, _ := n.Attr("data-kind"); kind == "rule" || fill == p.palette.canvas {
		return ""
	}
	return fill
}

// inkVariable is the value of the node's own color declaration.
func inkVariable(n *pagetree.Node) string {
	style, _ := n.Attr("style")
	for declaration := range strings.SplitSeq(style, ";") {
		if name, value, ok := strings.Cut(declaration, ":"); ok && strings.TrimSpace(name) == "color" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// sourceInk is the ink the source gives a node's text, #rrggbb; "" when it states none.
func (p *painter) sourceInk(n *pagetree.Node) string {
	value := inkVariable(n)
	if _, ok := contrast.Parse(value); ok {
		return value
	}
	name, ok := strings.CutPrefix(strings.TrimSuffix(value, ")"), "var(--ink")
	if !ok {
		return ""
	}
	if name == "" || strings.HasPrefix(name, "-on-") {
		return pdfBlack
	}
	if ink := p.palette.fillInks["--ink"+name]; ink != "" {
		return ink
	}
	ink, _, _ := strings.Cut(strings.TrimPrefix(name, "-"), "-on-")
	return "#" + ink
}

// inkOn is the source's ink when it reads on the ground, else black or white, the better one.
func inkOn(source, ground string) string {
	fill, _ := contrast.Parse("#" + ground)
	if ink, ok := contrast.Parse(source); ok && contrast.Ratio(ink, fill) >= contrast.TextRatio {
		return source
	}
	if contrast.LightensOn(fill) {
		return whitePage
	}
	return pdfBlack
}

// paintLeaf gives a leaf on a ground its ink and that ground; on the reader's page it takes away
// an ink of ours without a hue and shades one with a hue.
func (p *painter) paintLeaf(n *pagetree.Node, ground, source string) {
	if ground != "" {
		setColours(n, inkOn(source, ground), ground)
		return
	}
	if ink := inkVariable(n); strings.HasPrefix(ink, "#") {
		shade, _ := readerShade(ink)
		setColours(n, shade, "")
	}
}

// paintFormula colours a formula on a ground, its parts in the author's colours (paintParts).
func (p *painter) paintFormula(n *pagetree.Node, ground string) {
	n.Walk(func(math *pagetree.Node) {
		if math.Name == "math" {
			p.paintParts(math, ground)
		}
	})
	if ground == "" || strings.TrimSpace(visibleText(n)) == "" {
		return
	}
	p.formulas++
	setColours(n, inkOn("", ground), ground)
}

// setColours replaces a node's colour declarations: the ink ("" none) and, with a ground, the
// ground it stands on.
func setColours(n *pagetree.Node, ink, ground string) {
	style, _ := n.Attr("style")
	kept := []string{}
	for declaration := range strings.SplitSeq(style, ";") {
		name, _, _ := strings.Cut(declaration, ":")
		switch strings.TrimSpace(name) {
		case "", "color":
		case "background", "background-color":
			if ground == "" {
				kept = append(kept, declaration)
			}
		default:
			kept = append(kept, declaration)
		}
	}
	if ink != "" {
		kept = append(kept, "color:"+ink)
	}
	if ground != "" {
		kept = append(kept, "background-color:#"+ground)
		n.SetAttr("data-fill-box", ground)
	}
	n.SetAttr("style", strings.Join(kept, ";"))
}

// outlineAreas draws the area fills of a table cell that holds text as outlines: where the text
// lies on such a shape (a highlight behind some words, a coloured bar) is not known, so it is not
// painted behind any.
func (p *painter) outlineAreas(cell *pagetree.Node) {
	if cell.Name != "td" && cell.Name != "th" || strings.TrimSpace(visibleText(cell)) == "" {
		return
	}
	cell.Walk(func(n *pagetree.Node) {
		if _, area := n.Attr("data-area-fill"); area {
			n.SetAttr("data-area-outline", "")
		}
	})
}
