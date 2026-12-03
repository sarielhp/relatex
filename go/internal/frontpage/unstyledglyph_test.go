package frontpage

import (
	"testing"

	"github.com/sarielhp/relatex/internal/stylemodel"
)

type stubStyles struct {
	style *stylemodel.Style
}

func (stubStyles) Has(int64) bool { return true }

// RunsTyped joins consecutive items of one style, as the textstyle catalog does.
func (s stubStyles) RunsTyped(items []StyleItem) ([]DecorationRun, error) {
	runs := []DecorationRun{}
	for _, item := range items {
		text := item.Space + item.Text
		var style *stylemodel.Style
		if item.HasStyle {
			style = s.style
		}
		if len(runs) > 0 && runs[len(runs)-1].Style == style {
			runs[len(runs)-1].Text += text
			continue
		}
		runs = append(runs, DecorationRun{Text: text, Style: style, HasStyle: style != nil})
	}
	return runs, nil
}

// A glyph without a text face (a blackboard R drawn by a math font in a running head) is a run
// of its own without style, never merged into the slanted face around it, and the row validates.
func TestDecorationRunSeparatesAGlyphWithoutATextFace(t *testing.T) {
	slanted := &stylemodel.Style{Source: "nfss-font-id", FontID: 106, FontName: "X-Slanted", SizeSP: 786432,
		Encoding: "TU", Family: "X", Series: "m", Shape: "sl", Generic: "serif"}
	observed := []DecorationGlyph{
		{Text: "S", StyleID: slanted.FontID, HasStyle: true},
		{Text: "O", StyleID: slanted.FontID, HasStyle: true},
		{Text: "ℝ", Math: true},
	}
	runs, err := decorationRunsTyped("SOℝ", observed, stubStyles{style: slanted})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Text != "SO" || runs[1].Text != "ℝ" {
		t.Fatalf("runs %+v", runs)
	}
	if runs[1].HasStyle {
		t.Errorf("the glyph kept a text face: %+v", runs[1])
	}
	if !runs[1].Math {
		t.Errorf("the glyph run is not marked as math: %+v", runs[1])
	}
	if err := validateDecorationRunsTyped(Decoration{Text: "SOℝ", Runs: runs, HasRuns: true}); err != nil {
		t.Errorf("validation failed: %v", err)
	}
}

// A text glyph that lost its face for another reason (no math marker) is not accepted.
func TestDecorationRunWithoutAFaceOrMathMarkIsRejected(t *testing.T) {
	observed := []DecorationGlyph{{Text: "S"}}
	runs, err := decorationRunsTyped("S", observed, stubStyles{})
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDecorationRunsTyped(Decoration{Text: "S", Runs: runs, HasRuns: true}); err == nil {
		t.Error("an unstyled non-math run validated")
	}
}
