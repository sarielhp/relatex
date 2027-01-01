package mathexport

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathintent"
)

func TestApplyMeanings(t *testing.T) {
	transpose := mathintent.Concept("transpose")
	norm := mathintent.Concept("norm")

	t.Run("a confirmed transpose", func(t *testing.T) {
		root := ParseRaw(`<math><msup><mi>Y</mi><mi>T</mi></msup></math>`)
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
			Formula: MeaningHash(root),
			Concept: transpose,
			Node:    "0",
			Args:    []string{"0"},
			Status:  MeaningConfirmed,
		}})
		out := root.String()
		if !strings.Contains(out, `intent='transpose($m1)'`) || !strings.Contains(out, `arg='m1'`) {
			t.Fatalf("output %q", out)
		}
		if report.Applied != 1 || report.Confirmed != 1 {
			t.Fatalf("report %+v", report)
		}
	})

	t.Run("b drafted transpose held", func(t *testing.T) {
		root := ParseRaw(`<math><msup><mi>Y</mi><mi>T</mi></msup></math>`)
		original := root.String()
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
			Formula:    MeaningHash(root),
			Concept:    transpose,
			Node:       "0",
			Args:       []string{"0"},
			Confidence: "high",
			Status:     MeaningDrafted,
		}})
		if report.Held != 1 || report.Applied != 0 || root.String() != original {
			t.Fatalf("report %+v output %q", report, root.String())
		}
	})

	t.Run("c drafted norm applied", func(t *testing.T) {
		root := ParseRaw(`<math><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow></math>`)
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
			Formula:    MeaningHash(root),
			Concept:    norm,
			Node:       "0",
			Args:       []string{"1"},
			Confidence: "high",
			Status:     MeaningDrafted,
		}})
		out := root.String()
		if !strings.Contains(out, `<math><mrow intent='norm($m1)'><mrow>`) || !strings.Contains(out, `arg='m1'`) {
			t.Fatalf("output %q", out)
		}
		if report.Applied != 1 || report.Unreviewed != 1 {
			t.Fatalf("report %+v", report)
		}
	})

	t.Run("d medium confidence skipped", func(t *testing.T) {
		root := ParseRaw(`<math><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow></math>`)
		original := root.String()
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
			Formula:    MeaningHash(root),
			Concept:    norm,
			Node:       "0",
			Args:       []string{"1"},
			Confidence: "medium",
			Status:     MeaningDrafted,
		}})
		if report.Skipped != 1 || root.String() != original {
			t.Fatalf("report %+v output %q", report, root.String())
		}
	})

	t.Run("e rejected skipped", func(t *testing.T) {
		root := ParseRaw(`<math><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow></math>`)
		original := root.String()
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
			Formula:    MeaningHash(root),
			Concept:    norm,
			Node:       "0",
			Args:       []string{"1"},
			Confidence: "high",
			Status:     MeaningRejected,
		}})
		if report.Skipped != 1 || root.String() != original {
			t.Fatalf("report %+v output %q", report, root.String())
		}
	})

	t.Run("f stale", func(t *testing.T) {
		root := ParseRaw(`<math><msup><mi>Y</mi><mi>T</mi></msup></math>`)
		original := root.String()
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
			Formula: "0000",
			Concept: transpose,
			Node:    "0",
			Args:    []string{"0"},
			Status:  MeaningConfirmed,
		}})
		if report.Stale != 1 || root.String() != original {
			t.Fatalf("report %+v output %q", report, root.String())
		}
	})

	t.Run("g dropped", func(t *testing.T) {
		cases := []struct {
			name  string
			draft MeaningDraft
		}{
			{"missing node", MeaningDraft{Concept: transpose, Node: "9", Args: []string{"0"}, Status: MeaningConfirmed}},
			{"empty arg", MeaningDraft{Concept: norm, Node: "0", Args: []string{""}, Status: MeaningConfirmed}},
			{"arity", MeaningDraft{Concept: norm, Node: "0", Args: []string{"1", "1"}, Status: MeaningConfirmed}},
			{"unknown concept", MeaningDraft{Concept: mathintent.Concept("nonsense"), Node: "0", Status: MeaningConfirmed}},
		}
		for _, tc := range cases {
			root := ParseRaw(`<math><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow></math>`)
			tc.draft.Formula = MeaningHash(root)
			original := root.String()
			report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{tc.draft})
			if report.Dropped != 1 || root.String() != original {
				t.Errorf("%s: report %+v output %q", tc.name, report, root.String())
			}
		}
	})

	t.Run("h existing intent skipped", func(t *testing.T) {
		root := ParseRaw(`<math><msup intent="x"><mi>Y</mi><mi>T</mi></msup></math>`)
		original := root.String()
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
			Formula: MeaningHash(root),
			Concept: transpose,
			Node:    "0",
			Args:    []string{"0"},
			Status:  MeaningConfirmed,
		}})
		if report.Skipped != 1 || root.String() != original {
			t.Fatalf("report %+v output %q", report, root.String())
		}
	})

	t.Run("i hermitian transpose", func(t *testing.T) {
		root := ParseRaw(`<math><msup><mi>A</mi><mi>H</mi></msup></math>`)
		report := applyMeanings(root, MeaningHash(root), []MeaningDraft{{
			Formula: MeaningHash(root),
			Concept: mathintent.HermitianTranspose,
			Node:    "0",
			Args:    []string{"0"},
			Status:  MeaningConfirmed,
		}})
		if !strings.Contains(root.String(), `intent='hermitian-transpose($m1)'`) {
			t.Fatalf("output %q", root.String())
		}
		if report.Applied != 1 || report.Confirmed != 1 {
			t.Fatalf("report %+v", report)
		}
	})

	t.Run("j two drafts number arguments", func(t *testing.T) {
		root := ParseRaw(`<math><mrow><msup><mi>Y</mi><mi>T</mi></msup><mo>+</mo><msup><mi>Z</mi><mi>T</mi></msup></mrow></math>`)
		hash := MeaningHash(root)
		report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{
			{Formula: hash, Concept: transpose, Node: "0.0", Args: []string{"0"}, Status: MeaningConfirmed},
			{Formula: hash, Concept: transpose, Node: "0.2", Args: []string{"0"}, Status: MeaningConfirmed},
		})
		out := root.String()
		for _, want := range []string{`intent='transpose($m1)'`, `intent='transpose($m2)'`, `arg='m1'`, `arg='m2'`} {
			if !strings.Contains(out, want) {
				t.Fatalf("output %q missing %q", out, want)
			}
		}
		if report.Applied != 2 || report.Confirmed != 2 {
			t.Fatalf("report %+v", report)
		}
	})

	t.Run("k duplicate argument reuses name and wrapper", func(t *testing.T) {
		root := ParseRaw(`<math><mrow><mrow><mi>x</mi></mrow><mo>=</mo><mi>y</mi></mrow></math>`)
		report := applyMeanings(root, MeaningHash(root), []MeaningDraft{{
			Formula: MeaningHash(root),
			Concept: mathintent.Satisfies,
			Node:    "0",
			Args:    []string{"0", "0"},
			Status:  MeaningConfirmed,
		}})
		out := root.String()
		if report.Applied != 1 || report.Confirmed != 1 {
			t.Fatalf("report %+v", report)
		}
		if !strings.Contains(out, `arg='m1'`) || strings.Contains(out, "m2") || strings.Count(out, "<mrow") != 4 {
			t.Fatalf("output %q", out)
		}
	})
}
