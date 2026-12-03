package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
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
			wantPlaced(t, placed, map[string]string{tc.label: anchor})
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
	e := &exporter{document: &paperdoc.Document{Root: "root", Nodes: nodes}, nodes: nodes, labelsByTarget: map[string][]string{},
		placed: map[string]string{}, consumed: map[string]bool{}}
	for id, want := range map[string]string{
		"p1": "#proof(qed: false)[The outline.]",
		// A middle part's own printed mark (a claim closed by hand before the heading) stays.
		"p2": "#proof(head: false, qed: false)[The first step. □]",
		"p3": "#proof(head: false)[The last step.]",
	} {
		if got := e.renderNodeOnly(id); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}
