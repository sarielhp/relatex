package papersource

import (
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// rereadRowLabels reads the labels of a display's rows again after its letters were written in the shapes the PDF prints: a label can hold
// a formula, \tag{by computation for $\rec{\Sn^1}$} (books/0007), and the row records its text.
func rereadRowLabels(document *paperdoc.Document) {
	for _, node := range document.Nodes {
		if node == nil || node.Type != "math" || node.MathMLFormer == "" || node.MathML == nil || len(node.Children) == 0 {
			continue
		}
		root := mathml.ParsePaper(*node.MathML)
		for index, id := range node.Children {
			row, element := document.Nodes[id], root.Row(index+1)
			if row == nil || row.Tag == nil || element == nil {
				continue
			}
			if cells := element.Elements(); len(cells) > 0 && cells[0].Attr("intent") == ":equation-label" {
				row.Tag = new(mathml.LabelText(cells[0]))
			}
		}
	}
}
