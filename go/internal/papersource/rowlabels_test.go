package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestTheLabelOfARowIsReadAgain(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd intent=":equation-label"><mtext>(for </mtext>` +
		`<mrow class="tag-formula"><mi>𝕊</mi></mrow><mtext>)</mtext></mtd><mtd><mi>𝑥</mi></mtd></mtr></mtable></math>`
	for former, want := range map[string]string{"": "(for S)", "earlier": "(for 𝕊)"} {
		math := &paperdoc.Node{ID: "m", Type: "math", MathML: &source, MathMLFormer: former, Children: []string{"r"}}
		row := &paperdoc.Node{ID: "r", Type: "math_row", Tag: new("(for S)"), HasTag: true}
		rereadRowLabels(&paperdoc.Document{Nodes: map[string]*paperdoc.Node{"m": math, "r": row}})
		if *row.Tag != want {
			t.Errorf("label = %q, want %q", *row.Tag, want)
		}
	}
}
