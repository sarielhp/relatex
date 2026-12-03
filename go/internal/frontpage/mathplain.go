package frontpage

import (
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// MathPlainTyped formats a formula's MathML as plain text keeping its scripts ("^", "_").
func MathPlainTyped(mathml string) (string, error) {
	root, err := xmltree.Parse(mathml)
	if err != nil {
		return "", err
	}
	var builder strings.Builder
	mathPlainOf(root, &builder)
	return builder.String(), nil
}

var scriptMarks = map[string][]string{"msub": {"_"}, "msup": {"^"}, "msubsup": {"_", "^"}}

func mathPlainOf(node *xmltree.Node, builder *strings.Builder) {
	if node.Name == "" {
		builder.WriteString(node.Text)
		return
	}
	if node.Name == "msqrt" {
		builder.WriteString("√")
	}
	elements := elementChildren(node)
	marks, scripted := scriptMarks[node.Name]
	if !scripted || len(elements) != len(marks)+1 {
		for _, child := range node.Children {
			mathPlainOf(child, builder)
		}
		return
	}
	mathPlainOf(elements[0], builder)
	for index, mark := range marks {
		var script strings.Builder
		mathPlainOf(elements[index+1], &script)
		text := strings.TrimSpace(script.String())
		if utf8.RuneCountInString(text) > 1 {
			text = "{" + text + "}"
		}
		builder.WriteString(mark + text)
	}
}

func elementChildren(node *xmltree.Node) []*xmltree.Node {
	var elements []*xmltree.Node
	for _, child := range node.Children {
		if child.Name != "" {
			elements = append(elements, child)
		}
	}
	return elements
}
