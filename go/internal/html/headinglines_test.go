package html

import (
	"strings"
	"testing"
)

// A heading of several lines (decision 126: a beamer title broken with \\, title and subtitle, an
// IEEEtran appendix's mark and title) is one h element: the lines are separated by the space every
// reader reads and a <br>. A one-line heading is written as before.
func TestAHeadingOfSeveralLinesIsOneElement(t *testing.T) {
	document := map[string]any{
		"root": "doc",
		"nodes": map[string]any{
			"doc": map[string]any{"type": "document", "children": []any{"s1", "s2"}},
			"s1":  map[string]any{"type": "section", "children": []any{"h1"}},
			"s2":  map[string]any{"type": "section", "children": []any{"h2"}},
			"h1": map[string]any{"type": "heading", "content": []any{
				map[string]any{"type": "text", "text": "Appendix A"},
				map[string]any{"type": "text", "text": " ", "line_break": true},
				map[string]any{"type": "text", "text": "Proof of the Lemma"},
			}},
			"h2": map[string]any{"type": "heading", "content": []any{map[string]any{"type": "text", "text": "Introduction"}}},
		},
	}
	paper := testPaper(document, nil)
	two := paper.plainNode("h1", paper.doc.Nodes["h1"], "heading")
	if strings.Count(two, "<h2") != 1 || !strings.Contains(two, `Appendix A</span><span data-line-break data-kind="text"> <br></span><span`) ||
		!strings.Contains(two, "Proof of the Lemma") {
		t.Errorf("two lines, one heading: %s", two)
	}
	one := paper.plainNode("h2", paper.doc.Nodes["h2"], "heading")
	if strings.Contains(one, "<br>") || strings.Count(one, "<h2") != 1 {
		t.Errorf("a one-line heading has no break: %s", one)
	}
}
