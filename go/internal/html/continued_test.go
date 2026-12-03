package html

import (
	"strings"
	"testing"
)

// A later part of a proof a heading interrupted is named after its first part, continued, and names it.
func TestAContinuedProofIsNamedAfterItsFirstPart(t *testing.T) {
	paper := landmarkPaper()
	paper.doc.Nodes["pf2"] = testNode(map[string]any{"id": "pf2", "type": "proof", "children": []any{"pf2p"}, "continues": "pf"})
	paper.doc.Nodes["pf2p"] = testNode(map[string]any{"id": "pf2p", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "More."}}})
	paper.doc.Nodes["s2"].Children = []string{"h2", "pf2", "list"}
	page := paper.RenderNode("root")
	want := `<div id="pf2" data-structure="proof" class="proof" data-continues="pf" role="group" aria-label="Proof, continued">`
	if !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
}
