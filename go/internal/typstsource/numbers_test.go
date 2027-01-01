package typstsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/blocks"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

// A display numbered by a function prints its whole tag in a reference: "(15a)" is the
// reference: "(" @ref ")", the preamble leaves the numbering's own parentheses off the reference (papers2/0245 printed ((15a))).
func TestReferenceToAnOverriddenTagKeepsOneParenthesis(t *testing.T) {
	e := seeded(hosted(core.DocFacts{Document: &paperdoc.Document{Labels: map[string]*paperdoc.Label{"eq:a": {Number: new("15a")}}}}, &testWriter{}), core.LabelState{Numbers: map[string]string{}, Placed: map[string]string{}, Names: map[string]string{"eq:a": "eq:a"}})
	tag := "(15a)"
	blocks.Equation(e.ctx, core.Env{}, "x", &blocks.Tag{Text: tag}, "eq:a")
	e.ctx.Labels.BeginPass()
	got := typstinline.Reference(e.ctx, &paperdoc.Span{Type: "reference", Text: new("(15a)"), Label: new("eq:a")})
	if want := "(" + typstinline.RefMark("eq:a") + ")"; got != want {
		t.Errorf("reference = %q, want %q", got, want)
	}
}

// A Beamer title's \footnote (slides/0005) is written once, in the title, not again among the
// notes no text calls.
func TestTitleNoteIsWrittenOnce(t *testing.T) {
	note := map[string]any{"id": "n1", "type": "note", "children": []any{"np"}, "number": "1", "callsites": []any{"t"}}
	noteText := map[string]any{"id": "np", "type": "paragraph", "content": []any{text("Based on a book.")}}
	title := map[string]any{"id": "t", "type": "paragraph", "children": []any{}, "content": []any{text("Finance"),
		map[string]any{"type": "note_reference", "target": "n1"}}}
	document := testDocument(nil, []map[string]any{note, noteText}, nil)
	nodes := document["nodes"].(map[string]any)
	root := nodes["root"].(map[string]any)
	root["children"] = []any{"t", "section"}
	nodes["t"] = title
	document["frontmatter"] = map[string]any{"title": "Finance"}
	document["note_order"] = []any{"n1"}
	output, _ := renderTest(t, document)
	if count := strings.Count(output, "Based on a book."); count != 1 {
		t.Errorf("the note is written %d times:\n%s", count, output)
	}
}

// A caption whose head is set in bold with no separator ("Fig. 9 Comparisons", papers3/0837)
// is a figure; an algorithm float among the figures names its own supplement.
func TestBareCaptionHeadMakesAFigure(t *testing.T) {
	float := func(id, caption, head, rest string) []map[string]any {
		return []map[string]any{
			{"id": id, "type": "figure_float", "children": []any{caption}},
			{"id": caption, "type": "float_caption", "children": []any{caption + "-text"}},
			{"id": caption + "-text", "type": "paragraph", "content": []any{boldText(head), text(rest)}},
		}
	}
	first, second := float("f1", "c1", "Fig. 1", " A picture."), float("f2", "c2", "Algorithm 1", " Steps.")
	// An empty \caption{} leaves the head alone, in the class's plain font (papers4/1108).
	third := float("f3", "c3", "Fig. 2", "")
	third[2]["content"] = []any{text("Fig. 2")}
	extra := slices.Concat(first[1:], second[1:], third[1:])
	document := testDocument([]map[string]any{first[0], second[0], third[0]}, extra, nil)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "caption: [],\n  kind: image,") {
		t.Errorf("empty caption:\n%s", output)
	}
	if !strings.Contains(output, "caption: [A picture.],\n  kind: image,") {
		t.Errorf("figure:\n%s", output)
	}
	if !strings.Contains(output, "caption: [Steps.],\n  kind: image, supplement: [Algorithm],") {
		t.Errorf("algorithm:\n%s", output)
	}
	if !strings.Contains(output, "set figure(supplement: [Fig.])") {
		t.Errorf("supplement:\n%s", output)
	}
}

// An uncaptioned float emits an unnumbered #figure so counts see it while numbered figures
// before and after keep LaTeX's numbers (books/0007).
func TestUncaptionedFloatDoesNotShiftNumberedFigures(t *testing.T) {
	captioned := func(id, caption, head string) []map[string]any {
		return []map[string]any{
			{"id": id, "type": "figure_float", "children": []any{id + "-body", caption}},
			{"id": id + "-body", "type": "paragraph", "content": []any{text(id + " body")}},
			{"id": caption, "type": "float_caption", "children": []any{caption + "-text"}},
			{"id": caption + "-text", "type": "paragraph", "content": []any{text(head)}},
		}
	}
	first := captioned("f1", "c1", "Figure 1: First.")
	second := captioned("f2", "c2", "Figure 2: Second.")
	bareFig := []map[string]any{
		{"id": "fb", "type": "figure_float", "children": []any{"fb-body"}},
		{"id": "fb-body", "type": "paragraph", "content": []any{text("Uncaptioned figure")}},
	}
	bareTab := []map[string]any{
		{"id": "tb", "type": "table_float", "children": []any{"tb-body"}},
		{"id": "tb-body", "type": "paragraph", "content": []any{text("Uncaptioned table")}},
	}
	extra := slices.Concat(first[1:], bareFig[1:], bareTab[1:], second[1:])
	document := testDocument([]map[string]any{first[0], bareFig[0], bareTab[0], second[0]}, extra, nil)
	output, _ := renderTest(t, document)
	for _, want := range []string{
		"#figure(\n  [Uncaptioned figure],\n  kind: image, numbering: none,\n)",
		"#figure(\n  [Uncaptioned table],\n  kind: table, numbering: none,\n)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
	if strings.Contains(output, ".update(") {
		t.Errorf("unexpected counter update after uncaptioned float:\n%s", output)
	}
	typstBin, typstErr := exec.LookPath("typst")
	if typstErr != nil {
		t.Skip("typst not installed")
	}
	workDir := t.TempDir()
	mainPath := filepath.Join(workDir, "main.typ")
	if writeErr := os.WriteFile(mainPath, []byte(output), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	writeSupportTest(t, workDir)
	queried, queryErr := exec.Command(typstBin, "eval", "--ignore-system-fonts", "--format", "json", "--in", mainPath,
		`query(figure).map(f => if f.numbering != none { counter(figure.where(kind: f.kind)).at(f.location()) } else { none })`).CombinedOutput()
	if queryErr != nil {
		t.Fatalf("typst eval failed: %v\n%s\n%s", queryErr, queried, output)
	}
	if got := strings.TrimSpace(string(queried)); got != "[[1],null,null,[2]]" {
		t.Errorf("figure numbers = %s, want [[1],null,null,[2]]", got)
	}
}
