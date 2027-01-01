package frontpage

import (
	"strings"
	"unicode"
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

var scriptMarks = map[string][]string{"msub": {"_"}, "msup": {"^"}, "msubsup": {"_", "^"}, "munderover": {"_", "^"}}

func mathPlainOf(node *xmltree.Node, builder *strings.Builder) {
	if node.Name == "" {
		builder.WriteString(node.Text)
		return
	}
	elements := elementChildren(node)
	marks := scriptMarks[node.Name]
	switch {
	case node.Name == "msqrt":
		builder.WriteString("√" + plainPart(underRoot(node), false))
	case node.Name == "mroot" && len(elements) == 2:
		builder.WriteString("√[" + mathPlainText(elements[1]) + "]" + plainPart(mathPlainText(elements[0]), false))
	case node.Name == "mfrac" && len(elements) == 2:
		over := map[bool]string{true: " choose ", false: "/"}[strings.HasPrefix(node.Attrs["linethickness"], "0")]
		builder.WriteString(plainPart(mathPlainText(elements[0]), true) + over + plainPart(mathPlainText(elements[1]), false))
	case len(marks) > 0 && len(elements) == len(marks)+1:
		mathPlainOf(elements[0], builder)
		for index, mark := range marks {
			builder.WriteString(plainScript(mark, mathPlainText(elements[index+1])))
		}
	default:
		for _, child := range node.Children {
			mathPlainOf(child, builder)
		}
	}
}

func mathPlainText(node *xmltree.Node) string {
	var builder strings.Builder
	mathPlainOf(node, &builder)
	return strings.TrimSpace(builder.String())
}

// underRoot is the text of all that stands under a square root.
func underRoot(root *xmltree.Node) string {
	var builder strings.Builder
	for _, child := range root.Children {
		mathPlainOf(child, &builder)
	}
	return strings.TrimSpace(builder.String())
}

func plainScript(mark, text string) string {
	switch {
	case mark == "^" && strings.Trim(text, "′″‴") == "":
		return text
	case utf8.RuneCountInString(text) > 1:
		return mark + "{" + text + "}"
	}
	return mark + text
}

// plainScripted is one letter with a script (s_{NN} in √s_{NN}).
var plainScripted = rx(`\A\pL[_^](?:\{[^{}]*\}|[^{])\z`)

// plainPart is a part of a fraction or root, in brackets where its end would not be told: a number or one letter has none, and above a
// fraction's line letters and digits have none (2n/3, but 1/(2n)).
func plainPart(text string, above bool) string {
	number := strings.Trim(text, "0123456789.") == ""
	word := above && !strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if number || word || utf8.RuneCountInString(text) == 1 || plainScripted.MatchString(text) {
		return text
	}
	return "(" + text + ")"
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
