package typstsource

import (
	"strings"
	"testing"
)

// noteDocument: a paragraph calling note n (number "*"), the note's paragraph holding its
// printed mark's formula as a child, and labels (nil: the model records no printed mark).
func noteDocument(labels []any) map[string]any {
	call := map[string]any{"id": "p", "type": "paragraph", "content": []any{text("Martin Strauss"),
		map[string]any{"type": "note_reference", "target": "n"}, text(" wrote this.")}}
	note := map[string]any{"id": "n", "type": "note", "number": "*", "children": []any{"n-p"}}
	if labels != nil {
		note["labels"] = labels
		note["callsites"] = []any{map[string]any{"id": "p", "block": "p"}}
	}
	extra := []map[string]any{note,
		{"id": "n-p", "type": "paragraph", "children": []any{"mark"}, "content": []any{text("Work done at a lab.")}},
		{"id": "mark", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>∗</mo></msup></math>`},
	}
	document := testDocument([]map[string]any{call}, extra, nil)
	document["note_order"] = []any{"n"}
	return document
}

// papers3/0559: \fnsymbol's mark, set as a formula ($^\ast$) LaTeX prints ∗ (U+2217) at the
// call and at the entry. The note's label formula prints at its entry, its text at the call:
// the footnote numbering printed the note number "*" (U+002A) at both, the formula nowhere. The
// call's #super wraps markup, so the formula stands in `$`s while the entry is already math.
func TestFormulaNoteMarkPrintsAsFormula(t *testing.T) {
	output, _ := renderTest(t, noteDocument([]any{map[string]any{"text": "∗", "block": "n-p", "math": "mark"}}))
	call := `Martin Strauss#super[$""^(ast.op)$]#footnote(numbering: _ => "")[`
	if !strings.Contains(output, call) || !strings.Contains(output, `[$""^(ast.op)$Work done at a lab.]`) {
		t.Errorf("want the formula at the call and the entry in:\n%s", output)
	}
	if strings.Contains(output, `"*"`) {
		t.Errorf("the ASCII number must not print:\n%s", output)
	}
}

// A note whose mark the model printed as a numeral ("1", an amsart \thanks) keeps that number,
// which prints beside the formula at the call and the entry (the number is no ASCII "*").
func TestNumeralFormulaNoteKeepsItsNumber(t *testing.T) {
	document := noteDocument([]any{map[string]any{"text": "1", "block": "n-p", "math": "mark"}})
	document["nodes"].(map[string]any)["n"].(map[string]any)["number"] = "1"
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `#footnote(numbering: _ => "1")[Work done at a lab.]`) {
		t.Errorf("want the numeral kept in:\n%s", output)
	}
	if !strings.Contains(output, `Martin Strauss#super[$""^(ast.op)$]#footnote`) {
		t.Errorf("want the mark still at the call in:\n%s", output)
	}
}

// noteWithMarks: a paragraph calling note n, the note's paragraph, and math nodes by id; labels
// pairs each label's text with its math node.
func noteWithMarks(labels []any, math []map[string]any, extraContent []any) map[string]any {
	call := map[string]any{"id": "p", "type": "paragraph", "content": []any{text("Martin Strauss"),
		map[string]any{"type": "note_reference", "target": "n"}, text(" wrote this.")}}
	note := map[string]any{"id": "n", "type": "note", "number": "*", "children": []any{"n-p"},
		"labels": labels, "callsites": []any{map[string]any{"id": "p", "block": "p"}}}
	content := append(extraContent, text("Work done at a lab."))
	extra := []map[string]any{note,
		{"id": "n-p", "type": "paragraph", "children": []any{}, "content": content},
	}
	extra = append(extra, math...)
	document := testDocument([]map[string]any{call}, extra, nil)
	document["note_order"] = []any{"n"}
	return document
}

// A note carrying two marks prints both, in order, at the call and at the entry.
func TestFormulaNoteWithTwoMarksPrintsBoth(t *testing.T) {
	document := noteWithMarks(
		[]any{map[string]any{"text": "∗", "block": "n-p", "math": "m1"},
			map[string]any{"text": "†", "block": "n-p", "math": "m2"}},
		[]map[string]any{
			{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>∗</mo></msup></math>`},
			{"id": "m2", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>†</mo></msup></math>`},
		}, nil)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `Martin Strauss#super[$""^(ast.op)$,$""^(dagger)$]#footnote(numbering: _ => "")[`) {
		t.Errorf("want both marks at the call in:\n%s", output)
	}
	if !strings.Contains(output, `[$""^(ast.op)$ \ $""^(dagger)$Work done at a lab.]`) {
		t.Errorf("want both marks at the entry in:\n%s", output)
	}
}

// A note called inside a float prints its mark at the call and its entry with it.
func TestFormulaNoteInsideAFloat(t *testing.T) {
	document := noteWithMarks([]any{map[string]any{"text": "∗", "block": "n-p", "math": "m1"}},
		[]map[string]any{{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>∗</mo></msup></math>`}}, nil)
	nodes := document["nodes"].(map[string]any)
	nodes["fl"] = map[string]any{"id": "fl", "type": "figure_float", "children": []any{"p", "capwrap"}}
	nodes["capwrap"] = map[string]any{"id": "capwrap", "type": "float_caption", "children": []any{"cap"}}
	nodes["cap"] = map[string]any{"id": "cap", "type": "paragraph", "content": []any{text("Figure 1: A figure.")}}
	nodes["section"].(map[string]any)["children"] = []any{"fl"}
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `Martin Strauss#super[$""^(ast.op)$]#footnote(numbering: _ => "")[$""^(ast.op)$Work done at a lab.]`) {
		t.Errorf("want the note's mark and entry in the float in:\n%s", output)
	}
}

// A note whose model records no formula mark (or a label without its formula) keeps the
// numbering it had.
func TestTextNoteMarkKeepsNumbering(t *testing.T) {
	for name, labels := range map[string][]any{
		"no label":       nil,
		"label, no math": {map[string]any{"text": "∗", "block": "n-p"}},
		"label, no node": {map[string]any{"text": "∗", "block": "n-p", "math": "missing"}},
		"label, no text": {map[string]any{"text": " ", "block": "n-p", "math": "mark"}},
	} {
		output, _ := renderTest(t, noteDocument(labels))
		if !strings.Contains(output, `Martin Strauss#footnote(numbering: _ => "*")[Work done at a lab.]`) {
			t.Errorf("%s: want the numbering kept in:\n%s", name, output)
		}
	}
}

// A labelled formula-marked note (\ref prints its number): the numbering is the one constant
// override, so it prints the recorded mark's text (∗, U+2217) instead of the ASCII "*" the
// override carries; a numeral override is no formula mark's text and keeps its number.
func TestLabelledFormulaNoteKeepsNumbering(t *testing.T) {
	document := noteDocument([]any{map[string]any{"text": "∗", "block": "n-p", "math": "mark"}})
	document["labels"] = map[string]any{"fn": map[string]any{"target": "n-p", "number": "*"}}
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `Martin Strauss#footnote(numbering: _ => "∗")[`) || strings.Contains(output, `"*"`) {
		t.Errorf("want the recorded mark as the numbering for a labelled note in:\n%s", output)
	}
}

// A labelled note with two formula marks keeps the series override: one constant numbering
// cannot print both marks (known limit, plans/bugs.md, papers3/0669).
func TestLabelledTwoMarkFormulaNoteKeepsOverride(t *testing.T) {
	document := noteWithMarks(
		[]any{map[string]any{"text": "∗", "block": "n-p", "math": "m1"},
			map[string]any{"text": "†", "block": "n-p", "math": "m2"}},
		[]map[string]any{
			{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>∗</mo></msup></math>`},
			{"id": "m2", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>†</mo></msup></math>`},
		}, nil)
	document["labels"] = map[string]any{"fn": map[string]any{"target": "n-p", "number": "*"}}
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `Martin Strauss#footnote(numbering: _ => "*")[`) {
		t.Errorf("want the override kept for a labelled two-mark note in:\n%s", output)
	}
}
