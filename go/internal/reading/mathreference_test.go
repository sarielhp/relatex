package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

func referenceDefinitions() *omap.Map[any, *ReferenceRecord] {
	references := omap.New[any, *ReferenceRecord]()
	references.Set(int64(7), &ReferenceRecord{Target: "eq:a", Selector: `\@firstoffive`})
	return references
}

// A reference printed inside a formula is one span whose text is the glyphs' printed run,
// however many items cover it.
func TestRecordMathReferenceJoinsItsPrintedText(t *testing.T) {
	e := &Evidence{references: referenceDefinitions()}
	pending := &pendingMath{}
	for _, printed := range []string{"3", ".", "1", "3"} {
		requireReadingSuccess(t, e.recordMathReference(&FlowItem{Reference: int64(7), Text: printed, HasText: true}, pending))
	}
	if len(pending.references) != 1 {
		t.Fatalf("references %v", pending.references)
	}
	span := pending.references[0]
	if span.Type != "reference" || span.Text != "3.13" || span.Target != "eq:a" || span.ID != "r1" {
		t.Errorf("span %+v", span)
	}
}

// Without the glyph text the reader cannot prove which number the use printed: it must not
// invent one from the label. A piece that prints nothing (an \overline's bar in a linked formula)
// adds no span; the formula keeps the piece.
func TestRecordMathReferenceInventsNothingWithoutPrintedText(t *testing.T) {
	e := &Evidence{references: referenceDefinitions()}
	pending := &pendingMath{}
	requireReadingSuccess(t, e.recordMathReference(&FlowItem{Reference: int64(7)}, pending))
	if len(pending.references) != 0 || e.referenceCnt != 0 {
		t.Errorf("a span was invented: %v", pending.references)
	}
	requireReadingSuccess(t, e.recordMathReference(&FlowItem{Reference: int64(7), Text: "e", HasText: true}, pending))
	if len(pending.references) != 1 || pending.references[0].Text != "e" {
		t.Errorf("references %v", pending.references)
	}
}

// A formula's reference span resolves like an ordinary one: the printed number must be the
// label's, and an altered number stays unlinked instead of naming a target.
func TestMathReferenceResolvesAgainstItsLabelNumber(t *testing.T) {
	e := &Evidence{references: referenceDefinitions(),
		targets: []*Target{{Label: "eq:a", Number: "3.13", Block: "b1"}}}
	span := &Span{Type: "reference", ID: "r1", Reference: int64(7), Text: "3.13", HasText: true, Target: "eq:a"}
	e.mathReferences = []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{span}}}
	e.resolveReferences()
	if span.TargetBlock != "b1" || len(e.diagnostics) != 0 {
		t.Errorf("resolved %+v diagnostics %v", span, e.diagnostics)
	}

	altered := &Span{Type: "reference", ID: "r2", Reference: int64(7), Text: "3.14", HasText: true, Target: "eq:a"}
	e.diagnostics = nil
	e.mathReferences = []*MathReferenceEntry{{Occurrence: "m2", Content: []*Span{altered}}}
	e.resolveReferences()
	if altered.HasTargetBlock || len(e.diagnostics) != 1 || e.diagnostics[0].Code != "unresolved_reference_use" {
		t.Errorf("altered resolved %+v diagnostics %v", altered, e.diagnostics)
	}
}

// \hyperref[label]{text} prints the author's text: it is the use of the label when it ends
// with the label's number as a word, and other text stays unlinked.
func TestHyperrefReferenceResolvesWhenItsTextEndsWithTheNumber(t *testing.T) {
	references := omap.New[any, *ReferenceRecord]()
	references.Set(int64(7), &ReferenceRecord{Target: "lem:a", Selector: `\hyperref`})
	for text, resolved := range map[string]bool{"Lemma 3.1": true, "3.1": true, "Lemma 3.1b": false, "Lemma3.1": false} {
		e := &Evidence{references: references, targets: []*Target{{Label: "lem:a", Number: "3.1", Block: "b1"}}}
		span := &Span{Type: "reference", ID: "r1", Reference: int64(7), Text: text, HasText: true, Target: "lem:a"}
		e.mathReferences = []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{span}}}
		e.resolveReferences()
		if (span.TargetBlock == "b1") != resolved || (len(e.diagnostics) == 0) != resolved {
			t.Errorf("%q: resolved %+v diagnostics %v", text, span, e.diagnostics)
		}
	}
}

// A label number's hyphen prints in a formula as the math minus sign (\ref{c} of "A-1.3" in
// \stackrel{\rm Claim~\ref{c}}\le): the use still names that number.
func TestMathReferenceReadsTheMathMinusAsTheNumbersHyphen(t *testing.T) {
	e := &Evidence{references: referenceDefinitions(),
		targets: []*Target{{Label: "eq:a", Number: "A-1.3", Block: "b1"}}}
	span := &Span{Type: "reference", ID: "r1", Reference: int64(7), Text: "A−1.3", HasText: true, Target: "eq:a"}
	e.mathReferences = []*MathReferenceEntry{{Occurrence: "m1", Content: []*Span{span}}}
	e.resolveReferences()
	if span.TargetBlock != "b1" || len(e.diagnostics) != 0 {
		t.Errorf("resolved %+v diagnostics %v", span, e.diagnostics)
	}
}
