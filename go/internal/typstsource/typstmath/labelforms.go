package typstmath

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/mathml"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// LabelForms are the tags of a table's rows that hold a formula, as Typst text: \tag{for $r = \frac{a}{b}$} prints a fraction, which
// the tag's characters do not say (books/0004). "" is a row whose tag is its text (LabelTags), nil a formula that is no single table.
func (m *MathWriter) LabelForms(markup string) []string {
	root := parseMath(markup)
	if root == nil {
		return nil
	}
	children := root.Elements()
	if len(children) != 1 || children[0].Name != "mtable" {
		return nil
	}
	forms := []string{}
	for _, row := range children[0].Elements() {
		form := ""
		for _, cell := range row.Elements() {
			if cell.Attrs["intent"] == ":equation-label" {
				form = m.labelForm(cell)
			}
		}
		forms = append(forms, form)
	}
	return forms
}

// labelForm is a tag of words and formulas side by side, "" for any other. The formula of a tag that TeX set with its row stands in the cell
// without a wrapper of its own (mathml.MergeMixedTagFormulas).
func (m *MathWriter) labelForm(cell *xmltree.Node) string {
	parts := cell.Elements()
	isFormula := func(part *xmltree.Node) bool { return part.Attrs["class"] == mathml.TagFormulaClass }
	merged := !slices.ContainsFunc(parts, isFormula)
	if merged && !wordsBesideMath(parts) {
		return ""
	}
	around, whole := m.size, m.whole
	defer func() { m.size, m.whole = around, whole }()
	m.size, m.whole = textSize, textSize
	form := strings.Builder{}
	for at := 0; at < len(parts); at++ {
		switch part := parts[at]; {
		case merged && part.Name != "mtext":
			end := at + 1
			for end < len(parts) && parts[end].Name != "mtext" {
				end++
			}
			form.WriteString("$" + m.labelFormula(parts[at:end]) + "$")
			at = end - 1
		case isFormula(part):
			form.WriteString("$" + m.labelFormula(part.Elements()) + "$")
		case part.Name == "mtext":
			form.WriteString(strtext.Escape(strings.ReplaceAll(part.Content(), "\u00a0", " "))) // MathML's blank at the end of a text
		default:
			return ""
		}
	}
	return strtext.Strip(form.String())
}

// wordsBesideMath reports whether the parts are words and the signs of a formula.
func wordsBesideMath(parts []*xmltree.Node) bool {
	words := func(part *xmltree.Node) bool {
		return part.Name == "mtext" && strings.ContainsFunc(part.Content(), unicode.IsLetter)
	}
	signs := func(part *xmltree.Node) bool { return part.Name != "mtext" && part.Name != "mspace" }
	return slices.ContainsFunc(parts, words) && slices.ContainsFunc(parts, signs)
}

// labelFormula is a formula of a tag. TeX sets it as in a line, and Typst in the size of the display around it.
func (m *MathWriter) labelFormula(nodes []*xmltree.Node) string {
	text := strings.TrimSpace(m.sequence(nodes))
	if slices.ContainsFunc(nodes, sizeShows) {
		return sizeFunctions[textSize] + "(" + argument(text) + ")"
	}
	return text
}
