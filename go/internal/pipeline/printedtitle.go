package pipeline

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// printedTitle is the title as the report names the document: a title set on two lines whose second
// line is smaller (a publisher's "do not distribute" notice under a book's title, which \title takes
// along) is its first line; any other title is the front matter's whole. The notice is the page's, not
// the title's (decision 196, item 16).
func printedTitle(document map[string]any, title string) string {
	doc := paperdoc.FromMap(document)
	lines := []printedLine{}
	for _, id := range doc.MainBlockOrder {
		node := doc.Nodes[id]
		if node == nil {
			continue
		}
		if node.Type == "heading" || len(lines) == 2 {
			break
		}
		if line := paragraphLine(node); line.text != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 2 && lines[1].size < lines[0].size &&
		strings.Join(strings.Fields(title), " ") == lines[0].text+" "+lines[1].text {
		return lines[0].text
	}
	return title
}

// printedLine is a paragraph's text, white space normalised, and the type size of its first run.
type printedLine struct {
	text string
	size float64
}

func paragraphLine(node *paperdoc.Node) printedLine {
	var words []string
	line := printedLine{}
	for _, span := range node.Content {
		if span.Text != nil {
			words = append(words, strings.Fields(*span.Text)...)
		}
		if span.Style != nil && span.Style.SizeSP != nil && line.size == 0 {
			line.size = float64(*span.Style.SizeSP)
		}
	}
	line.text = strings.Join(words, " ")
	return line
}
