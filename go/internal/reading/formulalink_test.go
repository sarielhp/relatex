package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// TestFormulaInsideAHyperrefTextJoinsItsLink: \hyperref[dfn:a]{$c$-dense} prints a formula and
// words in one use; the words link as the author's name, and the formula, set wholly inside the
// use, takes the same link instead of staying outside it. A formula only partly inside the use
// (a node printed outside it) stays unlinked.
func TestFormulaInsideAHyperrefTextJoinsItsLink(t *testing.T) {
	references := omap.New[any, *ReferenceRecord]()
	references.Set(int64(3), &ReferenceRecord{Target: "dfn:a", Selector: `\hyperref`})
	for _, whole := range []bool{true, false} {
		math := &Span{Type: "math", Occurrence: "m1", Formula: int64(1)}
		words := &Span{Type: "reference", ID: "r2", Reference: int64(3), Text: "-dense", HasText: true, Target: "dfn:a"}
		inner := &Span{Type: "reference", ID: "r1", Reference: int64(3), Text: "c", HasText: true, Target: "dfn:a"}
		e := &Evidence{
			references:     references,
			targets:        []*Target{{Label: "dfn:a", Number: "2.1", Block: "b1"}},
			blocks:         []*Block{{ID: "b2", Content: []*Span{math, words}}},
			mathReferences: []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{inner}}},
		}
		pending := &pendingMath{}
		pending.noteEnclosing(&FlowItem{Reference: int64(3)})
		if !whole {
			pending.noteEnclosing(&FlowItem{})
		}
		pending.noteEnclosing(&FlowItem{Reference: int64(3)})
		if pending.enclosing != nil {
			e.enclosingLinks = map[any]enclosingLink{"m1": {reference: pending.enclosing, span: math}}
		}
		e.resolveReferences()
		link := math.Link
		if words.TargetBlock != "b1" || len(e.diagnostics) != 0 || inner.HasTargetBlock {
			t.Errorf("words %+v inner %+v diagnostics %v", words, inner, e.diagnostics)
		}
		if (link != nil) != whole || whole && (link.Target != "dfn:a" || link.TargetBlock != "b1") {
			t.Errorf("whole %v: math %+v", whole, math)
		}
	}
}

// TestMathNumberFormulaLinksToItsLabel: \eqref{A} of an equation tagged \tag{$A$} prints the
// number as a formula; the printed "A" verifies against the math number and the formula, set wholly
// inside the use, takes the label's link. A number that is literal leaves the formula unlinked.
func TestMathNumberFormulaLinksToItsLabel(t *testing.T) {
	for number, linked := range map[string]bool{"{$A$}": true, "{$B$}": false} {
		references := omap.New[any, *ReferenceRecord]()
		references.Set(int64(3), &ReferenceRecord{Target: "A", Selector: `\@firstoffive`})
		math := &Span{Type: "math", Occurrence: "m1", Formula: int64(1)}
		inner := &Span{Type: "reference", ID: "r1", Reference: int64(3), Text: "A", HasText: true, Target: "A"}
		e := &Evidence{
			references:     references,
			targets:        []*Target{{Label: "A", Number: number, Block: "b1"}},
			blocks:         []*Block{{ID: "b2", Content: []*Span{math}}},
			mathReferences: []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{inner}}},
			enclosingLinks: map[any]enclosingLink{"m1": {reference: int64(3), span: math}},
		}
		e.resolveReferences()
		got := math.Link != nil
		if linked && (!got || len(e.diagnostics) != 0 || inner.TargetBlock != "b1") {
			t.Errorf("%s: math %+v inner %+v diagnostics %v", number, math, inner, e.diagnostics)
		}
		if !linked && (got || len(e.diagnostics) != 1) {
			t.Errorf("%s: math %+v diagnostics %v", number, math, e.diagnostics)
		}
	}
}

// TestBracketedReferenceFormulaIsOneLink: $\eqref{x}$ of an equation tagged \tag{NLS$_a$} prints brackets
// and a math letter; the formula is the link. Anything but punctuation beside the number leaves it unlinked.
func TestBracketedReferenceFormulaIsOneLink(t *testing.T) {
	for source, linked := range map[string]bool{
		`<math><mtext>(NLS</mtext><msub><mrow/><mi>𝑎</mi></msub><mtext>)</mtext></math>`: true,
		`<math><mtext>(NLS</mtext><msub><mrow/><mi>𝑏</mi></msub><mtext>)</mtext></math>`: false,
		`<math><mi>𝑥</mi><mtext>(NLS</mtext><mi>𝑎</mi><mtext>)</mtext></math>`:           false,
	} {
		math := &Span{Type: "math", Occurrence: "m1", Formula: int64(1)}
		number := &Span{Type: "reference", Reference: int64(3), Text: "NLSa", HasText: true, Target: "e", TargetBlock: "b1", HasTargetBlock: true}
		entry := &MathReferenceEntry{Occurrence: "m1", Content: []*Span{number}, math: math, inline: true}
		e := &Evidence{formulaMathML: map[any]string{int64(1): source}}
		e.linkBracketedReference(map[any]*Target{"e": {Label: "e", Block: "b1"}}, entry, number)
		if (math.Link != nil) != linked {
			t.Errorf("linked = %v for %s", math.Link != nil, source)
		}
	}
}
