package mathml

import (
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// TagFormulaClass marks a formula a display's tag typesets, kept as MathML in the row's label cell
// (\tag{by computation for $\rec{\Sn^1}$}, books/0007; decided 2026-11-09): the label is its text
// runs (mtext) and these formulas (tex/relatex-external-equations.lua).
const TagFormulaClass = "tag-formula"

// LabelText is the printed text of an equation-label cell: its mtext children and the glyphs of
// its tag formulas, in order, stripped. A no-break space at a run's edge (kept so MathML does not
// trim it beside a formula) reads as a space. Other math in a label cell (luamml's own tags, and
// the spliced math of a merged tag, MergeMixedTagFormulas) is not read, as before.
func LabelText(cell *Node) string {
	var builder strings.Builder
	for _, child := range cell.Elements() {
		if child.Name == "mtext" || (child.Name == "mrow" && child.Attr("class") == TagFormulaClass) {
			child.writeText(&builder)
		}
	}
	return strings.Trim(strings.ReplaceAll(builder.String(), "\u00a0", " "), " \t\n\v\f\r\x00")
}

// HasMixedTagLabel reports whether a row's label cell typesets words and math: a direct mtext
// child holding a letter beside a tag-formula mrow (the same direct-child reading
// reading.labelCellText makes of the cell's text).
func HasMixedTagLabel(source string) bool {
	root, ok := parseMixedTag(source)
	return ok && len(mixedTagCells(root)) > 0
}

// MergeMixedTagFormulas splices the tag math of every mixed tag in source into its label
// cell, keeping words and math together in the cell as printed: the tag formula's children
// stand in the cell in its place, so the math is part of the row's formula, not a formula of
// its own beside it (a row TeX set as one formula, noteMergedTagRow in reading). A tag of
// math alone (\tag{$A'$}) or of math joined by punctuation (\tag{$R_1$-$R_2$}) keeps its tag
// formula. Source without a mixed tag, or not paper MathML, is returned unchanged.
func MergeMixedTagFormulas(source string) string {
	root, ok := parseMixedTag(source)
	if !ok {
		return source
	}
	cells := mixedTagCells(root)
	if len(cells) == 0 {
		return source
	}
	for _, cell := range cells {
		children := []*Node{}
		for _, child := range cell.Children {
			if !child.text && child.Name == "mrow" && child.Attr("class") == TagFormulaClass {
				children = append(children, child.Children...)
				continue
			}
			children = append(children, child)
		}
		cell.Children = children
	}
	var builder strings.Builder
	writeNode(&builder, root)
	return builder.String()
}

// parseMixedTag reads source as paper MathML for the mixed-tag walk; a failure (source the
// paper parser rejects) reads as no mixed tag, never a stage failure.
func parseMixedTag(source string) (root *Node, ok bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, failure := recovered.(stagefail.Failure); !failure {
				panic(recovered)
			}
			root, ok = nil, false
		}
	}()
	return ParsePaper(source), true
}

// mixedTagCells are the equation-label cells of root that typeset words beside tag math: a
// direct mtext child holding a letter and a direct tag-formula mrow.
func mixedTagCells(root *Node) []*Node {
	cells := []*Node{}
	var walk func(node *Node)
	walk = func(node *Node) {
		for _, child := range node.Elements() {
			if child.Name == "mtd" && child.Attr("intent") == ":equation-label" && isMixedTagCell(child) {
				cells = append(cells, child)
				continue
			}
			walk(child)
		}
	}
	walk(root)
	return cells
}

func isMixedTagCell(cell *Node) bool {
	words, formula := false, false
	for _, child := range cell.Elements() {
		switch {
		case child.Name == "mtext":
			var text strings.Builder
			child.writeText(&text)
			for _, r := range text.String() {
				if unicode.IsLetter(r) {
					words = true
				}
			}
		case child.Name == "mrow" && child.Attr("class") == TagFormulaClass:
			formula = true
		}
	}
	return words && formula
}

var (
	textEscapes = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	attrEscapes = strings.NewReplacer("&", "&amp;", "<", "&lt;", `"`, "&quot;")
)

// writeNode serializes a MathML tree back to the string form the converter writes: attributes
// in order, an element without children self-closed.
func writeNode(builder *strings.Builder, node *Node) {
	if node.text {
		builder.WriteString(textEscapes.Replace(node.Text))
		return
	}
	name := node.Name
	if node.Prefix != "" {
		name = node.Prefix + ":" + name
	}
	builder.WriteByte('<')
	builder.WriteString(name)
	for _, attribute := range node.Attrs {
		builder.WriteByte(' ')
		builder.WriteString(attribute.Expanded())
		builder.WriteString(`="`)
		builder.WriteString(attrEscapes.Replace(attribute.Value))
		builder.WriteByte('"')
	}
	if len(node.Children) == 0 {
		builder.WriteString("/>")
		return
	}
	builder.WriteByte('>')
	for _, child := range node.Children {
		writeNode(builder, child)
	}
	builder.WriteString("</" + name + ">")
}

func (n *Node) writeText(builder *strings.Builder) {
	if n.text {
		builder.WriteString(n.Text)
		return
	}
	for _, child := range n.Children {
		child.writeText(builder)
	}
}
