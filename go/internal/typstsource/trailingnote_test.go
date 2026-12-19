package typstsource

import (
	"strings"
	"testing"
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
