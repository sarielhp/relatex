package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// subfigEvidence: subfigure 3c (label X, block b1) and one use of sub@X through selector, printing printed.
func subfigEvidence(selector, printed string) (*Evidence, *Span) {
	references := omap.New[any, *ReferenceRecord]()
	references.Set(int64(1), &ReferenceRecord{Target: "sub@X", Selector: selector})
	use := &Span{Type: "reference", ID: "r1", Reference: int64(1), Text: printed, HasText: true, Target: "sub@X"}
	e := &Evidence{
		references: references,
		targets:    []*Target{{Label: "X", Number: "3c", Block: "b1", Anchor: "subfigure.3.3"}},
		blocks: []*Block{
			{ID: "b1", Pages: []any{int64(1)}, Content: []*Span{{Type: "text", Text: "(c) Accuracy.", HasText: true}}},
			{ID: "b2", Pages: []any{int64(1)}, Content: []*Span{use}},
		},
	}
	return e, use
}

// TestFullSubreferenceLinksToTheSubfigure: subfig's \subref* prints the second field of sub@X
// ("3(c)"), the subfigure's whole number: the use links to X (papers2:0520), as \subref's letter does.
func TestFullSubreferenceLinksToTheSubfigure(t *testing.T) {
	for _, tc := range []struct{ selector, printed string }{{pageSelector, " 3(c)"}, {pageSelector, "3c"}, {`\@firstoffive`, "(c)"}} {
		e, use := subfigEvidence(tc.selector, tc.printed)
		e.resolveReferences()
		if len(e.diagnostics) != 0 || use.TargetBlock != "b1" || use.Target != "X" {
			t.Errorf("%v: use %+v diagnostics %v", tc, use, e.diagnostics)
		}
	}
}

// TestFullSubreferenceOfAnotherNumberStaysUnresolved: a second field printing another number (3(d)
// for 3c) or no subfigure label behind sub@ links nothing.
func TestFullSubreferenceOfAnotherNumberStaysUnresolved(t *testing.T) {
	e, use := subfigEvidence(pageSelector, "3(d)")
	e.resolveReferences()
	if !unlinked(use) || len(e.diagnostics) != 1 {
		t.Errorf("other number: use %+v diagnostics %v", use, e.diagnostics)
	}
	e, use = subfigEvidence(pageSelector, "3(c)")
	e.targets = []*Target{{Label: "Y", Number: "3c", Block: "b1"}}
	e.resolveReferences()
	if !unlinked(use) || len(e.diagnostics) != 1 {
		t.Errorf("no label: use %+v diagnostics %v", use, e.diagnostics)
	}
}
