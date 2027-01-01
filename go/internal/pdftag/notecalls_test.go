package pdftag

import (
	"slices"
	"strings"
	"testing"
)

// callTagger is a paragraph "see1 it", its first note call the digit, and the note.
func callTagger(target string) *tagger {
	glyphs := linkLine("see1it", 10, 100)
	tag := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	tag.doc = &document{Root: "d", Nodes: map[string]node{
		"d": {ID: "d", Type: "document", Children: []string{"p"}},
		"p": {ID: "p", Type: "paragraph", Content: []contentItem{{Type: "text", Text: "see"},
			{Type: "note_reference", Text: "1", Target: target}, {Type: "text", Text: " it"}}},
		"n": {ID: "n", Type: "note", Children: []string{"q"}},
		"q": {ID: "q", Type: "paragraph", Content: []contentItem{{Type: "text", Text: "A note."}}},
	}, BlockOrder: []string{"p"}, NoteOrder: []string{"n"}}
	tag.builder = newBuilder(tag.doc)
	tag.builder.build("d")
	tag.builder.notes()
	tag.linkCount, tag.linkHosts = map[string]int{}, map[string]*selem{}
	return tag
}

func TestNoteCallIsAReferenceToItsNote(t *testing.T) {
	tag := callTagger("n")
	tag.bindNoteCalls()
	host, note := tag.builder.leaves["p"], tag.builder.notesByID["n"]
	if len(host.kids) != 1 || host.kids[0].role != "Reference" || host.kids[0].ref != note || !slices.Equal(note.calls, host.kids) {
		t.Fatalf("paragraph %+v, note %+v", host.kids, note)
	}
	for index, want := range []string{"p", "p", "p", "p#a0", "p", "p"} {
		if got := tag.binding.leafOf[glyphRef{1, index}]; got != want {
			t.Errorf("glyph %d: %s, want %s", index, got, want)
		}
	}
	if tag.report.NoteCalls.References != 1 {
		t.Errorf("report %+v", tag.report.NoteCalls)
	}
	host.kids[0].mcrs, host.mcrs = []mcr{{page: 1, mcid: 1, first: 3}}, []mcr{{page: 1, mcid: 0, first: 0}, {page: 1, mcid: 2, first: 4}}
	var leaves []*selem
	if collectLeaves(host, &leaves); !slices.Equal(leaves, []*selem{host}) {
		t.Errorf("leaves read of their own: %+v", leaves)
	}
}

// A call that is a link stays its Link; one whose note the document lacks, or whose glyphs are not found, is counted.
func TestNoteCallsThatAreNoReferences(t *testing.T) {
	tag := callTagger("n")
	tag.bindLink(1, []bounds{box(tag.painted[1], 3, 1)})
	tag.bindNoteCalls()
	if kids := tag.builder.leaves["p"].kids; len(kids) != 1 || kids[0].role != "Link" || tag.report.NoteCalls.Links != 1 {
		t.Errorf("link: %+v, %+v", kids, tag.report.NoteCalls)
	}
	tag = callTagger("missing")
	tag.bindNoteCalls()
	if len(tag.builder.leaves["p"].kids) != 0 || !slices.Equal(tag.report.NoteCalls.Unbound, []string{"1"}) {
		t.Errorf("no note: %+v", tag.report.NoteCalls)
	}
	tag = callTagger("n")
	tag.painted[1][3].text = "x"
	tag.bindNoteCalls()
	if !slices.Equal(tag.report.NoteCalls.Unbound, []string{"1"}) {
		t.Errorf("no glyph: %+v", tag.report.NoteCalls)
	}
}

// TestCallBehindADisplay: the glyph of a note's call behind a displayed formula, which the formula's leaf holds, is a
// paragraph after the formula; the equation's number may be painted after it, and a formula's own last digit stays.
func TestCallBehindADisplay(t *testing.T) {
	for _, test := range []struct{ painted, number, call, formula string }{
		{"x=25", "", "5", "x=2"},
		{"x=25(5)", "(5)", "5", "x=2(5)"},
		{"x=2", "", "5", "x=2"},
	} {
		glyphs := linkLine(test.painted, 0, 100)
		tag := linkTagger(glyphs, sameLeaves(glyphs, "f"), nil)
		tag.builder = newBuilder(&document{Nodes: map[string]node{"d": {ID: "d", Type: "display_math"}, "f": {ID: "f", MathML: "<math><mi>x</mi></math>"}}})
		items := []contentItem{{Type: "math", Node: "f"}, {Type: "text", Text: test.number}, {Type: "note_reference", Text: test.call, Target: "n"}}
		elements := tag.builder.formulas("d", items)
		if len(elements) != 2 || elements[1].role != "P" || elements[1].leaf != "d#c2" {
			t.Fatalf("%s: elements %+v", test.painted, elements)
		}
		if pieces := tag.builder.itemPieces("d", items); pieces[2].leaf != "d#c2" || pieces[2].note != "n" {
			t.Errorf("%s: pieces %+v", test.painted, pieces)
		}
		tag.bindDisplayCalls()
		read := map[string]string{}
		for index, glyph := range glyphs {
			read[tag.binding.leafOf[glyphRef{1, index}]] += glyph.text
		}
		if want := strings.TrimPrefix(test.painted, "x=2"); read["f"] != test.formula || want != "" && read["d#c2"] != test.call {
			t.Errorf("%s: %v", test.painted, read)
		}
	}
}
