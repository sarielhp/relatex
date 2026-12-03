package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// TestGreekTagUseInTwoFormulas: \ref of an equation tagged \tag{$R$\textsubscript{$\nu$}} prints
// "R" and "ν" as two formulas and no text; the pieces, joined, spell the tag's glyphs (Greek is valid
// in \tag text, decision 2026-11-18), so the use resolves and both formulas take the link.
func TestGreekTagUseInTwoFormulas(t *testing.T) {
	references := omap.New[any, *ReferenceRecord]()
	references.Set(int64(3), &ReferenceRecord{Target: "A", Selector: `\@firstoffive`})
	first := &Span{Type: "math", Occurrence: "m1", Formula: int64(1)}
	second := &Span{Type: "math", Occurrence: "m2", Formula: int64(2)}
	r := &Span{Type: "reference", ID: "r1", Reference: int64(3), Text: "R", HasText: true, Target: "A"}
	nu := &Span{Type: "reference", ID: "r2", Reference: int64(3), Text: "ν", HasText: true, Target: "A"}
	e := &Evidence{
		references:     references,
		targets:        []*Target{{Label: "A", Number: `{$R$\textsubscript{$\nu$}}`, Block: "b1"}},
		blocks:         []*Block{{ID: "b2", Content: []*Span{first, second}}},
		mathReferences: []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{r}}, {Occurrence: "m2", Content: []*Span{nu}}},
		enclosingLinks: map[any]enclosingLink{"m1": {reference: int64(3), span: first}, "m2": {reference: int64(3), span: second}},
	}
	e.resolveReferences()
	if first.Link == nil || second.Link == nil || len(e.diagnostics) != 0 || r.TargetBlock != "b1" || nu.TargetBlock != "b1" {
		t.Errorf("first %+v second %+v diagnostics %v", first, second, e.diagnostics)
	}
}
