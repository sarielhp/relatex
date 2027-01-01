package papersource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// trimLineStarts removes the space a paragraph or a line in it begins with: what TeX leaves there is the empty label of a list, as before a
// title in a center environment, or the end of a line of the source. TeX prints none, and a page that keeps spaces would show it.
// The lines of a listing keep theirs, which is their indent. It returns the places of the index as they were before (followSpans).
func trimLineStarts(document *paperdoc.Document) []indexPlace {
	places, code := indexPlaces(document), listingLines(document)
	for id, node := range document.Nodes {
		if node.Type == "paragraph" && !code[id] {
			trimSpans(node.Content)
			node.Content = spacedWords(node.Content)
		}
	}
	return places
}

// listingLines are the paragraphs of the document's listings.
func listingLines(document *paperdoc.Document) map[string]bool {
	lines := map[string]bool{}
	for _, node := range document.Nodes {
		if node.Type == "code" {
			for _, line := range node.Children {
				lines[line] = true
			}
		}
	}
	return lines
}

func trimSpans(content []*paperdoc.Span) {
	starts := true
	for _, span := range content {
		switch {
		case span.LineBreak:
			starts = true
		case span.Grid != nil:
			for _, cell := range span.Grid.Cells {
				trimSpans(cell.Content)
			}
			starts = false
		case !starts:
		case span.Type == "text" && span.Text != nil:
			text := strings.TrimLeft(*span.Text, " ")
			span.Text = &text
			starts = text == "" || (span.Style == nil && strings.Trim(text, "\u2003") == "")
		default:
			starts = false
		}
	}
}
