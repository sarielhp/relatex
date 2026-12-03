package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// A subsection heading (entity 26) followed by a starred display (entity 28) whose \tag prints (‡).
func taggedDisplayEvidence() *Evidence {
	heading := textBlock("heading", "heading", int64(26), "4.2 Induction step")
	display := textBlock("display", "display_math", int64(28))
	tag := textBlock("tag", "paragraph", int64(28), "(‡)")
	records := []map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"environment": "equation*", "entity": int64(28), "seq": int64(10)}}
	return testEvidence(records, []*Block{heading, display, tag})
}

func resolvedBlock(t *testing.T, e *Evidence, label *LabelRecord) string {
	t.Helper()
	e.targets = nil
	requireReadingSuccess(t, e.resolveLabel(label.Name, label))
	if len(e.targets) != 1 {
		return ""
	}
	return toS(e.targets[0].Block)
}

// A \tag on an unnumbered display (papers5/1350 eq:indhyp, papers4/1172 61): the label records
// the subsection's counter, but names the display that prints its tag.
func TestTaggedStarredDisplayLabelNamesTheDisplay(t *testing.T) {
	label := &LabelRecord{Name: "eq:indhyp", Counter: "subsection", Number: `{$\ddagger $}`,
		Entity: int64(28), TargetEntity: int64(26), Anchor: "AMS.3", Seq: int64(12)}
	if got := resolvedBlock(t, taggedDisplayEvidence(), label); got != "display" {
		t.Fatalf("tagged display label targets %q, want the display", got)
	}
}

// A section label, and a label of an untagged starred display (whose number is the section's,
// even after an earlier tag left amsmath's anchor), stay on the section heading.
func TestSectionLabelBesideAStarredDisplayKeepsTheSection(t *testing.T) {
	cases := map[string]*LabelRecord{
		"section label": {Name: "sec:ind", Counter: "subsection", Number: "4.2",
			Entity: int64(26), TargetEntity: int64(26), Anchor: "subsection.4.2", Seq: int64(5)},
		"untagged display label": {Name: "eq:plain", Counter: "subsection", Number: "4.2",
			Entity: int64(28), TargetEntity: int64(26), Anchor: "AMS.3", Seq: int64(12)},
		"no tag anchor": {Name: "eq:other", Counter: "subsection", Number: "4.2",
			Entity: int64(28), TargetEntity: int64(26), Anchor: "subsection.4.2", Seq: int64(12)},
	}
	for name, label := range cases {
		if got := resolvedBlock(t, taggedDisplayEvidence(), label); got != "heading" {
			t.Errorf("%s targets %q, want the heading", name, got)
		}
	}
}

// Without hyperref a \tag leaves no AMS anchor: the label still names the starred display when a
// block of the display prints its tag, and keeps its section when none does.
func TestTaggedStarredDisplayLabelWithoutHyperref(t *testing.T) {
	tagged := &LabelRecord{Name: "eq:indhyp", Counter: "subsection", Number: `{$\ddagger $}`,
		Entity: int64(28), TargetEntity: int64(26), Anchor: "", Seq: int64(12)}
	if got := resolvedBlock(t, taggedDisplayEvidence(), tagged); got != "display" {
		t.Fatalf("tagged display label without an anchor targets %q, want the display", got)
	}
	untagged := *tagged
	untagged.Name, untagged.Number = "eq:plain", `{$\dagger $}`
	if got := resolvedBlock(t, taggedDisplayEvidence(), &untagged); got != "heading" {
		t.Fatalf("label of a display printing another tag targets %q, want the heading", got)
	}
}

// A tag typeset as math (\tag{$A$}, papers2/0431) joins its display as text and an inline formula
// before the display formula: the display prints (A), and no other number.
func TestDisplayPrintsItsMathTag(t *testing.T) {
	formulas := omap.New[any, *FormulaCandidate]()
	formulas.Set(int64(3), &FormulaCandidate{Formula: int64(3), Display: true})
	formulas.Set(int64(4), &FormulaCandidate{Formula: int64(4), Display: false})
	display := &Block{ID: "display", Type: "display_math", Entity: int64(12), Content: []*Span{
		{Type: "text", Text: "(", HasText: true}, {Type: "math", Formula: int64(4)}, {Type: "text", Text: ")", HasText: true},
		{Type: "math", Formula: int64(3)}}}
	records := []map[string]any{{"kind": "math", "formula": int64(4), "mathml": `<math><mi>𝐴</mi></math>`},
		{"kind": "math", "formula": int64(3), "mathml": `<math display="block"><mi>x</mi></math>`}}
	e := testEvidence(records, []*Block{display})
	e.formulas = formulas
	if !e.printsTag(display, "A") {
		t.Fatal("display does not print its math tag (A)")
	}
	for _, number := range []string{"B", "x", "Ax"} {
		if e.printsTag(display, number) {
			t.Errorf("display prints (%s)", number)
		}
	}
}

// prolog.sty's \plabel (papers3/0593) steps querynum, which no context owns, and prints its number
// as math, $\bm{\mathcal{Q}}_1$, in a line of its own: the label names that line.
func TestMathNumberLabelNamesItsPrintedTag(t *testing.T) {
	math := func(formula int64) *Span { return &Span{Type: "math", Formula: formula} }
	query := textBlock("query", "paragraph", int64(29), "en:Gundam (:sameAs*/:isLocatedIn)+")
	tag := &Block{ID: "tag", Type: "paragraph", Entity: int64(29), Content: []*Span{
		{Type: "text", Text: "(", HasText: true}, math(4), {Type: "text", Text: ")", HasText: true}}}
	other := &Block{ID: "other", Type: "paragraph", Entity: int64(29), Content: []*Span{
		{Type: "text", Text: "(", HasText: true}, math(5), {Type: "text", Text: ")", HasText: true}}}
	mathml := func(formula int64, letter string) map[string]any {
		return map[string]any{"kind": "math", "formula": formula,
			"mathml": `<math><msub><mrow><mi>` + letter + `</mi></mrow><mn>1</mn></msub></math>`}
	}
	e := testEvidence([]map[string]any{mathml(4, "𝓠"), mathml(5, "𝓔")}, []*Block{query, tag, other})
	label := &LabelRecord{Name: "Q gundam", Counter: "querynum", Number: `$\bm  {\mathcal  {Q}}_1$`,
		Entity: int64(29), TargetEntity: int64(0), Anchor: "querynum.1", Seq: int64(1944)}
	if got := resolvedBlock(t, e, label); got != "tag" {
		t.Fatalf("\\plabel label targets %q, want the printed tag", got)
	}
}
