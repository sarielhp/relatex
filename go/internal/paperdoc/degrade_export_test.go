package paperdoc

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
)

func degradeBuilder(t *testing.T) *builder {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := diagnostics.LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	return &builder{diagnostics: diagnostics.New(profile, nil, false), reading: readingOf(map[string]any{})}
}

func TestInvisibleMathDegradesToADiagnostic(t *testing.T) {
	b := degradeBuilder(t)
	math := MathRetentionIn{Status: "verified", Diagnostics: []MathRetentionDiagIn{{Code: "math_without_visible_nodes", Formulas: []any{int64(195), int64(7)}}}}
	if !b.degradeInvisibleMath(math) {
		t.Fatal("formulas without visible nodes must degrade")
	}
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	if !strings.Contains(lines, "math.nothing_visible") || !strings.Contains(lines, "195, 7") {
		t.Fatalf("diagnostics: %s", lines)
	}
	other := MathRetentionIn{Status: "unresolved", Diagnostics: []MathRetentionDiagIn{{Code: "missing_mathml", Formulas: []any{int64(1)}}}}
	if b.degradeInvisibleMath(other) {
		t.Fatal("another unresolved math code must still stop the export")
	}
}

// A heading inside an open list (h_fit: \subsection in an itemize) stays text of it: the loss is
// a warning naming the heading command, the block and the source position.
func TestHeadingInsideBlockDegradesToAWarning(t *testing.T) {
	if degradable["heading_inside_block"] != "structure.heading_in_block" {
		t.Fatal("heading_inside_block must degrade")
	}
	b := degradeBuilder(t)
	b.degrade(decodeDegradationRow(map[string]any{"code": "heading_inside_block", "counter": "subsection", "block": "list_item", "file": "h_fit.tex", "line": int64(1035)}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	for _, want := range []string{"structure.heading_in_block", "warning", "subsection", "list_item", "h_fit.tex:1035"} {
		if !strings.Contains(lines, want) {
			t.Fatalf("missing %q in %s", want, lines)
		}
	}
}

// A \multirow cut short at a row that prints in its columns (papers3/0829, 0624) is declared in
// TeX's terms, the form the floats check accepts.
func TestCutMultirowIsDeclaredInTeXTerms(t *testing.T) {
	b := degradeBuilder(t)
	b.degrade(decodeDegradationRow(map[string]any{"code": "cut_multirow", "table": int64(3), "cell": int64(57), "row": int64(10), "column": int64(2),
		"rowspan": int64(2), "kept": int64(1), "printed_row": int64(11)}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	want := `warning[table.span_shortened]: a \multirow (table 3, cell 57 at row 10, column 2) spans 1 of the 2 rows ` +
		"it names: row 11 prints its own text in its columns"
	if !strings.Contains(lines, want) {
		t.Fatalf("missing %q in %s", want, lines)
	}
}

func TestUnsupportedGraphicSourceDegrades(t *testing.T) {
	if degradable["unsupported_graphic_source"] != "figure.source_unsupported" {
		t.Fatal("unsupported_graphic_source must degrade")
	}
	b := degradeBuilder(t)
	b.degrade(decodeDegradationRow(map[string]any{"code": "unsupported_graphic_source", "reason": "unbound image placement", "image": "figs/qed_duck.pdf"}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	if !strings.Contains(lines, "figure.source_unsupported") || !strings.Contains(lines, "unbound image placement: figs/qed_duck.pdf") {
		t.Fatalf("diagnostics: %s", lines)
	}
}

// A label TeX set on no element whose uses print its number (\newconstant's counter, a class's affiliation mark) is
// declared with its name and exact printed text, the form the labels check accepts; one nothing references and no class
// mark stays an unreferenced label.
func TestMarkerLabelIsDeclaredWithItsPrintedText(t *testing.T) {
	b := degradeBuilder(t)
	span := map[string]any{"type": "reference", "id": "r1", "reference": int64(1), "text": "1", "target": "co:c5"}
	b.reading = readingOf(map[string]any{"math_references": []any{map[string]any{"occurrence": "m3", "content": []any{span}}}})
	b.degrade(decodeDegradationRow(map[string]any{"code": "unresolved_label_owner", "label": "co:c5", "marker": "1", "front_mark": false}))
	b.degrade(decodeDegradationRow(map[string]any{"code": "unresolved_label_owner", "label": "label1", "marker": "a", "front_mark": true}))
	b.degrade(decodeDegradationRow(map[string]any{"code": "unresolved_label_owner", "label": "n", "marker": "2", "front_mark": false}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	for _, want := range []string{"label co:c5: warning[label.unowned_marker]: label co:c5 is set on no element and prints «1»",
		"label label1: warning[label.unowned_marker]: label label1 is set on no element and prints «a»",
		"label n: whatever[label.unowned_unreferenced]"} {
		if !strings.Contains(lines, want) {
			t.Errorf("missing %q in %s", want, lines)
		}
	}
}

// A label whose only references are typeset inside formulas (a paper's \showmark{m:a} printing
// c_{\ref{m:a}}) is referenced: without an owner it loses visible links, an alert, not a label
// nothing refers to.
func TestLabelReferencedOnlyInsideAFormulaIsReferenced(t *testing.T) {
	b := degradeBuilder(t)
	span := map[string]any{"type": "reference", "id": "r1", "reference": int64(1), "text": "1", "target": "m:a"}
	b.reading = readingOf(map[string]any{"math_references": []any{map[string]any{"occurrence": "m3", "content": []any{span}}}})
	b.degrade(decodeDegradationRow(map[string]any{"code": "unresolved_label_owner", "label": "m:a"}))
	b.degrade(decodeDegradationRow(map[string]any{"code": "unresolved_label_owner", "label": "m:b"}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	if !strings.Contains(lines, "label m:a: alert[label.unresolved_owner]") ||
		!strings.Contains(lines, "label m:b: whatever[label.unowned_unreferenced]") {
		t.Fatalf("diagnostics: %s", lines)
	}
}

// An upward \multirow is declared in TeX's terms, the form the floats check accepts.
func TestUpwardMultirowIsDeclaredInTeXTerms(t *testing.T) {
	b := degradeBuilder(t)
	b.degrade(decodeDegradationRow(map[string]any{"code": "upward_multirow", "table": int64(10), "cell": int64(57), "row": int64(4), "column": int64(1),
		"rowspan": int64(5)}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	want := `warning[table.span_flattened]: an upward \multirow (table 10, cell 57 at row 4, column 1) names the 5 rows above ` +
		"its own: it prints in its own row, not across them"
	if !strings.Contains(lines, want) {
		t.Fatalf("missing %q in %s", want, lines)
	}
}

// The columns a grid drops are declared as TeX numbers them, the form the floats check reads cells through.
func TestDroppedColumnsAreDeclaredInTeXTerms(t *testing.T) {
	b := degradeBuilder(t)
	b.degrade(decodeDegradationRow(map[string]any{"code": "dropped_columns", "table": int64(11), "columns": []any{int64(3), int64(5)}}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	want := "warning[table.columns_dropped]: columns 3, 5 of table 11 measure a scaled point and hold no cell of their own: " +
		"the document has none of them"
	if !strings.Contains(lines, want) {
		t.Fatalf("missing %q in %s", want, lines)
	}
}

// A \multirow cut at a rule printed across its columns (papers4:1159) is declared in TeX's terms with the row the
// rule follows, the form the floats check accepts.
func TestRuleCutMultirowIsDeclaredInTeXTerms(t *testing.T) {
	b := degradeBuilder(t)
	b.degrade(decodeDegradationRow(map[string]any{"code": "cut_multirow", "table": int64(5), "cell": int64(69), "row": int64(9), "column": int64(1),
		"rowspan": int64(9), "kept": int64(8), "rule_after": int64(16)}))
	lines := strings.Join(b.diagnostics.Lines("whatever"), "\n")
	want := `warning[table.span_shortened]: a \multirow (table 5, cell 69 at row 9, column 1) spans 8 of the 9 rows ` +
		"it names: a rule printed across its columns follows row 16"
	if !strings.Contains(lines, want) {
		t.Fatalf("missing %q in %s", want, lines)
	}
}
