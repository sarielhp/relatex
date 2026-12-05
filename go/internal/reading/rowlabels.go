package reading

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// printedRowLabel: the collector binds an align row's label to the row with the label's \row@
// index among the rows it reads, and amsmath's \row@ counts rows the collector never reads (an
// empty "& \notag" row, second cohort 268), or the label stands in an unnumbered row whose number
// the next row prints (\label before the first row, papers5/1373). When the recorded row does not
// print the label's number and exactly one other row of the same alignment prints "(number)",
// the label names that row, as the printed number and amsmath's anchor do. The rows of the alignment are the
// formulas the print tree sets as lines of the label's display (without the tree none: the label keeps its row).
func (e *Evidence) printedRowLabel(label *LabelRecord) *LabelRecord {
	number := evidence.LiteralNumber(label.Number)
	formula := label.Formula
	if !truthy(label.MathRow) || !truthy(formula) || number == nil || *number == "" {
		return label
	}
	tag := "(" + *number + ")"
	if e.formulaPrintsTag(formula, tag) {
		return label
	}
	printing := []any{}
	for _, place := range e.formulaTree.InDisplay(asInt(label.Entity)) {
		if e.formulaPrintsTag(place.Formula, tag) {
			printing = append(printing, place.Formula)
		}
	}
	if len(printing) != 1 {
		return label
	}
	cp := *label
	cp.Formula = printing[0]
	cp.MathRow = int64(1)
	return &cp
}

// formulaPrintsTag: one of the formula's row label cells prints tag.
func (e *Evidence) formulaPrintsTag(formula any, tag string) bool {
	return slices.ContainsFunc(labelCellTexts(e.mathMLOf(formula)), func(text string) bool {
		return fold.PlainTag(text) == fold.PlainTag(tag)
	})
}

// labelCellTexts are the texts of a formula's row label cells (labelCellText), in order.
func labelCellTexts(source string) []string {
	if !strings.Contains(source, `intent=":equation-label"`) {
		return nil
	}
	root, err := xmltree.Parse(source)
	if err != nil {
		return nil
	}
	texts := []string{}
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		for _, child := range node.Elements() {
			if child.Name == "mtd" && child.Attrs["intent"] == ":equation-label" {
				texts = append(texts, labelCellText(child, false))
				continue
			}
			walk(child)
		}
	}
	walk(root)
	return texts
}
