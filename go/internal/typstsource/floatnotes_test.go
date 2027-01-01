package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

// renderTwoColumn renders the document on a two-column page (the title block and abstract are page-wide floats).
func renderTwoColumn(t *testing.T, document map[string]any) string {
	t.Helper()
	doc := paperdoc.FromMap(document)
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 12}
	indexDocument(e.ctx)
	return render(e.ctx)
}

// floatAndAfter splits the output at the page-wide float that opens with open: its body and what follows it.
func floatAndAfter(t *testing.T, output, open, closing string) (inside, after string) {
	t.Helper()
	start := strings.Index(output, open)
	if start < 0 {
		t.Fatalf("no float %q in:\n%s", open, output)
	}
	inside, after, found := strings.Cut(output[start:], closing)
	if !found {
		t.Fatalf("the float does not close:\n%s", output)
	}
	return inside, after
}

// M2 (20261217-twocol-front-note-lost): Typst 0.15 counts a footnote set in a float but never prints it, so a
// two-column title block's note is written after the float, hidden and out of the flow, and the float keeps a
// reference to it with the note's own numbering (its mark, "*"); a one-column title block keeps the note in place.
func TestTwoColumnFrontNoteIsWrittenAfterTheFloat(t *testing.T) {
	note := map[string]any{"id": "note1", "type": "note", "number": "*", "children": []any{"noteBody"}}
	noteBody := map[string]any{"id": "noteBody", "type": "paragraph", "content": []any{text("Engine Lab, London.")}}
	authors := map[string]any{"title": "A Study", "authors": []any{map[string]any{"name": "Ada Lovelace"}}}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), map[string]any{"type": "note_reference", "target": "note1"},
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine},
		[]map[string]any{note, noteBody}, authors)
	document["note_order"] = []any{"note1"}
	output := renderTwoColumn(t, document)
	inside, after := floatAndAfter(t, output, "#place(top, float: true, scope: \"parent\")[\n", "\n]\n")
	if !strings.Contains(inside, `Ada Lovelace#footnote(numbering: _ => "*", <fn-1>)`) || strings.Contains(inside, "Engine Lab") {
		t.Errorf("the float keeps a reference with the note's numbering, not the note:\n%s", output)
	}
	if !strings.HasPrefix(after, `#place(hide[#footnote(numbering: _ => "*")[Engine Lab, London.] <fn-1>])`) {
		t.Errorf("the note follows the float, hidden and labelled:\n%s", output)
	}
	one, _ := renderTest(t, document)
	if !strings.Contains(one, `Ada Lovelace#footnote(numbering: _ => "*")[Engine Lab, London.]`) || strings.Contains(one, "hide[") {
		t.Errorf("a one-column title block keeps its note in place:\n%s", one)
	}
}

// A two-column abstract is a page-wide float too: its note follows the abstract's closing brackets, and the text waits
// for its place.
func TestTwoColumnAbstractNoteIsWrittenAfterTheFloat(t *testing.T) {
	first := map[string]any{"id": "a", "type": "paragraph", "content": []any{
		text("First abstract paragraph."), map[string]any{"type": "note_reference", "target": "n"},
	}}
	note := map[string]any{"id": "n", "type": "note", "number": "1", "children": []any{"n-p"}}
	body := paragraphOf("body", strings.Repeat("Body text at the base size. ", 20))
	document := testDocument([]map[string]any{first, body}, []map[string]any{note, paragraphOf("n-p", "An abstract note.")}, nil)
	document["frontmatter"] = map[string]any{"abstract_blocks": []any{"a"}}
	document["note_order"] = []any{"n"}
	output := renderTwoColumn(t, document)
	inside, after := floatAndAfter(t, output, "#place(top, float: true, scope: \"parent\")[#block(", "]]")
	if !strings.Contains(inside, "First abstract paragraph.#footnote(<fn-1>)") || strings.Contains(inside, "An abstract note.") {
		t.Errorf("the abstract keeps a reference, not the note:\n%s", output)
	}
	if !strings.HasPrefix(after, "\n#place.flush()\n#place(hide[#footnote[An abstract note.] <fn-1>])") || strings.Index(output, "Body text") < strings.Index(output, "An abstract note.") {
		t.Errorf("the note follows the abstract, before the body:\n%s", output)
	}
}

// ReleaseFloatNotes moves each carried note to the next release mark: two floats keep their own notes.
func TestReleaseFloatNotesMovesEachNoteToItsFloatsEnd(t *testing.T) {
	carried := func(note string) string { return typstinline.FloatNoteOpen + note + typstinline.FloatNoteClose }
	source := "[A" + carried("n1") + " B" + carried("n2") + "]" + typstinline.FloatNotesRelease + "\nbody\n[C" +
		carried("n3") + "]" + typstinline.FloatNotesRelease + "\ntail"
	want := "[A B]\nn1\nn2\nbody\n[C]\nn3\ntail"
	if got := typstinline.ReleaseFloatNotes(source); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := typstinline.ReleaseFloatNotes("plain"); got != "plain" {
		t.Errorf("a source without marks is unchanged, got %q", got)
	}
}

// A carried note with no float end after it, or marks out of order, fails the stage: the note is never written inside
// the float or dropped.
func TestReleaseFloatNotesFailsOnANoteLeftInItsFloat(t *testing.T) {
	open, closing, release := typstinline.FloatNoteOpen, typstinline.FloatNoteClose, typstinline.FloatNotesRelease
	for name, source := range map[string]string{
		"no float end":  "[A" + open + "n1" + closing + "]",
		"no note end":   "[A" + open + "n1]" + release,
		"stray end":     "[A" + closing + "]" + release,
		"note in note":  "[A" + open + "n1" + open + "n2" + closing + closing + "]" + release,
		"release early": "[A" + open + "n1" + release + closing + "]",
	} {
		var err error
		func() {
			defer stagefail.Recover(&err)
			typstinline.ReleaseFloatNotes(source)
		}()
		if err == nil {
			t.Errorf("%s: want a stage failure for %q", name, source)
		}
	}
}

// Model text never carries a float-note mark into the source: markup text drops it, a string literal escapes it.
func TestModelTextCarriesNoFloatNoteMark(t *testing.T) {
	model := "a" + typstinline.FloatNoteOpen + "b" + typstinline.FloatNoteClose + "c" + typstinline.FloatNotesRelease
	if got := strtext.Escape(model); got != "abc" {
		t.Errorf("Escape kept a mark: %q", got)
	}
	if got := strtext.TypstString(model); got != `"a\u{1d}b\u{1e}c\u{1f}"` {
		t.Errorf("TypstString kept a mark: %q", got)
	}
}
