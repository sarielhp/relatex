package mathexport

import "strings"

// Project the link at its printed position in math. XHTML links are phrasing
// content inside mtext, including in an EPUB. The stored MathML stays intact.
func linkCellReferences(page string, refs []any) string {
	var math *Node
	for _, value := range refs {
		ref, _ := value.(map[string]any)
		box, ok := ref["mtext"].(string)
		if !ok {
			continue
		}
		if math == nil {
			math = ParseRaw(page)
		}
		text, _ := ref["text"].(string)
		target, _ := ref["target"].(string)
		linkTextBox(math, box, text, target)
	}
	if math == nil {
		return page
	}
	return math.String()
}

func linkTextBox(math *Node, box, words, target string) {
	if words == "" || target == "" || strings.Count(box, words) != 1 {
		return
	}
	var token *Node
	for _, n := range math.Descendants() {
		if n.Name != "mtext" || len(n.Children) != 1 || !n.Children[0].Text || n.Children[0].Value() != box {
			continue
		}
		if token != nil {
			return
		}
		token = n
	}
	if token == nil {
		return
	}
	before, after, _ := strings.Cut(box, words)
	anchor := &Node{Name: "a", Parent: token}
	anchor.SetAttribute("xmlns", "http://www.w3.org/1999/xhtml")
	anchor.SetAttribute("href", "#"+target)
	anchor.SetText(words)
	token.Children = nil
	if before != "" {
		token.SetText(before)
	}
	token.Children = append(token.Children, anchor)
	if after != "" {
		token.Children = append(token.Children, &Node{Text: true, Raw: escapeText(after), Parent: token})
	}
}
