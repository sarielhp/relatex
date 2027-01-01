package mathexport

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathintent"
)

// TestProjectPageMeaningsAppliesConfirmedAndHoldsAlwaysConfirm checks the export path: a confirmed
// meaning reaches the projected page, while a drafted transpose is held.
func TestProjectPageMeaningsAppliesConfirmedAndHoldsAlwaysConfirm(t *testing.T) {
	confirmed := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`)
	hash := MeaningHash(confirmed)
	meanings := Meanings{hash: {{
		Formula: hash, Concept: mathintent.Transpose, Node: "0", Args: []string{"0"},
		Confidence: "high", Status: MeaningConfirmed,
	}}}
	out := ProjectPageMeanings(confirmed, map[string]any{}, nil, hash, meanings, nil)
	if !strings.Contains(out, `intent='transpose($m1)'`) || !strings.Contains(out, `arg='m1'`) {
		t.Fatalf("confirmed meaning not projected: %s", out)
	}
	held := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>B</mi><mi>T</mi></msup></math>`)
	heldHash := MeaningHash(held)
	heldMeanings := Meanings{heldHash: {{
		Formula: heldHash, Concept: mathintent.Transpose, Node: "0", Args: []string{"0"},
		Confidence: "high", Status: MeaningDrafted,
	}}}
	if got := ProjectPageMeanings(held, map[string]any{}, nil, heldHash, heldMeanings, nil); strings.Contains(got, "intent=") {
		t.Fatalf("drafted transpose was not held: %s", got)
	}
}

// TestProjectPageMeaningsHighDraftApplies checks that a high-confidence draft of a concept not
// always confirmed is exported.
func TestProjectPageMeaningsHighDraftApplies(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow></math>`)
	hash := MeaningHash(root)
	meanings := Meanings{hash: {{
		Formula: hash, Concept: mathintent.Norm, Node: "0", Args: []string{"1"},
		Confidence: "high", Status: MeaningDrafted,
	}}}
	out := ProjectPageMeanings(root, map[string]any{}, nil, hash, meanings, nil)
	if !strings.Contains(out, `intent='norm($m1)'`) || !strings.Contains(out, `arg='m1'`) {
		t.Fatalf("drafted norm not projected: %s", out)
	}
}

// TestProjectFormulaMeaningsAuthorWins checks that the author's macro intent replaces a meaning
// on the same node and names its own arguments.
func TestProjectFormulaMeaningsAuthorWins(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`)
	hash := MeaningHash(root)
	meanings := Meanings{hash: {
		{Formula: hash, Concept: mathintent.Transpose, Node: "0", Args: []string{"0"}, Confidence: "high", Status: MeaningConfirmed},
		{Formula: hash, Concept: mathintent.Transpose, Node: "0", Args: []string{"0"}, Confidence: "high", Status: MeaningDrafted},
	}}
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `A\tr`}}
	macros := mathintent.Macros{"tr": {Body: `^T`}}
	out := ProjectFormulaMeanings(root, node, macros, hash, meanings)
	if !strings.Contains(out, `intent='transpose($a1)'`) || !strings.Contains(out, `<mi arg='a1'>A</mi>`) {
		t.Fatalf("author intent did not win: %s", out)
	}
	if strings.Contains(out, "m1") {
		t.Fatalf("meaning argument name left behind: %s", out)
	}
}

// TestProjectFormulaMeaningsAuthorWinsOverNestedMeaning checks that an author intent on an
// enclosing node removes a nested meaning's intent and argument name too (decision 207).
func TestProjectFormulaMeaningsAuthorWinsOverNestedMeaning(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>|</mo><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow><mo>|</mo></mrow></math>`)
	hash := MeaningHash(root)
	meanings := Meanings{hash: {{
		Formula: hash, Concept: mathintent.Norm, Node: "0.1", Args: []string{"0.1.1"},
		Confidence: "high", Status: MeaningConfirmed,
	}}}
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `\abs{\|x\|}`}}
	macros := mathintent.Macros{"abs": {Body: `\left|#1\right|`, Parameters: 1}}
	out := ProjectFormulaMeanings(root, node, macros, hash, meanings)
	if !strings.Contains(out, `intent='absolute-value($a1)'`) {
		t.Fatalf("author intent missing: %s", out)
	}
	if strings.Contains(out, "norm") || strings.Contains(out, "m1") {
		t.Fatalf("nested meaning left behind: %s", out)
	}
}

// TestApplyMeaningsHashedExtended checks that an Extended always-confirm draft is held while
// its confirmed form applies, and that a non-always-confirm Extended draft applies.
func TestApplyMeaningsHashedExtended(t *testing.T) {
	root := ParseRaw(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>H</mi></msup></math>`)
	hash := MeaningHash(root)
	original := root.String()
	held := ApplyMeaningsHashed(root, hash, []MeaningDraft{{
		Formula: hash, Concept: mathintent.HermitianTranspose, Node: "0", Args: []string{"0"},
		Confidence: "high", Status: MeaningDrafted,
	}})
	if held.Held != 1 || held.Applied != 0 || root.String() != original {
		t.Fatalf("drafted hermitian-transpose not held: report %+v output %q", held, root.String())
	}
	confirmed := ApplyMeaningsHashed(root, hash, []MeaningDraft{{
		Formula: hash, Concept: mathintent.HermitianTranspose, Node: "0", Args: []string{"0"},
		Status: MeaningConfirmed,
	}})
	if !strings.Contains(root.String(), `intent='hermitian-transpose($m1)'`) || confirmed.Applied != 1 || confirmed.Confirmed != 1 {
		t.Fatalf("confirmed hermitian-transpose not applied: report %+v output %q", confirmed, root.String())
	}

	closureRoot := ParseRaw(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>S</mi><mo>macron</mo></mover></math>`)
	closureHash := MeaningHash(closureRoot)
	closure := ApplyMeaningsHashed(closureRoot, closureHash, []MeaningDraft{{
		Formula: closureHash, Concept: mathintent.Closure, Node: "0", Args: []string{"0"},
		Confidence: "high", Status: MeaningDrafted,
	}})
	if !strings.Contains(closureRoot.String(), `intent='closure($m1)'`) || closure.Applied != 1 || closure.Unreviewed != 1 {
		t.Fatalf("drafted closure not applied: report %+v output %q", closure, closureRoot.String())
	}
}

// TestApplyMeaningsHashedUnknownConceptDropped checks that a concept outside both vocabularies
// is dropped and changes nothing.
func TestApplyMeaningsHashedUnknownConceptDropped(t *testing.T) {
	root := ParseRaw(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>H</mi></msup></math>`)
	hash := MeaningHash(root)
	original := root.String()
	report := ApplyMeaningsHashed(root, hash, []MeaningDraft{{
		Formula: hash, Concept: mathintent.Concept("nonsense"), Node: "0", Args: []string{"0"},
		Confidence: "high", Status: MeaningConfirmed,
	}})
	if report.Dropped != 1 || report.Applied != 0 || root.String() != original {
		t.Fatalf("unknown concept: report %+v output %q", report, root.String())
	}
}

// TestApplyMeaningsHashedStale checks that a hash mismatch is counted stale and changes nothing.
func TestApplyMeaningsHashedStale(t *testing.T) {
	root := ParseRaw(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`)
	original := root.String()
	report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
		Formula: "0000", Concept: mathintent.Transpose, Node: "0", Args: []string{"0"}, Status: MeaningConfirmed,
	}})
	if report.Stale != 1 || root.String() != original {
		t.Fatalf("report %+v output %q", report, root.String())
	}
}

// TestProjectPageMeaningsWithoutMeaningsIsIdentical checks that no meanings keep the old output.
func TestProjectPageMeaningsWithoutMeaningsIsIdentical(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`)
	node := map[string]any{"tex": map[string]any{"status": "verified", "text": `A^T`}}
	macros := mathintent.Macros{}
	want := ProjectPage(root, node, macros)
	hash := MeaningHash(root)
	if got := ProjectPageMeanings(root, node, macros, hash, nil, nil); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// TestMeaningsOfReadsCarrier checks the tolerant document extra decoder.
func TestMeaningsOfReadsCarrier(t *testing.T) {
	if MeaningsOf(map[string]any{}) != nil {
		t.Fatal("missing key should yield nil")
	}
	document := map[string]any{"math_meanings": []any{
		map[string]any{"formula": "abc", "concept": "transpose", "node": "0", "args": []any{"0"},
			"confidence": "high", "status": "confirmed"},
		map[string]any{"formula": 1},
	}}
	got := MeaningsOf(document)
	if len(got["abc"]) != 1 || got["abc"][0].Args[0] != "0" || got["abc"][0].Concept != mathintent.Transpose {
		t.Fatalf("meanings = %#v", got)
	}
}
