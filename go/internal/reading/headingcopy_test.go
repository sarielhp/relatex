package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

func headingCopyEvidence(measured, visible *FlowCandidate, contexts []ContextRecord, occurrences []FlowOccurrence) *Evidence {
	owners := omap.New[any, *FlowCandidate]()
	owners.Set(measured.Owner, measured)
	owners.Set(visible.Owner, visible)
	return &Evidence{
		input:  &StreamInput{Contexts: contexts, FlowOccurrences: occurrences},
		owners: owners,
	}
}

func textFlow(owner any, entity int64, role, group, text string) *FlowCandidate {
	return &FlowCandidate{Owner: owner, Entity: entity, Role: role, Group: group,
		Items: []*FlowItem{{Type: "text", Text: text, HasText: true}}}
}

// A heading context whose measured title never shipped takes the visible paragraph copy printed
// under it as its heading (beamer's wildcat frame title).
func TestPromoteHeadingCopyTakesTheVisibleTitleUnderIt(t *testing.T) {
	measured := textFlow(94, 1, "section", "hbox", "Primary Objective")
	visible := textFlow(104, 2, "paragraph", "paragraph", " Primary Objective")
	e := headingCopyEvidence(measured, visible,
		[]ContextRecord{{Entity: int64(2), Parent: int64(1), Role: "paragraph"}},
		[]FlowOccurrence{{Owner: 104, Page: int64(2)}})
	e.promoteHeadingCopies()
	if visible.Role != "section" || visible.Entity != int64(1) {
		t.Fatalf("visible title = role %q entity %v, want the heading's section/1", visible.Role, visible.Entity)
	}
}

// A heading whose own copy shipped keeps it: a later paragraph with the same text is body text.
func TestPromoteHeadingCopyKeepsAShippedHeading(t *testing.T) {
	measured := textFlow(94, 1, "section", "hbox", "Primary Objective")
	visible := textFlow(104, 2, "paragraph", "paragraph", " Primary Objective")
	e := headingCopyEvidence(measured, visible,
		[]ContextRecord{{Entity: int64(2), Parent: int64(1), Role: "paragraph"}},
		[]FlowOccurrence{{Owner: 94, Page: int64(2)}, {Owner: 104, Page: int64(2)}})
	e.promoteHeadingCopies()
	if visible.Role != "paragraph" || visible.Entity != int64(2) {
		t.Fatalf("visible paragraph = role %q entity %v, want paragraph/2", visible.Role, visible.Entity)
	}
}

// A visible paragraph under another context is not the heading's copy.
func TestPromoteHeadingCopyRequiresTheHeadingAsAncestor(t *testing.T) {
	measured := textFlow(94, 1, "section", "hbox", "Primary Objective")
	visible := textFlow(104, 2, "paragraph", "paragraph", " Primary Objective")
	e := headingCopyEvidence(measured, visible,
		[]ContextRecord{{Entity: int64(2), Parent: int64(7), Role: "paragraph"}},
		[]FlowOccurrence{{Owner: 104, Page: int64(2)}})
	e.promoteHeadingCopies()
	if visible.Role != "paragraph" || visible.Entity != int64(2) {
		t.Fatalf("unrelated paragraph = role %q entity %v, want paragraph/2", visible.Role, visible.Entity)
	}
}
