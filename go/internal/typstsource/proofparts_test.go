package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// A reference to the first paragraph of a proof keeps its printed equation or page number.
func TestProofHeadParagraphLabelIsPlaced(t *testing.T) {
	for _, tc := range []struct{ label, number, printed, head, body string }{
		{"equation:m:k", "39", "Eq. (39)", "Proof: Observe that.", "Proof: Observe that."},
		{"resized-membership", "68", "369", "Proof. Recall that.", "Recall that."},
	} {
		t.Run(tc.label, func(t *testing.T) {
			proof := map[string]any{"id": "proof", "type": "proof", "children": []any{"head"}}
			head := map[string]any{"id": "head", "type": "paragraph", "content": []any{text(tc.head)}}
			ref := map[string]any{"type": "reference", "label": tc.label, "target": "head", "text": tc.printed}
			paragraph := map[string]any{"id": "p", "type": "paragraph", "content": []any{ref}}
			document := testDocument([]map[string]any{proof, paragraph}, []map[string]any{head},
				map[string][2]string{tc.label: {"head", tc.number}})
			output, placed := renderTest(t, document)
			wantPlaced(t, placed, map[string]string{tc.label: markup.Anchor})
			target := "#metadata(none) <" + tc.label + ">"
			if strings.Count(output, target) != 1 || !strings.Contains(output, "#proof["+target+" "+tc.body+"]") {
				t.Errorf("expected one %s in the proof body:\n%s", target, output)
			}
			link := "#link(<" + tc.label + ">)[" + tc.printed + "]"
			if !strings.Contains(output, link) {
				t.Errorf("missing %s:\n%s", link, output)
			}
		})
	}
}

// A proof a heading interrupted is set in parts: the first keeps its head and has no end mark, a later part has no
// head, the last one the end mark (its printed mark is the template's).
func TestAProofInPartsHasOneHeadAndOneEndMark(t *testing.T) {
	text := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"p1", "p2", "p3"}},
		"p1":   {ID: "p1", Type: "proof", Children: []string{"t1"}},
		"t1":   text("t1", "Proof. The outline."),
		"p2":   {ID: "p2", Type: "proof", Children: []string{"t2"}, Continues: new("p1")},
		"t2":   text("t2", "The first step. □"),
		"p3":   {ID: "p3", Type: "proof", Children: []string{"t3"}, Continues: new("p1")},
		"t3":   text("t3", "The last step. □"),
	}
	e := hosted(core.DocFacts{Document: &paperdoc.Document{Root: "root", Nodes: nodes}, Nodes: nodes},
		seeded(&testWriter{}, core.LabelState{ByTarget: map[string][]string{}, Placed: map[string]string{}}))
	for id, want := range map[string]string{
		"p1": "#proof(qed: false)[The outline.]",
		// A middle part's own printed mark (a claim closed by hand before the heading) stays.
		"p2": "#proof(head: false, qed: false)[The first step. □]",
		"p3": "#proof(head: false)[The last step.]",
	} {
		if got := renderNodeOnly(e.ctx, core.Env{}, id); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}

// A proof's head the collector saw print (its semantics' printed_head, \begin{proof}[\textbf{Proof sketch}]) is the
// proof's title where its first paragraph opens with it and the text alone shows no head (a bold italic head); a
// proof without it, or whose paragraph does not open with it, keeps the template's head and its text as it was.
func TestPrintedProofHeadIsTheTitle(t *testing.T) {
	styled := func(value string) map[string]any {
		return map[string]any{"type": "text", "text": value, "style": map[string]any{"shape": "it", "series": "bx"}}
	}
	italic := func(value string) map[string]any {
		return map[string]any{"type": "text", "text": value, "style": map[string]any{"shape": "it"}}
	}
	for _, tc := range []struct {
		name, printed string
		want, absent  string
	}{
		{"printed", "Proof sketch.", "#proof(title: [Proof sketch])[A sketch.]", "#emph[Proof sketch]"},
		{"unrecorded", "", "#proof[", "title:"},
		{"elsewhere", "Claim.", "#proof[", "title:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proof := map[string]any{"id": "proof", "type": "proof", "children": []any{"head"}}
			if tc.printed != "" {
				proof["semantics"] = map[string]any{"kind": "proof", "printed_head": tc.printed}
			}
			head := map[string]any{"id": "head", "type": "paragraph",
				"content": []any{styled("Proof sketch"), italic("."), text(" A sketch.")}}
			output, _ := renderTest(t, testDocument([]map[string]any{proof}, []map[string]any{head}, nil))
			if !strings.Contains(output, tc.want) || strings.Contains(output, tc.absent) {
				t.Errorf("want %q without %q:\n%s", tc.want, tc.absent, output)
			}
		})
	}
}
