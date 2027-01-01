package typstsource

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// readAt gives the node the entity TeX's print tree has for it.
func readAt(entity int64, node map[string]any) map[string]any {
	node["provenance"] = map[string]any{"inspection_key": "k", "source_hint": "unavailable", "entity": entity}
	return node
}

// lostCalls is a document of the blocks whose notes n1 and n2 (numbers 1 and 2), read as entities 10 and 20, the model
// has no call of.
func lostCalls(blocks ...map[string]any) map[string]any {
	extra := []map[string]any{
		readAt(10, map[string]any{"id": "n1", "type": "note", "number": "1", "children": []any{"n1-p"}}), paragraphOf("n1-p", "First note."),
		readAt(20, map[string]any{"id": "n2", "type": "note", "number": "2", "children": []any{"n2-p"}}), paragraphOf("n2-p", "Second note."),
	}
	document := testDocument(blocks, extra, nil)
	document["note_order"] = []any{"n1", "n2"}
	return document
}

func headingAt(entity int64) map[string]any {
	return readAt(entity, map[string]any{"id": "h" + strconv.FormatInt(entity, 10), "type": "heading", "content": []any{text("Part")}})
}

// revtex's footnotes (papers5/1192) reach the model without their calls; the marks the text prints raised are them.
func TestRaisedMarksCallTheNotesWithoutACall(t *testing.T) {
	output, _ := renderTest(t, lostCalls(
		map[string]any{"id": "a", "type": "paragraph", "content": []any{text("One"), superText("1"), text(" here.")}},
		map[string]any{"id": "b", "type": "paragraph", "content": []any{text("Two"), superText("2"), text(" there.")}}))
	for _, want := range []string{"One#footnote[First note.] here.", "Two#footnote[Second note.] there."} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
}

// A mark printed twice, or before the mark of the note before it, is not known to be the call.
func TestAnUncertainRaisedMarkCallsNoNote(t *testing.T) {
	twice, _ := renderTest(t, lostCalls(
		map[string]any{"id": "a", "type": "paragraph", "content": []any{text("One"), superText("1"), text(" and"), superText("1"), text(" here.")}}))
	if strings.Contains(twice, "One#footnote") || strings.Contains(twice, "and#footnote") {
		t.Errorf("a mark printed twice became a call:\n%s", twice)
	}
	swapped, _ := renderTest(t, lostCalls(
		map[string]any{"id": "a", "type": "paragraph", "content": []any{text("Two"), superText("2"), text(" one"), superText("1"), text(" here.")}}))
	if !strings.Contains(swapped, "one#footnote[First note.]") || strings.Contains(swapped, "Two#footnote") {
		t.Errorf("a mark out of order became a call:\n%s", swapped)
	}
}

// The raised 2 of "10 m²" is no call of note 2, whether TeX read the note before that paragraph or after it.
func TestAnExponentOfTheTextCallsNoNote(t *testing.T) {
	area := map[string]any{"id": "a", "type": "paragraph", "content": []any{text("An area of 10 m"), superText("2"), text(" is enough.")}}
	for name, blocks := range map[string][]map[string]any{
		"note read before": {paragraphOf("p", "Words."), headingAt(25), area},
		"note read after":  {area, headingAt(15), paragraphOf("p", "Words.")},
	} {
		output, _ := renderTest(t, lostCalls(blocks...))
		if !strings.Contains(output, "10 m#super(typographic: true)[2] is enough.") || strings.Count(output, "Second note.") != 1 {
			t.Errorf("%s: the exponent must stay and the note be set once elsewhere:\n%s", name, output)
		}
	}
	output, _ := renderTest(t, lostCalls(headingAt(15), area, headingAt(25)))
	if !strings.Contains(output, "#footnote[Second note.] is enough.") {
		t.Errorf("a mark where TeX read the note is its call:\n%s", output)
	}
}

// A mark on another page than the note is no call of it.
func TestAMarkOnAnotherPageCallsNoNote(t *testing.T) {
	for page, called := range map[int]bool{4: true, 7: false} {
		document := lostCalls(map[string]any{"id": "a", "type": "paragraph", "content": []any{text("One"), superText("1"), text(" here.")}})
		doc := paperdoc.FromMap(document)
		e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
		e.ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"n1-p": {4}, "a": {page}})
		indexDocument(e.ctx)
		if output := render(e.ctx); strings.Contains(output, "One#footnote[First note.]") != called {
			t.Errorf("the mark on page %d, the note on page 4: call %v wanted in:\n%s", page, called, output)
		}
	}
}

// A note called in a display (papers2/0511) is set with the formula, not on the title.
func TestADisplaysNoteIsSetWithTheFormula(t *testing.T) {
	shown := display("d", "m")
	shown["content"] = append(shown["content"].([]any), map[string]any{"type": "note_reference", "target": "n1"})
	document := lostCalls(shown)
	nodes := document["nodes"].(map[string]any)
	nodes["m"] = mathNode("m")
	nodes["n1"].(map[string]any)["callsites"] = []any{map[string]any{"id": "d", "block": "d"}}
	document["note_order"] = []any{"n1"}
	delete(nodes, "n2")
	output, _ := renderTest(t, document)
	if !strings.Contains(output, " #h(0pt)#box[#footnote[First note.]] $") || strings.Count(output, "First note.") != 1 {
		t.Errorf("want the note inside the display's end, once, in:\n%s", output)
	}
}
