package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/area/formulas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// alignRowEvidence: an align (context 6) of four rows, formulas 80 to 83, each a formula under the display's print
// tree entity holding one line.
func alignRowEvidence(tags map[int64]string) *Evidence {
	records := []map[string]any{}
	tree := []printtree.Entity{{ID: 1, Type: "display", Class: printtree.ClassBox,
		Info: map[string]any{"context": float64(6), "environment": "align"}}}
	for formula := int64(80); formula <= 83; formula++ {
		records = append(records,
			map[string]any{"kind": "math", "formula": formula, "mathml": `<math><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>` +
				tags[formula] + `</mtext></mtd><mtd><mi>x</mi></mtd></mtr></mtable></math>`})
		tree = append(tree,
			printtree.Entity{ID: 2 * formula, Type: "formula", Class: printtree.ClassBox, Parent: 1,
				Info: map[string]any{"formula": float64(formula)}},
			printtree.Entity{ID: 2*formula + 1, Type: "line", Class: printtree.ClassBox, Parent: 2 * formula,
				Info: map[string]any{"line": float64(1), "row": float64(formula - 79)}})
	}
	e := testEvidence(records, nil)
	e.formulaTree = formulas.New(tree, nil)
	return e
}

// An align read row by row whose label the collector bound to the row after the one printing its
// number (second cohort 268: \row@ counted an empty "& \notag" row the collector never read): the
// label names the one row of its alignment that prints "(1b)".
func TestRowLabelNamesTheRowPrintingItsNumber(t *testing.T) {
	e := alignRowEvidence(map[int64]string{80: "(1a)", 82: "(1b)"})
	label := &LabelRecord{Name: "evLambda2", Number: "1b", Formula: int64(83), MathRow: int64(1), Entity: int64(6)}
	if got := e.printedRowLabel(label); !equalValues(got.Formula, int64(82)) {
		t.Fatalf("row label names formula %v, want 82", got.Formula)
	}
	own := *label
	own.Name, own.Number, own.Formula = "evphi", "1a", int64(80)
	if got := e.printedRowLabel(&own); !equalValues(got.Formula, int64(80)) {
		t.Fatalf("a row printing its own number moved to %v", got.Formula)
	}
	twice := alignRowEvidence(map[int64]string{81: "(1b)", 82: "(1b)"})
	if got := twice.printedRowLabel(label); !equalValues(got.Formula, int64(83)) {
		t.Fatalf("a number printed by two rows moved the label to %v", got.Formula)
	}
}

// A label cell holding its tag's formula (\tag{$*$}, books/0007) prints the tag's text and the
// formula's glyphs: a row label finds the row that prints "(∗)".
func TestRowLabelReadsATagFormula(t *testing.T) {
	cell := `<mtd intent=":equation-label"><mtext>(</mtext><mrow class="tag-formula"><mo>∗</mo></mrow><mtext>)</mtext></mtd>`
	records := []map[string]any{{"kind": "math", "formula": int64(5), "mathml": `<math display="block"><mtable class="align"><mtr>` +
		cell + `<mtd><mi>x</mi></mtd></mtr></mtable></math>`}}
	e := testEvidence(records, nil)
	if !e.formulaPrintsTag(int64(5), "(∗)") {
		t.Fatal("the row does not print (∗)")
	}
	if e.formulaPrintsTag(int64(5), "()") {
		t.Fatal("the row prints its tag without the formula")
	}
}
