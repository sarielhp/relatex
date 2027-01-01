package mathexport

import "strings"

// CellReference is the link written after a formula for a reference it prints: its visible
// words, its accessible name and its target. The link is a sibling of the formula in HTML and EPUB.
type CellReference struct {
	Box, Text, Target string
	Short             bool // after a formula in running text: only the number shows
}

// CellReferences leaves the formula intact and links each target the formula's references name,
// once, in the order printed. A reference to a table cell that one exact box spells uniquely
// shows the printed words and is named by the box. Any other is named by name(label, target,
// printed words); below a display formula it shows that name, and in running text its number alone
// (decision 210). A page reference gets no link.
func CellReferences(root *Node, content []any, name func(label, target, text string) string) []CellReference {
	var links []CellReference
	linked := map[string]bool{}
	for _, value := range content {
		ref, _ := value.(map[string]any)
		text, _ := ref["text"].(string)
		target, _ := ref["target"].(string)
		if ref["page"] != nil || text == "" || target == "" || linked[target] {
			continue
		}
		link := CellReference{Text: text, Target: target}
		box, boxed := ref["mtext"].(string)
		switch {
		case boxed && strings.Count(box, text) == 1 && uniqueBox(root, box):
			link.Box = box
		case name != nil:
			label, _ := ref["label"].(string)
			link.Text = name(label, target, text)
			fallthrough
		default:
			link.Box = link.Text
			if link.Short = root.Get("display") != "block"; link.Short {
				link.Text = referenceNumber(link.Box)
			}
		}
		linked[target] = true
		links = append(links, link)
	}
	return links
}

// referenceNumber is the last word of a reference's name, out of the parentheses around it: "3" of
// "Equation (3)". It stays part of the name, so that a spoken command that says it finds the link.
func referenceNumber(name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return name
	}
	last := words[len(words)-1]
	if inner, open := strings.CutPrefix(last, "("); open {
		if number, closed := strings.CutSuffix(inner, ")"); closed && number != "" && !strings.ContainsAny(number, "()") {
			return number
		}
	}
	return last
}

func uniqueBox(root *Node, box string) bool {
	found := false
	for _, n := range root.Descendants() {
		if n.Name != "mtext" || len(n.Children) != 1 || !n.Children[0].Text || n.Children[0].Value() != box {
			continue
		}
		if found {
			return false
		}
		found = true
	}
	return found
}
