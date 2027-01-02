package typstsource

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	call := `Martin Strauss$""^(ast.op)$#footnote(numbering: _ => "")[`
	if !strings.Contains(output, call) || !strings.Contains(output, `[$""^(ast.op)$Work done at a lab.]`) {
		t.Errorf("want the formula at the call and the entry in:\n%s", output)
	}
	if strings.Contains(output, `"*"`) {
		t.Errorf("the ASCII number must not print:\n%s", output)
	}
}

// A note whose mark the model printed as a numeral ("1", an amsart \thanks) prints its
// formula at the call and at the entry's start. The numbering is empty: a constant "1"
// would print the numeral as text beside the formula at both places.
func TestNumeralFormulaNoteEntryIsFormulaNotText(t *testing.T) {
	document := noteWithMarks(
		[]any{map[string]any{"text": "1", "block": "n-p", "math": "m1"}},
		[]map[string]any{
			{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mn>1</mn></msup></math>`},
		}, nil)
	document["nodes"].(map[string]any)["n"].(map[string]any)["number"] = "1"
	output, _ := renderTest(t, document)
	if want := `Martin Strauss$""^1$#footnote(numbering: _ => "")[$""^1$Work done at a lab.]`; !strings.Contains(output, want) {
		t.Errorf("want %q in:\n%s", want, output)
	}
	if strings.Contains(output, `numbering: _ => "1"`) {
		t.Errorf("the numeral must not print as text beside the formula:\n%s", output)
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
	if !strings.Contains(output, `Martin Strauss$""^(ast.op)$#super[,]$""^(dagger)$#footnote(numbering: _ => "")[`) {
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
	if !strings.Contains(output, `Martin Strauss$""^(ast.op)$#footnote(numbering: _ => "")[$""^(ast.op)$Work done at a lab.]`) {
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

// A labelled formula-marked note (\ref prints its number): its formula prints at the call
// and at the entry's start with an empty numbering (never the ASCII "*" or the mark text
// beside it); the label is an anchor so references keep the recorded number instead of an
// empty footnote numbering.
func TestLabelledFormulaNotePrintsFormulaAtEntry(t *testing.T) {
	document := noteDocument([]any{map[string]any{"text": "∗", "block": "n-p", "math": "mark"}})
	document["labels"] = map[string]any{"fn": map[string]any{"target": "n-p", "number": "*"}}
	output, placements := renderTest(t, document)
	want := `Martin Strauss$""^(ast.op)$#footnote(numbering: _ => "")[$""^(ast.op)$Work done at a lab.] <fn>`
	if !strings.Contains(output, want) || strings.Contains(output, `numbering: _ => "∗"`) || strings.Contains(output, `"*"`) {
		t.Errorf("want %q in:\n%s", want, output)
	}
	if placements["fn"] != "anchor" {
		t.Errorf("want the formula note's label as an anchor, got %q", placements["fn"])
	}
}

// compiledText compiles a rendered body with Typst and returns the PDF's extracted text.
func compiledText(t *testing.T, body string) string {
	t.Helper()
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		if os.Getenv("GITHUB_ACTIONS") != "" {
			t.Skip("no typst or pdftotext on the public runner; the development gates have both")
		}
		t.Fatal("typst and pdftotext are required for the compiled writer tests")
	}
	directory := t.TempDir()
	preamble, readErr := os.ReadFile(filepath.Join(testRoot, "lib", "relatex", "typst_source_preamble.typ"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if writeErr := os.WriteFile(filepath.Join(directory, "prefix.typ"), preamble, 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	main := filepath.Join(directory, "main.typ")
	if writeErr := os.WriteFile(main, []byte(body), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	pdf := filepath.Join(directory, "main.pdf")
	if out, compileErr := exec.Command(typst, "compile", "--ignore-system-fonts", main, pdf).CombinedOutput(); compileErr != nil {
		t.Fatalf("typst compile: %v\n%s\nsource:\n%s", compileErr, out, body)
	}
	out, runErr := exec.Command(pdftotext, "-raw", pdf, "-").Output()
	if runErr != nil {
		t.Fatalf("pdftotext: %v", runErr)
	}
	return string(out)
}

// A formula-marked note called twice prints its formula mark at both calls (the second
// call's footnote reference would print its numbering as text) and once at its entry.
func TestFormulaNoteCalledTwicePrintsMarkAtBothCalls(t *testing.T) {
	document := noteWithMarks(
		[]any{map[string]any{"text": "1", "block": "n-p", "math": "m1"}},
		[]map[string]any{
			{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mn>1</mn></msup></math>`},
		}, nil)
	nodes := document["nodes"].(map[string]any)
	note := nodes["n"].(map[string]any)
	note["number"] = "1"
	note["callsites"] = []any{map[string]any{"id": "p", "block": "p"}, map[string]any{"id": "q", "block": "q"}}
	call := nodes["p"].(map[string]any)
	call["content"] = []any{text("Martin Strauss"), map[string]any{"type": "note_reference", "target": "n"},
		text(" wrote this."), map[string]any{"type": "note_reference", "target": "n"}, text(" again.")}
	output, _ := renderTest(t, document)
	want := `Martin Strauss$""^1$#footnote(numbering: _ => "")[$""^1$Work done at a lab.] <fn-1> ` +
		`wrote this.#link(<fn-1>)[$""^1$] again.`
	if !strings.Contains(output, want) || strings.Contains(output, "#hide") {
		t.Errorf("want %q in:\n%s", want, output)
	}
	text := compiledText(t, output)
	if !strings.Contains(text, "Martin Strauss1") || !strings.Contains(text, "wrote this.1") {
		t.Errorf("want the formula mark at both calls in the compiled text:\n%s", text)
	}
	if got := strings.Count(text, "1"); got != 3 {
		t.Errorf("want two call marks and one entry mark (three 1s), got %d:\n%s", got, text)
	}
	if got := strings.Count(text, "Work done at a lab."); got != 1 {
		t.Errorf("want one footnote entry, got %d:\n%s", got, text)
	}
	// The second call's linked mark has exactly the width of the first call's mark: no hidden
	// footnote reference widening it.
	measured := compiledText(t, output+"\n#context [W #(measure[$\"\"^1$].width / 1pt) "+
		"#(measure[#link(<fn-1>)[$\"\"^1$]].width / 1pt)]\n")
	fields := strings.Fields(measured)
	widths := []float64{}
	for index, field := range fields {
		if field == "W" && index+2 < len(fields) {
			first, firstErr := strconv.ParseFloat(fields[index+1], 64)
			second, secondErr := strconv.ParseFloat(fields[index+2], 64)
			if firstErr == nil && secondErr == nil {
				widths = []float64{first, second}
			}
		}
	}
	if len(widths) != 2 || math.Abs(widths[0]-widths[1]) > 0.01 {
		t.Errorf("want the second call's mark width equal to the first call's (no extra width), got %v:\n%s", widths, measured)
	}
}

// A \ref to a labelled formula-marked note prints the number LaTeX recorded: the label is
// an anchor (the note's empty numbering would print nothing) and the reference links the
// printed number.
func TestLabelledFormulaNoteReferencePrintsRecordedNumber(t *testing.T) {
	document := noteWithMarks(
		[]any{map[string]any{"text": "1", "block": "n-p", "math": "m1"}},
		[]map[string]any{
			{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mn>1</mn></msup></math>`},
		}, nil)
	nodes := document["nodes"].(map[string]any)
	nodes["n"].(map[string]any)["number"] = "1"
	document["labels"] = map[string]any{"fn": map[string]any{"target": "n-p", "number": "1"}}
	call := nodes["p"].(map[string]any)
	call["content"] = []any{text("Martin Strauss"), map[string]any{"type": "note_reference", "target": "n"},
		text(" wrote this. See "), map[string]any{"type": "reference", "label": "fn", "target": "n-p", "text": "1"}, text(".")}
	output, placements := renderTest(t, document)
	if placements["fn"] != "anchor" {
		t.Errorf("want the formula note's label as an anchor, got %q", placements["fn"])
	}
	if !strings.Contains(output, `#link(<fn>)[1]`) {
		t.Errorf("want the reference to link the recorded number in:\n%s", output)
	}
	text := compiledText(t, output)
	if !strings.Contains(text, "See 1.") {
		t.Errorf("want the reference to print 1 in the compiled text:\n%s", text)
	}
}

// A labelled note with two formula marks prints both at the call and the entry, in order,
// with an empty numbering (no constant override beside them; papers3/0669).
func TestLabelledTwoMarkFormulaNotePrintsBoth(t *testing.T) {
	document := noteWithMarks(
		[]any{map[string]any{"text": "∗", "block": "n-p", "math": "m1"},
			map[string]any{"text": "†", "block": "n-p", "math": "m2"}},
		[]map[string]any{
			{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>∗</mo></msup></math>`},
			{"id": "m2", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>†</mo></msup></math>`},
		}, nil)
	document["labels"] = map[string]any{"fn": map[string]any{"target": "n-p", "number": "*"}}
	output, _ := renderTest(t, document)
	want := `Martin Strauss$""^(ast.op)$#super[,]$""^(dagger)$#footnote(numbering: _ => "")[$""^(ast.op)$ \ $""^(dagger)$Work done at a lab.] <fn>`
	if !strings.Contains(output, want) || strings.Contains(output, `numbering: _ => "*"`) {
		t.Errorf("want %q in:\n%s", want, output)
	}
}
