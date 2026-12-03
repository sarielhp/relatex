package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

const raisedStar = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>⋆</mo></msup></math>`

const lStar = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>L</mi><mo>⋆</mo></msup></math>`

// Case 20261124-cov4-elsarticle-author-two-addresses-fn: elsarticle's \tnotemark prints $^{\star}$ after the title, the
// mark of the title note \tnotetext set; it is no title text. A formula with a base, or a raised symbol no title note
// prints, stays.
func TestTitleNoteMarkIsTheRaisedMarkOfATitleNote(t *testing.T) {
	m1 := raisedStar
	nodes := map[string]*paperdoc.Node{"b": block("paragraph", "Two", "$1"), "m1": {MathML: &m1}}
	document := documentOf(nodes, "b")
	if got, err := titleNoteMark([]string{"⋆"}, document, "b"); err != nil || got != "⋆" {
		t.Errorf("mark %q, want ⋆", got)
	}
	if got, err := titleNoteMark([]string{"†"}, document, "b"); err != nil || got != "" {
		t.Errorf("a mark no title note prints: %q", got)
	}
	m2 := lStar
	nodes["m1"] = &paperdoc.Node{MathML: &m2}
	if got, err := titleNoteMark([]string{"⋆"}, document, "b"); err != nil || got != "" {
		t.Errorf("a formula with a base: %q", got)
	}
}
