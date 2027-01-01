package typstsource

import (
	"strings"
	"testing"
)

// A two-column abstract sharing a section with a later body paragraph (acmart before \maketitle,
// 20261216-abstract-double-place): the abstract's note releases after its float, and PageFloat
// does not leak through the section container into the trailing body paragraph's footnote.
func TestTwoColumnSectionAbstractDoesNotLeakPageFloatToBodyNote(t *testing.T) {
	heading := map[string]any{
		"id": "h", "type": "heading", "content": []any{text("Abstract")},
		"semantics": map[string]any{"kind": "heading", "level": 1},
	}
	first := map[string]any{"id": "a", "type": "paragraph", "content": []any{
		text("First abstract paragraph."), map[string]any{"type": "note_reference", "target": "n-abs"},
	}}
	body := map[string]any{"id": "body", "type": "paragraph", "content": []any{
		text(strings.Repeat("Body text at the base size. ", 12)),
		map[string]any{"type": "note_reference", "target": "n-body"},
	}}
	extra := []map[string]any{
		{"id": "n-abs", "type": "note", "number": "1", "children": []any{"n-abs-p"}},
		paragraphOf("n-abs-p", "An abstract note."),
		{"id": "n-body", "type": "note", "number": "2", "children": []any{"n-body-p"}},
		paragraphOf("n-body-p", "A body note after the abstract."),
	}
	document := testDocument([]map[string]any{heading, first, body}, extra, nil)
	document["frontmatter"] = map[string]any{"abstract_blocks": []any{"a"}}
	document["note_order"] = []any{"n-abs", "n-body"}

	output := renderTwoColumn(t, document)
	inside, after := floatAndAfter(t, output, "#place(top, float: true, scope: \"parent\")[#block(", "]]")
	if !strings.Contains(inside, "First abstract paragraph.#footnote(<fn-1>)") || strings.Contains(inside, "An abstract note.") {
		t.Errorf("the abstract float keeps a reference, not the note body:\n%s", output)
	}
	if !strings.HasPrefix(after, "\n#place.flush()\n#place(hide[#footnote[An abstract note.] <fn-1>])") {
		t.Errorf("the abstract note follows the float, hidden and labelled:\n%s", output)
	}
	if !strings.Contains(after, "#footnote[A body note after the abstract.]") || strings.Contains(after, "hide[#footnote[A body note") {
		t.Errorf("the trailing body note must print in place, not hidden as a float note:\n%s", output)
	}
}

// A two-column front matter float with a title note, an author note, and an uncalled marked note
// releases all three after the float, each keeping its own numbering mark. Because front.Matter
// attaches uncalled marked notes inside the title block before the authors, the released order
// matches the emitted markup order (title, uncalled note, author).
func TestTwoColumnFrontMatterReleasesTitleAuthorAndUncalledNotes(t *testing.T) {
	titleLine := map[string]any{"id": "title", "type": "paragraph", "content": []any{
		text("A Study"), map[string]any{"type": "note_reference", "target": "n-title"},
	}}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), map[string]any{"type": "note_reference", "target": "n-author"},
	}}
	authors := map[string]any{"title": "A Study", "authors": []any{map[string]any{"name": "Ada Lovelace"}}}
	extra := []map[string]any{
		{"id": "n-title", "type": "note", "number": "*", "children": []any{"n-title-p"}},
		paragraphOf("n-title-p", "Grant funding note."),
		{"id": "n-author", "type": "note", "number": "†", "children": []any{"n-author-p"}},
		paragraphOf("n-author-p", "Engine Lab, London."),
		{"id": "n-cor", "type": "note", "number": "‡", "children": []any{"n-cor-p"}},
		paragraphOf("n-cor-p", "Corresponding author note."),
	}
	document := frontDocument([]map[string]any{titleLine, authorLine}, extra, authors)
	document["note_order"] = []any{"n-title", "n-author", "n-cor"}

	output := renderTwoColumn(t, document)
	inside, after := floatAndAfter(t, output, "#place(top, float: true, scope: \"parent\")[\n", "\n]\n")
	for _, want := range []string{
		`#footnote(numbering: _ => "*", <fn-1>)`,
		`#footnote(numbering: _ => "†", <fn-2>)`,
		`#footnote(numbering: _ => "‡", <fn-3>)`,
	} {
		if !strings.Contains(inside, want) {
			t.Errorf("want reference %q inside front float:\n%s", want, inside)
		}
	}
	for _, leaked := range []string{"Grant funding note.", "Engine Lab, London.", "Corresponding author note."} {
		if strings.Contains(inside, leaked) {
			t.Errorf("note text %q must not stay inside front float:\n%s", leaked, inside)
		}
	}
	wantAfter := strings.Join([]string{
		`#place(hide[#footnote(numbering: _ => "*")[Grant funding note.] <fn-1>])`,
		`#place(hide[#footnote(numbering: _ => "‡")[Corresponding author note.] <fn-3>])`,
		`#place(hide[#footnote(numbering: _ => "†")[Engine Lab, London.] <fn-2>])`,
	}, "\n")
	if !strings.HasPrefix(after, wantAfter) {
		t.Errorf("want released notes prefix:\n%s\ngot:\n%s", wantAfter, after)
	}
}
