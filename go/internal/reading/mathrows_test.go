package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/area/formulas"
	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// A gather row is read row by row when the print tree sets its formula as a row of a gather display (a line under
// it), labelled or not; a gather formula the tree does not place, or a build without the tree, keeps no rows.
func testMathRows(t *testing.T, records []MathRecord, occurrences []RetentionOccurrence, tree areas.Formulas) *mathRows {
	t.Helper()
	rows, err := newMathRows(records, occurrences, tree, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestGatherRowsComeFromThePrintTree(t *testing.T) {
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="gather">` +
		`<mtr><mtd intent=":equation-label"><mtext>(3)</mtext></mtd><mtd><mi>u</mi></mtd></mtr></mtable></math>`
	records := []MathRecord{{Formula: int64(5), MathML: mathml}}
	occurrences := []RetentionOccurrence{{Formula: int64(5), ID: "m1"}}
	if rows := testMathRows(t, records, occurrences, nil); len(rows.rows) != 0 {
		t.Fatalf("a gather formula without a tree has rows %v", rows.rows)
	}
	tree := formulas.New([]printtree.Entity{
		{ID: 1, Type: "display", Class: printtree.ClassBox, Info: map[string]any{"context": float64(9), "environment": "gather"}},
		{ID: 2, Type: "formula", Class: printtree.ClassBox, Parent: 1, Info: map[string]any{"formula": float64(5), "native_row": true}},
		{ID: 3, Type: "line", Class: printtree.ClassBox, Parent: 2, Info: map[string]any{"line": float64(1), "row": float64(1), "tag": "(3)"}},
	}, nil)
	rows := testMathRows(t, records, occurrences, tree)
	if len(rows.rows) != 1 || rows.rows[0].Tag != "(3)" {
		t.Fatalf("gather rows %v", rows.rows)
	}
	if rows := testMathRows(t, records, occurrences, formulas.New(nil, nil)); len(rows.rows) != 0 {
		t.Fatalf("an unplaced gather formula has rows %v", rows.rows)
	}
}

const eqnarrayRows = `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="eqnarray">` +
	`<mtr><mtd intent=":equation-label"><mtext>(6)</mtext></mtd><mtd><mi>x</mi></mtd></mtr>` +
	`<mtr><mtd intent=":equation-label"><mtext>(7)</mtext></mtd><mtd><mi>y</mi></mtd></mtr></mtable></math>`

// An eqnarray is read row by row, as an align is: a label names the row printing its number.
func TestEqnarrayLabelsNameTheRowPrintingTheirNumber(t *testing.T) {
	records := []MathRecord{{Formula: int64(5), MathML: eqnarrayRows}}
	rows := testMathRows(t, records, []RetentionOccurrence{{Formula: int64(5), ID: "m1"}}, nil)
	if len(rows.rows) != 2 {
		t.Fatalf("rows %v, want two", rows.rows)
	}
	block := &Block{Content: []*Span{{Type: "math", Formula: int64(5), Occurrence: "m1"}}}
	label := &LabelRecord{MathEnvironment: "eqnarray", MathRow: int64(2), Formula: int64(5), Number: "7"}
	row, ok, err := rows.target(label, block)
	if err != nil || !ok || row != "m1.r2" {
		t.Fatalf("label 7 targets %v (%v), want row m1.r2", row, ok)
	}
	label.Number = "6"
	if _, ok, err := rows.target(label, block); err != nil || ok {
		t.Fatal("label 6 names row 2, which prints (7)")
	}
}

// Math in a tag keeps its minus signs in the row's tag, as its label cell prints them and as
// the document validation reads them (second cohort 511); a label still matches it.
func TestRowTagKeepsTheMinusSignsOfMathInTheTag(t *testing.T) {
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="align">` +
		`<mtr><mtd intent=":equation-label"><mtext>(use c1−s)</mtext></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`
	rows := testMathRows(t, []MathRecord{{Formula: int64(5), MathML: mathml}}, []RetentionOccurrence{{Formula: int64(5), ID: "m1"}}, nil)
	if len(rows.rows) != 1 || rows.rows[0].Tag != "(use c1−s)" {
		t.Fatalf("rows %v, want the tag (use c1−s)", rows.rows)
	}
	block := &Block{Content: []*Span{{Type: "math", Formula: int64(5), Occurrence: "m1"}}}
	label := &LabelRecord{MathEnvironment: "align", MathRow: int64(1), Formula: int64(5), Number: "use c1-s"}
	if row, ok, err := rows.target(label, block); err != nil || !ok || row != "m1.r1" {
		t.Fatalf("label targets %v (%v), want row m1.r1", row, ok)
	}
}

// \tag{$*$} prints the asterisk operator in its label cell, (∗), U+2217; the label's number is the
// source's {$*$}: they name one row (books/0007 eq:uses-sum-over-paths). Another symbol does not.
func TestRowTagOfAMathAsteriskIsNamedByItsLabel(t *testing.T) {
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="align">` +
		`<mtr><mtd intent=":equation-label"><mtext>(</mtext><mrow class="tag-formula"><mo>∗</mo></mrow><mtext>)</mtext></mtd>` +
		`<mtd><mi>x</mi></mtd></mtr></mtable></math>`
	rows := testMathRows(t, []MathRecord{{Formula: int64(5), MathML: mathml}}, []RetentionOccurrence{{Formula: int64(5), ID: "m1"}}, nil)
	block := &Block{Content: []*Span{{Type: "math", Formula: int64(5), Occurrence: "m1"}}}
	label := &LabelRecord{MathEnvironment: "align", MathRow: int64(1), Formula: int64(5), Number: "{$*$}"}
	if row, ok, err := rows.target(label, block); err != nil || !ok || row != "m1.r1" {
		t.Fatalf("label targets %v (%v), want row m1.r1", row, ok)
	}
	label.Number = `{$\dagger $}`
	if _, ok, err := rows.target(label, block); err != nil || ok {
		t.Fatal("label † names a row printing ∗")
	}
}

// A tag typeset as math (\tag{$A'$}) prints math italic letters and a prime in its label cell: the
// label {$A'$} names that row; a different letter does not.
func TestRowTagTypesetAsMathIsNamedByItsLabel(t *testing.T) {
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="align">` +
		`<mtr><mtd intent=":equation-label"><mtext>(</mtext><mrow class="tag-formula"><msup><mi>𝐴</mi><mo>′</mo></msup></mrow><mtext>)</mtext></mtd>` +
		`<mtd><mi>x</mi></mtd></mtr></mtable></math>`
	rows := testMathRows(t, []MathRecord{{Formula: int64(5), MathML: mathml}}, []RetentionOccurrence{{Formula: int64(5), ID: "m1"}}, nil)
	block := &Block{Content: []*Span{{Type: "math", Formula: int64(5), Occurrence: "m1"}}}
	label := &LabelRecord{MathEnvironment: "align", MathRow: int64(1), Formula: int64(5), Number: "{$A'$}"}
	if row, ok, err := rows.target(label, block); err != nil || !ok || row != "m1.r1" {
		t.Fatalf("label targets %v (%v), want row m1.r1", row, ok)
	}
	label.Number = "{$B'$}"
	if _, ok, err := rows.target(label, block); err != nil || ok {
		t.Fatal("label B' names a row printing A'")
	}
}

// A display formula whose mixed tag carries no tag mark (books/0004 page 541 in a proof
// display: \tag{for $r = ...$} unmarked, where plain text marks it) is a merged tag row: TeX
// set the tag's math as part of the row. A tag-marked row, a tag of math alone, and a formula
// that is no display are not. A merged row's label text reads as its mtext alone (the
// finished MathML splices the tag math bare into the cell; labelCellText).
func TestMergedTagRowCarriesNoTagMark(t *testing.T) {
	mixed := `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="align"><mtr>` +
		`<mtd intent=":equation-label"><mtext>(for </mtext><mrow class="tag-formula"><mi>r</mi><mo>=</mo></mrow><mtext>)</mtext></mtd>` +
		`<mtd><mi>x</mi></mtd></mtr></mtable></math>`
	pure := `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="align"><mtr>` +
		`<mtd intent=":equation-label"><mtext>(</mtext><mrow class="tag-formula"><mi>r</mi></mrow><mtext>)</mtext></mtd>` +
		`<mtd><mi>x</mi></mtd></mtr></mtable></math>`
	cases := map[string]struct {
		mathml  string
		tagged  bool
		display bool
		merged  bool
	}{
		"unmarked mixed tag":   {mixed, false, true, true},
		"marked mixed tag":     {mixed, true, true, false},
		"unmarked pure tag":    {pure, false, true, false},
		"unmarked inline math": {mixed, false, false, false},
	}
	for name, test := range cases {
		records := []map[string]any{{"kind": "math", "formula": int64(7), "mathml": test.mathml}}
		e := testEvidence(records, nil)
		if test.tagged {
			e.taggedFormulas = map[string]int64{"7": 7}
		}
		blockType := "display_math"
		if !test.display {
			blockType = "paragraph"
		}
		e.noteMergedTagRow(&pendingMath{block: &Block{Type: blockType}, formula: int64(7)})
		_, merged := e.mergedTagRows["7"]
		if merged != test.merged {
			t.Errorf("%s: merged %v, want %v", name, merged, test.merged)
		}
	}

	root, err := xmltree.Parse(`<math><mtable><mtr><mtd intent=":equation-label"><mtext>(for </mtext>` +
		`<mrow class="tag-formula"><mi>r</mi><mo>=</mo></mrow><mtext>)</mtext></mtd></mtr></mtable></math>`)
	if err != nil {
		t.Fatal(err)
	}
	cell := root.Elements()[0].Elements()[0].Elements()[0]
	if got := labelCellText(cell, true); got != "(for )" {
		t.Errorf("merged label text %q, want (for )", got)
	}
	if got := labelCellText(cell, false); got != "(for r=)" {
		t.Errorf("label text %q, want (for r=)", got)
	}
	pureRoot, err := xmltree.Parse(`<math><mtable><mtr><mtd intent=":equation-label"><mtext>(</mtext>` +
		`<mrow class="tag-formula"><mi>r</mi></mrow><mtext>)</mtext></mtd></mtr></mtable></math>`)
	if err != nil {
		t.Fatal(err)
	}
	pureCell := pureRoot.Elements()[0].Elements()[0].Elements()[0]
	if got := labelCellText(pureCell, true); got != "(r)" {
		t.Errorf("merged pure-math label text %q, want (r)", got)
	}
}

// A reference to a text tag with an apostrophe (\tag{D'}) prints the typographic one, and to a math
// tag with a prime the prime sign; both name the recorded number.
func TestApostropheSpellingsAreOneNumber(t *testing.T) {
	for _, printed := range []string{"D’", "D′", "D'"} {
		if got := apostrophes.Replace(printed); got != "D'" {
			t.Errorf("%q folds to %q, want D'", printed, got)
		}
	}
}
