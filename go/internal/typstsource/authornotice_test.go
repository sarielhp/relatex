package typstsource

import (
	"strings"
	"testing"
)

// A line set above two columns writes the note it calls (papers4/1090's author block, which the front matter does not
// hold); the title calls it no second time.
func TestLineAboveTwoColumnsWritesItsOwnNote(t *testing.T) {
	names := map[string]any{"id": "names", "type": "paragraph", "content": []any{text("Ada Lovelace"),
		map[string]any{"type": "note_reference", "target": "n"}, text(" at the college")}}
	front := map[string]any{"title": "A Study", "abstract": "We study a thing.", "abstract_blocks": []any{"abs"}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), names, paragraphOf("abs", "We study a thing.")},
		[]map[string]any{{"id": "n", "type": "note", "number": "∗", "children": []any{"np"}}, paragraphOf("np", "Equal work.")}, front)
	document["note_order"] = []any{"n"}
	output := renderTwoColumn(t, document)
	wantAll(t, output, "strong[A Study]", `Ada Lovelace#footnote(numbering: _ => "∗"`)
	if strings.Index(output, "Ada Lovelace") > strings.Index(output, "We study a thing.") {
		t.Errorf("the line stands above the abstract:\n%s", output)
	}
}
