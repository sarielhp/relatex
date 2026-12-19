package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

func lemma(id, paragraph string) (map[string]any, map[string]any) {
	semantics := map[string]any{"kind": "theorem", "title": "Lemma", "printed_head": "Lemma 1."}
	node := map[string]any{"id": id, "type": "theorem", "semantics": semantics, "children": []any{paragraph}}
	return node, map[string]any{"id": paragraph, "type": "paragraph", "content": []any{text("Lemma 1. Every set is a set.")}}
}

// A theorem shown again under the number it printed before (papers4/1081) and carrying its own label is
// referred to: its figure needs a numbering to be referenced, and it counts nothing.
func TestRestatedTheoremWithALabelIsReferable(t *testing.T) {
	first, firstText := lemma("t1", "p1")
	again, againText := lemma("t2", "p2")
	document := testDocument([]map[string]any{first, again}, []map[string]any{firstText, againText},
		map[string][2]string{"l-main": {"t1", "1"}, "l-again": {"t2", "1"}})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `(number: "1", restated: true, referable: true)[`) || !strings.Contains(output, "<l-again>") {
		t.Errorf("restated labelled theorem not referable:\n%s", output)
	}
	if strings.Count(output, "referable: true") != 1 {
		t.Errorf("only the restatement is referable:\n%s", output)
	}
}

// A display set without a formula (an equation in a minipage in a tabular, papers5/1263 ineq:1) still
// places its label, as a link target.
func TestFormulaLessDisplayPlacesItsLabel(t *testing.T) {
	display := map[string]any{"id": "d", "type": "display_math", "content": []any{text("(3)")}}
	output, placed := renderTest(t, testDocument([]map[string]any{display}, nil, map[string][2]string{"ineq:1": {"d", "3"}}))
	if placed["ineq:1"] != markup.Anchor || !strings.Contains(output, "<ineq:1>") {
		t.Errorf("label not placed (%v):\n%s", placed, output)
	}
}

// The title's notes, no text calls, are written after the body but count before it: the body's first
// note, printed 1 again, carries the counter update, not the title's (papers6/0378, 3/0669).
func TestTitleNotesCountBeforeTheBody(t *testing.T) {
	noteText := func(id, text string) map[string]any {
		return map[string]any{"id": id + "-p", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": text}}}
	}
	call := map[string]any{"id": "p", "type": "paragraph", "content": []any{text("Body"), map[string]any{"type": "note_reference", "target": "b"}}}
	extra := []map[string]any{
		{"id": "a", "type": "note", "number": "1", "children": []any{"a-p"}}, noteText("a", "Title note."),
		{"id": "b", "type": "note", "number": "1", "children": []any{"b-p"}}, noteText("b", "Body note."),
	}
	document := testDocument([]map[string]any{call}, extra, nil)
	document["note_order"] = []any{"a", "b"}
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#counter(footnote).update(0)#footnote[Body note.]") || strings.Contains(output, "#counter(footnote).update(0)#footnote[Title") {
		t.Errorf("update misplaced:\n%s", output)
	}
}

// A float whose caption prints no number (Beamer's "Figure: text", slides/0019) is still a figure of
// LaTeX's, numbered by none, with the caption text as printed.
func TestUnnumberedCaptionIsAFigure(t *testing.T) {
	top := []map[string]any{{"id": "f1", "type": "figure_float", "children": []any{"c1"}}}
	extra := []map[string]any{
		{"id": "c1", "type": "float_caption", "children": []any{"c1-text"}},
		{"id": "c1-text", "type": "paragraph", "content": []any{text("Figure: A picture.")}},
	}
	output, _ := renderTest(t, testDocument(top, extra, nil))
	if !strings.Contains(output, "caption: [Figure: A picture.]") || !strings.Contains(output, "numbering: none") {
		t.Errorf("unnumbered caption not a figure:\n%s", output)
	}
}

// \label{} names a label of no characters (papers4/0969): the writer places it like any other.
func TestEmptyLabelIsPlaced(t *testing.T) {
	document := testDocument([]map[string]any{display("d", "m")}, []map[string]any{mathNode("m")}, map[string][2]string{"": {"d", "1"}})
	output, placed := renderTest(t, document)
	if placed[unnamedLabel] == "" || !strings.Contains(output, "<l->") {
		t.Errorf("empty label not placed (%v):\n%s", placed, output)
	}
}

func TestUnnumberedDocumentRestatedTheoremNoDuplicateNumberArg(t *testing.T) {
	semantics := map[string]any{"kind": "theorem", "title": "Claim", "environment": "document"}
	thm := map[string]any{"id": "t1", "type": "theorem", "semantics": semantics, "children": []any{"p1"}}
	p1 := map[string]any{"id": "p1", "type": "paragraph", "content": []any{text("Claim. True.")}}
	output, _ := renderTest(t, testDocument([]map[string]any{thm}, []map[string]any{p1}, nil))
	if !strings.Contains(output, "#claim(number: none, restated: true)[True.]") {
		t.Errorf("unexpected number arguments in restated document theorem:\n%s", output)
	}
}

func TestRootLevelTheoremHoistsScopeRules(t *testing.T) {
	semantics := map[string]any{"kind": "theorem", "title": "Lemma", "printed_head": "Lemma 1."}
	thm := map[string]any{"id": "t1", "type": "theorem", "semantics": semantics, "children": []any{"p1"}}
	p1 := map[string]any{"id": "p1", "type": "paragraph", "content": []any{text("Lemma 1. Holds.")}}
	doc := map[string]any{
		"root": "root",
		"nodes": map[string]any{
			"root": map[string]any{"id": "root", "type": "document", "children": []any{"t1"}},
			"t1":   thm,
			"p1":   p1,
		},
		"labels": map[string]any{},
	}
	output, _ := renderTest(t, doc)
	if !strings.Contains(output, "#let lemma = ltd-theorem(") {
		t.Errorf("root-level theorem did not hoist its helper:\n%s", output)
	}
}

func TestTabbingMergesDoNotDuplicateConsecutiveLabels(t *testing.T) {
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"sec"}},
		"sec":  map[string]any{"id": "sec", "type": "section", "children": []any{"l1", "l2", "b1", "l3", "b2"}},
		"l1":   map[string]any{"id": "l1", "type": "paragraph", "content": []any{text("1.")}},
		"l2":   map[string]any{"id": "l2", "type": "paragraph", "content": []any{text("1a.")}},
		"b1":   map[string]any{"id": "b1", "type": "paragraph", "content": []any{text("First entry")}},
		"l3":   map[string]any{"id": "l3", "type": "paragraph", "content": []any{text("2.")}},
		"b2":   map[string]any{"id": "b2", "type": "paragraph", "content": []any{text("Second entry")}},
	}
	doc := map[string]any{"root": "root", "nodes": nodes, "labels": map[string]any{
		"tab:a": map[string]any{"target": "l2", "number": "1a"},
	}}
	output, _ := renderTest(t, doc)
	if strings.Count(output, "1a.") != 1 {
		t.Errorf("tabbing label duplicated:\n%s", output)
	}
	if !strings.Contains(output, "<tab:a>") {
		t.Errorf("consumed tabbing label anchor dropped:\n%s", output)
	}
}
