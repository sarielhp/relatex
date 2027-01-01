package papersource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// numbersApart puts the space between the number of an entry of a contents list and its title where the class leaves the number too little
// room, so that the two touch in print: "23.10Exercises". The heading the entry repeats tells where its number ends.
func numbersApart(doc *paperdoc.Document, entries map[string]bool) {
	titles := map[string][]string{}
	for _, node := range doc.Nodes {
		if node == nil || node.Semantics == nil || !node.Semantics.KindIs("heading") || node.Semantics.HeadingParts == nil {
			continue
		}
		if number := node.Semantics.HeadingParts.Number; number != "" {
			titles[number] = append(titles[number], compactNorm(spansText(node.Content)))
		}
	}
	for id := range entries {
		node := doc.Nodes[id]
		text := strings.TrimLeft(spansText(node.Content), " ")
		for number, headings := range titles {
			if title, found := strings.CutPrefix(text, number); found && repeatsHeading(title, headings) {
				spaceBehind(node.Content, number)
				break
			}
		}
	}
}

// repeatsHeading says whether what stands behind the number is the title of one of its headings and a page number, and touches the number.
func repeatsHeading(title string, headings []string) bool {
	if title == "" || strings.HasPrefix(title, " ") || strings.HasPrefix(title, ".") {
		return false
	}
	words := strings.TrimRight(compactNorm(contentsTail.ReplaceAllString(title, "")), ".·…")
	for _, heading := range headings {
		if words != "" && strings.HasSuffix(heading, words) {
			return true
		}
	}
	return false
}

func spansText(spans []*paperdoc.Span) string {
	var words strings.Builder
	for _, span := range spans {
		if span != nil && span.Text != nil {
			words.WriteString(*span.Text)
		}
	}
	return words.String()
}

// spaceBehind puts a space behind the number that the spans open with.
func spaceBehind(spans []*paperdoc.Span, number string) {
	left := len(number)
	for _, span := range spans {
		if span == nil || span.Text == nil {
			continue
		}
		text := *span.Text
		if left == len(number) {
			text = strings.TrimLeft(text, " ")
		}
		if len(text) >= left {
			at := len(*span.Text) - len(text) + left
			span.Text = new((*span.Text)[:at] + " " + (*span.Text)[at:])
			return
		}
		left -= len(text)
	}
}
