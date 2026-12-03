package reading

import (
	"testing"
)

// \hyperref[sec:methods]{Section~II} to an unnumbered heading's label links its text; a \hyperref to a
// numbered label still has to print that number (papers2/0385, papers5/1187).
func TestHyperrefToAnUnnumberedLabelLinksItsText(t *testing.T) {
	e := testEvidence([]map[string]any{
		{"kind": "reference", "reference": int64(1), "selector": `\hyperref`, "target": "sec:methods", "seq": int64(1)},
		{"kind": "reference", "reference": int64(2), "selector": `\hyperref`, "target": "sec:two", "seq": int64(2)},
	}, nil)
	targets := map[any]*Target{
		"sec:methods": {Label: "sec:methods", Number: "", Block: "b13"},
		"sec:two":     {Label: "sec:two", Number: "2", Block: "b20"},
	}
	unnumbered := &Span{Type: "reference", ID: "r1", Reference: int64(1), Target: "sec:methods", Text: "Section II", HasText: true}
	e.resolveReference(targets, unnumbered, false)
	if unnumbered.TargetBlock != "b13" {
		t.Fatalf("unnumbered hyperref span %+v, want a link to b13", unnumbered)
	}
	numbered := &Span{Type: "reference", ID: "r2", Reference: int64(2), Target: "sec:two", Text: "Section 3", HasText: true}
	e.resolveReference(targets, numbered, false)
	if numbered.HasTargetBlock {
		t.Fatalf("numbered hyperref printing another number links without hyperref's anchor: %+v", numbered)
	}
}

// hyperref links a \hyperref text to its label's anchor, so the PDF links it as printed: "algorithm 4" to
// Algorithm 3 (papers3/0789), "Fig.1(a)" with its thin space read as nothing (papers6/0886) and "Fig. 5" to a
// label numbered S1 are references to their targets, with their printed text. An undefined label, a label without
// hyperref's anchor and an empty text stay unlinked.
func TestHyperrefTextThePDFLinksIsAReferenceAsPrinted(t *testing.T) {
	records := []map[string]any{}
	for index, name := range []string{"algorithm:MaskFedAvg", "fig1", "figS1", "sec:noanchor", "sec:undefined", "fig2"} {
		records = append(records, map[string]any{"kind": "reference", "reference": int64(index + 1), "selector": `\hyperref`,
			"target": name, "seq": int64(index + 1)})
	}
	e := testEvidence(records, nil)
	targets := map[any]*Target{
		"algorithm:MaskFedAvg": {Label: "algorithm:MaskFedAvg", Number: "3", Block: "b3", Anchor: "algocf.3"},
		"fig1":                 {Label: "fig1", Number: "1", Block: "b1", Anchor: "figure.1"},
		"figS1":                {Label: "figS1", Number: "S1", Block: "b5", Anchor: "figure.5"},
		"sec:noanchor":         {Label: "sec:noanchor", Number: "2", Block: "b2"},
		"fig2":                 {Label: "fig2", Number: "2", Block: "b7", Anchor: "figure.2"},
	}
	for index, use := range []struct{ target, text, block string }{
		{"algorithm:MaskFedAvg", "algorithm 4", "b3"}, {"fig1", "Fig.1(a)", "b1"}, {"figS1", "Fig. 5", "b5"},
		{"sec:noanchor", "Section 3", ""}, {"sec:undefined", "Section 3", ""}, {"fig2", "", ""},
	} {
		span := &Span{Type: "reference", ID: use.target, Reference: int64(index + 1), Target: use.target, Text: use.text, HasText: true}
		e.resolveReference(targets, span, false)
		if got, _ := span.TargetBlock.(string); got != use.block {
			t.Errorf("%s %q links %q, want %q", use.target, use.text, got, use.block)
		}
		if span.Text != use.text {
			t.Errorf("%s: the printed text changed to %q", use.target, span.Text)
		}
	}
}
