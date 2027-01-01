package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// An unmarked note no text calls (aastex's preprint notice) follows the body instead of being
// written in the title as a footnote; a marked uncalled note stays in the front matter.
func TestUncalledNotelessNoteFollowsBody(t *testing.T) {
	note := map[string]any{"id": "n", "type": "note", "number": "", "children": []any{"np"}}
	noteText := map[string]any{"id": "np", "type": "paragraph", "content": []any{text("This preprint was prepared.")}}
	title := map[string]any{"id": "t", "type": "paragraph", "content": []any{text("A Study")}}
	body := paragraphOf("p", "Body text.")
	document := testDocument([]map[string]any{title, body}, []map[string]any{note, noteText}, nil)
	nodes := document["nodes"].(map[string]any)
	nodes["root"].(map[string]any)["children"] = []any{"t", "section"}
	document["frontmatter"] = map[string]any{"title": "A Study"}
	document["note_order"] = []any{"n"}
	output, _ := renderTest(t, document)
	const want = `#footnote(numbering: _ => "")[This preprint was prepared.]`
	noteAt, bodyAt := strings.Index(output, want), strings.Index(output, "Body text.")
	if noteAt < 0 || bodyAt < 0 || noteAt < bodyAt {
		t.Errorf("the unmarked uncalled note must follow the body:\n%s", output)
	}
}

func TestMarkedUncalledNoteStaysInFront(t *testing.T) {
	note := map[string]any{"id": "n", "type": "note", "number": "*", "children": []any{"np"}}
	noteText := map[string]any{"id": "np", "type": "paragraph", "content": []any{text("Corresponding author.")}}
	title := map[string]any{"id": "t", "type": "paragraph", "content": []any{text("A Study")}}
	body := paragraphOf("p", "Body text.")
	document := testDocument([]map[string]any{title, body}, []map[string]any{note, noteText}, nil)
	nodes := document["nodes"].(map[string]any)
	nodes["root"].(map[string]any)["children"] = []any{"t", "section"}
	document["frontmatter"] = map[string]any{"title": "A Study"}
	document["note_order"] = []any{"n"}
	output, _ := renderTest(t, document)
	const want = `#footnote(numbering: _ => "*")[Corresponding author.]`
	noteAt, bodyAt := strings.Index(output, want), strings.Index(output, "Body text.")
	if noteAt < 0 || bodyAt < 0 || noteAt > bodyAt {
		t.Errorf("the marked uncalled note must stand in the front matter:\n%s", output)
	}
}

// A \thanks without a mark (papers5/1258's "2010 Mathematics Subject Classification") prints at the foot of the first
// page: it is written with the title, and one LaTeX printed later follows the body.
func TestAnUnmarkedNoteOfTheFirstPageStaysInFront(t *testing.T) {
	for page, inFront := range map[int]bool{1: true, 17: false} {
		document := testDocument([]map[string]any{paragraphOf("p", "Body text.")}, []map[string]any{
			{"id": "t", "type": "paragraph", "content": []any{text("A Study")}},
			{"id": "n", "type": "note", "number": "", "children": []any{"np"}}, paragraphOf("np", "Date: today."),
		}, nil)
		document["nodes"].(map[string]any)["root"].(map[string]any)["children"] = []any{"t", "section"}
		document["frontmatter"] = map[string]any{"title": "A Study"}
		document["note_order"] = []any{"n"}
		doc := paperdoc.FromMap(document)
		e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
		e.ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"np": {page}})
		indexDocument(e.ctx)
		output := render(e.ctx)
		noteAt, bodyAt := strings.Index(output, `#footnote(numbering: _ => "")[Date: today.]`), strings.Index(output, "Body text.")
		if noteAt < 0 || (noteAt < bodyAt) != inFront {
			t.Errorf("a note of page %d stands in front: want %v in:\n%s", page, inFront, output)
		}
	}
}
