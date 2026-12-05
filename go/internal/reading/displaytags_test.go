package reading

import (
	"testing"
)

func formulaDisplay(id string, entity, formula any) *Block {
	block := textBlock(id, "display_math", entity)
	block.Content = append([]*Span{{Type: "math", Formula: formula}}, block.Content...)
	return block
}

// A multline set as two formulas (fourth cohort 961): the label recorded on the first formula
// names the part whose row label cell prints its number.
func TestFormulaLabelNamesTheContinuedDisplayPrintingItsNumber(t *testing.T) {
	first := formulaDisplay("d1", int64(48), int64(249))
	second := formulaDisplay("d2", int64(48), int64(250))
	e := testEvidence([]map[string]any{
		{"kind": "math", "formula": int64(249), "mathml": `<math display="block"><mtable><mtr><mtd intent=":equation-label"><mtext></mtext></mtd></mtr></mtable></math>`},
		{"kind": "math", "formula": int64(250), "mathml": `<math display="block"><mtable><mtr><mtd intent=":equation-label"><mtext>(3.3)</mtext></mtd></mtr></mtable></math>`},
	}, []*Block{first, second})
	label := &LabelRecord{Name: "eq", Counter: "equation", Number: "3.3", Formula: int64(249), TargetEntity: int64(48),
		MathEnvironment: "equation", Seq: int64(5)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "d2" {
		t.Fatalf("label targets %v, want d2", got)
	}
	// A number no part prints keeps the formula's own display.
	label.Number = "3.4"
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "d1" {
		t.Fatalf("label 3.4 targets %v, want d1", got)
	}
}

// A stray \\ ends an equation with an empty row that prints the label's number (fourth cohort
// 1065: the formula prints (3), the empty line (4)): the label names that line.
func TestEquationLabelNamesTheLineOfItsUnprintedNumber(t *testing.T) {
	display := textBlock("d", "display_math", int64(23), "x", "(3)")
	tag := textBlock("n", "paragraph", int64(23), "(4)")
	e := testEvidence([]map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"entity": int64(23), "seq": int64(1)}}, nil)
	label := func(number string) *LabelRecord {
		return &LabelRecord{Name: "eq", Counter: "equation", Number: number, TargetEntity: int64(23), Seq: int64(5)}
	}
	if got := blockIDs(e.equationBlocks(label("4"), []*Block{display, tag})); len(got) != 1 || got[0] != "n" {
		t.Fatalf("label 4 targets %v, want n", got)
	}
	if got := blockIDs(e.equationBlocks(label("3"), []*Block{display, tag})); len(got) != 1 || got[0] != "d" {
		t.Fatalf("label 3 targets %v, want d", got)
	}
}

// An align row label names a row of its own formula (second cohort 268): even when that row
// prints no number and another display of the equation prints the label's, the label keeps
// its formula's display, whose row the row matching then accepts or reports unresolved.
func TestRowLabelKeepsItsFormulaDisplay(t *testing.T) {
	printing := formulaDisplay("d1", int64(6), int64(82))
	own := formulaDisplay("d2", int64(6), int64(83))
	e := testEvidence([]map[string]any{
		{"kind": "math", "formula": int64(82), "mathml": `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(1b)</mtext></mtd></mtr></mtable></math>`},
		{"kind": "math", "formula": int64(83), "mathml": `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext></mtext></mtd></mtr></mtable></math>`},
	}, []*Block{printing, own})
	label := &LabelRecord{Name: "evLambda2", Counter: "equation", Number: "1b", Formula: int64(83), TargetEntity: int64(6),
		MathEnvironment: "align", MathRow: int64(1), Seq: int64(5)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "d2" {
		t.Fatalf("row label targets %v, want d2", got)
	}
}

// books/0004 equation:m:k: a \label in a second align* row (no \tag) records the proof
// counter (39, anchor proof.39, target entity the proof's), formula and row of its own.
// The enclosing fallback must not send it to the enclosing element's first block (the
// proof's opening paragraph): it names its row's display, whose row prints no tag.
func TestStarredRowLabelWithoutTagNamesItsDisplay(t *testing.T) {
	emptyRow := `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext> </mtext></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`
	taggedRow := `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(41)</mtext></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`
	evidence := func(mathml string) *Evidence {
		proof := textBlock("proof", "paragraph", int64(637), "Proof: Observe that")
		row := func(id string, formula int64, occurrence string) *Block {
			return &Block{ID: id, Type: "display_math", Entity: int64(638), Pages: []any{int64(1)},
				Content: []*Span{{Type: "math", Formula: formula, Occurrence: occurrence}}}
		}
		e := testEvidence(nil, []*Block{proof, row("d1", int64(3971), "m1"), row("d2", int64(3972), "m2")})
		e.mathRows = testMathRows(t, []MathRecord{{Formula: int64(3972), MathML: mathml}},
			[]RetentionOccurrence{{Formula: int64(3972), ID: "m2"}}, nil)
		return e
	}
	label := &LabelRecord{Name: "equation:m:k", Counter: "proof", Number: "39", Anchor: "proof.39",
		Entity: int64(638), TargetEntity: int64(637), Formula: int64(3972), MathEnvironment: "align*",
		MathRow: int64(1), Seq: int64(53162)}
	if got := resolvedBlock(t, evidence(emptyRow), label); got != "d2" {
		t.Fatalf("starred row label targets %q, want its display d2", got)
	}
	// A starred row printing another tag still matches no row.
	if got := resolvedBlock(t, evidence(taggedRow), label); got != "" {
		t.Fatalf("label of a row printing (41) targets %q, want no target", got)
	}
}

// A label in a starred display without a row of its own still names the enclosing
// numbered element (its section heading), as before.
func TestStarredDisplayLabelWithoutRowKeepsEnclosingHeading(t *testing.T) {
	heading := textBlock("heading", "heading", int64(26), "4.2 Induction step")
	display := &Block{ID: "display", Type: "display_math", Entity: int64(28), Pages: []any{int64(1)},
		Content: []*Span{{Type: "math", Formula: int64(9), Occurrence: "m9"}}}
	e := testEvidence(nil, []*Block{heading, display})
	e.mathRows = testMathRows(t, nil, nil, nil)
	label := &LabelRecord{Name: "eq:plain", Counter: "subsection", Number: "4.2",
		Entity: int64(28), TargetEntity: int64(26), Formula: int64(9), MathEnvironment: "gather*", Seq: int64(12)}
	if got := resolvedBlock(t, e, label); got != "heading" {
		t.Fatalf("rowless starred label targets %q, want the enclosing heading", got)
	}
}

// A label in an align* row inside a section records the section's counter and number: the
// heading prints that number, so the label names the heading, not its row's display (whose
// row prints no tag). The same row printing the number as its tag names its display.
func TestSectionedStarredRowLabelKeepsHeading(t *testing.T) {
	emptyRow := `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext> </mtext></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`
	taggedRow := `<math display="block"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(4.2)</mtext></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`
	evidence := func(mathml string) *Evidence {
		heading := textBlock("heading", "heading", int64(26), "4.2 Induction step")
		display := &Block{ID: "display", Type: "display_math", Entity: int64(28), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: int64(9), Occurrence: "m9"}}}
		e := testEvidence(nil, []*Block{heading, display})
		e.mathRows = testMathRows(t, []MathRecord{{Formula: int64(9), MathML: mathml}},
			[]RetentionOccurrence{{Formula: int64(9), ID: "m9"}}, nil)
		return e
	}
	label := &LabelRecord{Name: "eq:sectioned", Counter: "subsection", Number: "4.2",
		Entity: int64(28), TargetEntity: int64(26), Formula: int64(9), MathEnvironment: "align*",
		MathRow: int64(1), Seq: int64(12)}
	if got := resolvedBlock(t, evidence(emptyRow), label); got != "heading" {
		t.Fatalf("sectioned starred row label targets %q, want the heading", got)
	}
	if got := resolvedBlock(t, evidence(taggedRow), label); got != "display" {
		t.Fatalf("starred row label printing (4.2) targets %q, want its display", got)
	}
}

// A starred-display row label inside a numbered theorem (papers4/1042 Lemma 26) or a starred
// heading (papers/0060 \section*{S3. ...}) resolves to that enclosing element rather than the
// untagged display.
func TestStarredRowLabelInTheoremOrStarredHeadingKeepsEnclosure(t *testing.T) {
	emptyRow := `<math display="block"><mtable class="gather"><mtr><mtd intent=":equation-label"><mtext></mtext></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`
	lemmaHead := textBlock("lemma", "paragraph", int64(1791), "Lemma 26. Let x be given.")
	display := &Block{ID: "display", Type: "display_math", Entity: int64(161), Pages: []any{int64(1)},
		Content: []*Span{{Type: "math", Formula: int64(1596), Occurrence: "m1"}}}
	e := testEvidence([]map[string]any{
		{"kind": "context", "entity": int64(160)},
		{"kind": "context", "entity": int64(161), "parent": int64(160)},
		{"kind": "context", "entity": int64(1791), "parent": int64(160)},
		{"kind": "theorem", "type": "context", "source": "amsthm-arguments", "entity": int64(160), "seq": int64(1)},
	}, []*Block{lemmaHead, display})
	e.mathRows = testMathRows(t, []MathRecord{{Formula: int64(1596), MathML: emptyRow}},
		[]RetentionOccurrence{{Formula: int64(1596), ID: "m1"}}, nil)
	lemmaLabel := &LabelRecord{Name: "eq:nearness1", Counter: "lemma", Number: "26", Anchor: "lemma.26",
		Entity: int64(161), TargetEntity: int64(160), Formula: int64(1596), MathEnvironment: "gather*",
		MathRow: int64(1), Seq: int64(10)}
	if got := resolvedBlock(t, e, lemmaLabel); got != "lemma" {
		t.Fatalf("lemma gather* label targets %q, want lemma", got)
	}

	starredHead := textBlock("head", "section", int64(88), "S3. EIF for incremental difference MSE")
	display2 := &Block{ID: "display2", Type: "display_math", Entity: int64(90), Pages: []any{int64(1)},
		Content: []*Span{{Type: "math", Formula: int64(1358), Occurrence: "m2"}}}
	e2 := testEvidence(nil, []*Block{starredHead, display2})
	e2.mathRows = testMathRows(t, []MathRecord{{Formula: int64(1358), MathML: emptyRow}},
		[]RetentionOccurrence{{Formula: int64(1358), ID: "m2"}}, nil)
	headingLabel := &LabelRecord{Name: "inc_loss_main", Counter: "section", Number: "8", Anchor: "section*.15",
		Entity: int64(90), TargetEntity: int64(88), TreeHeading: int64(88), Formula: int64(1358),
		MathEnvironment: "gather*", MathRow: int64(1), Seq: int64(20)}
	if got := resolvedBlock(t, e2, headingLabel); got != "head" {
		t.Fatalf("starred-heading gather* label targets %q, want head", got)
	}
}
