// suite: unit
package paperdoc

import "testing"

func TestACloseParagraphStandsBehindAParagraph(t *testing.T) {
	for name, test := range map[string]struct {
		kinds   []string // of the children; the last is close
		refused bool
	}{
		"behind a paragraph": {[]string{"paragraph", "paragraph"}, false},
		"the first child":    {[]string{"paragraph"}, true},
		"behind a heading":   {[]string{"heading", "paragraph"}, true},
		"a heading":          {[]string{"paragraph", "heading"}, true},
	} {
		doc := &Document{Nodes: map[string]*Node{}}
		root := &Node{ID: "root", Type: "section"}
		for index, kind := range test.kinds {
			id := string(rune('a' + index))
			doc.Nodes[id] = NodeFromMap(map[string]any{"id": id, "type": kind})
			root.Children = append(root.Children, id)
		}
		last := map[string]any{"id": "x", "type": test.kinds[len(test.kinds)-1], "close": true}
		doc.Nodes[root.Children[len(root.Children)-1]] = NodeFromMap(last)
		doc.Nodes["root"] = root
		refused := func() (failed bool) {
			defer func() { failed = recover() != nil }()
			validateRuleAfterDoc(doc)
			return false
		}()
		if refused != test.refused {
			t.Errorf("%s: refused %v", name, refused)
		}
		if NodeFromMap(last).Map()["close"] != true {
			t.Errorf("%s: the mark is lost", name)
		}
	}
}
