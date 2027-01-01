package mathexport

import "github.com/sarielhp/relatex/internal/mathintent"

// MeaningTally records what the export does with one formula's drafts over its occurrences.
// Each occurrence is projected as the export projects it, so a meaning the author's own intent
// replaces counts as skipped. A draft counts as applied when any occurrence keeps it.
type MeaningTally struct {
	hash   string
	drafts []MeaningDraft
	kinds  []meaningKind
}

// meaningOutcome is what a meaning pass did with one draft, and the node it wrote when applied.
type meaningOutcome struct {
	kind meaningKind
	node *Node
}

// NewMeaningTally is an empty tally of the drafts for the formula with that hash.
func NewMeaningTally(hash string, drafts []MeaningDraft) *MeaningTally {
	return &MeaningTally{hash: hash, drafts: drafts}
}

// Add projects one math node of the document whose MathML is root and records each draft's fate.
func (t *MeaningTally) Add(root *Node, node map[string]any, macros mathintent.Macros) {
	var report MeaningReport
	projectFormulaMeanings(root, AuthorTeX(node), AnnotationTeX(node), macros, nil,
		meaningPass{hash: t.hash, drafts: t.drafts, report: &report})
	first := t.kinds == nil
	if first {
		t.kinds = make([]meaningKind, len(t.drafts))
	}
	for i, outcome := range report.outcomes {
		kind := outcome.kind
		if kind == meaningAppliedKind && !report.written[outcome.node] {
			kind = meaningSkippedKind
		}
		if first || kind == meaningAppliedKind {
			t.kinds[i] = kind
		}
	}
}

// Dropped lists the drafts the export could not use, so the author learns which decisions are lost.
func (t *MeaningTally) Dropped() []MeaningDraft {
	var dropped []MeaningDraft
	for i, kind := range t.kinds {
		if kind == meaningDroppedKind {
			dropped = append(dropped, t.drafts[i])
		}
	}
	return dropped
}

// Report counts every draft once; it is empty before the first Add.
func (t *MeaningTally) Report() MeaningReport {
	var report MeaningReport
	for i, kind := range t.kinds {
		report.record(kind, t.drafts[i].Status)
	}
	return report
}
