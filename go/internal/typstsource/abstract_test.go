package typstsource

import (
	"strings"
	"testing"
)

// abstractDocument: front blocks before the first section, the abstract's blocks named in the front matter.
func abstractDocument(front []map[string]any, abstract []any) map[string]any {
	document := testDocument([]map[string]any{{"id": "body", "type": "paragraph", "content": []any{text("Body.")}}}, nil, nil)
	nodes := document["nodes"].(map[string]any)
	children := []any{}
	for _, node := range front {
		node["children"] = []any{}
		nodes[jsonToS(node["id"])] = node
		children = append(children, node["id"])
	}
	nodes["root"].(map[string]any)["children"] = append(children, "section")
	document["frontmatter"] = map[string]any{"abstract_blocks": abstract}
	return document
}

func paragraphOf(id, value string) map[string]any {
	return map[string]any{"id": id, "type": "paragraph", "content": []any{text(value)}}
}

// An abstract whose first block is its "ABSTRACT" heading line (A&A, papers/0015): the line is consumed
// by the template's own title, and #abstract[ still opens before the text and closes after it once.
func TestAbstractOpensAfterAConsumedHeadingLine(t *testing.T) {
	document := abstractDocument([]map[string]any{paragraphOf("h", " ABSTRACT"), paragraphOf("a", "Aims. We study.")}, []any{"h", "a"})
	output, _ := renderTest(t, document)
	if strings.Count(output, "#abstract[") != 1 || strings.Count(output, "[") != strings.Count(output, "]") {
		t.Fatalf("unbalanced abstract:\n%s", output)
	}
	if !strings.Contains(output, "#abstract[\nAims. We study.\n]") {
		t.Errorf("abstract not wrapped:\n%s", output)
	}
}

// An abstract of two paragraphs, the first opening with its word: one #abstract[ around both, the word dropped.
func TestAbstractWrapsEveryBlock(t *testing.T) {
	document := abstractDocument([]map[string]any{paragraphOf("a", "Abstract. One."), paragraphOf("b", "Two.")}, []any{"a", "b"})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#abstract[\nOne.\n\nTwo.\n]") {
		t.Errorf("abstract not wrapped:\n%s", output)
	}
}
