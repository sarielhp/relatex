package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// TestSplitUseResolvesAsOneUnit: \eqref{61} of {NLS$_a$} prints "NLS" as a reference span and $_a$
// as a formula holding the piece "a" (papers4/1172). The pieces spell NLSa: both link the target
// and the formula takes the link. Pieces spelling another number stay unresolved.
func TestSplitUseResolvesAsOneUnit(t *testing.T) {
	for words, linked := range map[string]bool{"NLS": true, "NL": false} {
		references := omap.New[any, *ReferenceRecord]()
		references.Set(int64(3), &ReferenceRecord{Target: "61", Selector: `\@firstoffive`})
		math := &Span{Type: "math", Occurrence: "m1", Formula: int64(1)}
		text := &Span{Type: "reference", ID: "r1", Reference: int64(3), Text: words, HasText: true, Target: "61"}
		inner := &Span{Type: "reference", ID: "r1", Reference: int64(3), Text: "a", HasText: true, Target: "61"}
		e := &Evidence{
			references:     references,
			targets:        []*Target{{Label: "61", Number: "{NLS$_a$}", Block: "b1"}},
			blocks:         []*Block{{ID: "b2", Content: []*Span{text, math}}},
			mathReferences: []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{inner}}},
			enclosingLinks: map[any]enclosingLink{"m1": {reference: int64(3), span: math}},
		}
		e.resolveReferences()
		got := math.Link != nil
		if linked && (!got || len(e.diagnostics) != 0 || text.TargetBlock != "b1" || inner.TargetBlock != "b1") {
			t.Errorf("%s: math %+v text %+v diagnostics %v", words, math, text, e.diagnostics)
		}
		if !linked && (got || len(e.diagnostics) == 0) {
			t.Errorf("%s: math %+v diagnostics %v", words, math, e.diagnostics)
		}
	}
}

// A literal number set in several faces ({(\emph{a})} prints "(", "a" and ")", hunt 1510.06879) is one use
// of its label: its text pieces, joined, spell the number, and then they all link the target; pieces
// that spell another number stay unresolved text.
func TestSplitUseOfALiteralNumberInSeveralFaces(t *testing.T) {
	for _, test := range []struct {
		pieces []string
		linked bool
	}{{[]string{"(", "a", ")"}, true}, {[]string{"(", "\u2009a", ")"}, true}, {[]string{"(", "b", ")"}, false}} {
		references := omap.New[any, *ReferenceRecord]()
		references.Set(int64(3), &ReferenceRecord{Target: "en", Selector: `\@firstoffive`})
		spans := []*Span{}
		for _, piece := range test.pieces {
			spans = append(spans, &Span{Type: "reference", ID: "r1", Reference: int64(3), Text: piece, HasText: true, Target: "en"})
		}
		e := &Evidence{
			references: references,
			targets:    []*Target{{Label: "en", Number: `{{(\emph  {a})}}`, Block: "b1"}},
			blocks:     []*Block{{ID: "b2", Content: spans}},
		}
		e.resolveReferences()
		linked := true
		for _, span := range spans {
			linked = linked && span.TargetBlock == "b1"
		}
		if linked != test.linked || (test.linked && len(e.diagnostics) != 0) {
			t.Errorf("%v: linked %v, diagnostics %v", test.pieces, linked, e.diagnostics)
		}
	}
}
