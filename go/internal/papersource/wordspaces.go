package papersource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// spacedWords gives the space before a typewriter word the font of the words before it, as TeX set it. The record has a space with the
// word behind it, and a typewriter space is twice as wide.
func spacedWords(content []*paperdoc.Span) []*paperdoc.Span {
	kept := make([]*paperdoc.Span, 0, len(content))
	var words *paperdoc.Style // the font of the last words that are not in typewriter
	coded := false            // whether a typewriter word stands before the present one
	for _, span := range content {
		if span.Grid != nil {
			for _, cell := range span.Grid.Cells {
				cell.Content = spacedWords(cell.Content)
			}
		}
		typed := typewriter(span)
		if typed && !coded && words != nil && singleSpace(*span.Text) {
			text := (*span.Text)[1:]
			span.Text = &text
			kept = withSpace(kept, words)
		}
		if span.Type == "text" && !typed && span.Style != nil {
			words = span.Style
		}
		coded = typed
		kept = append(kept, span)
	}
	return kept
}

// withSpace adds a space in the font of the last words: to them when nothing stands behind them, else as a text of its own.
func withSpace(content []*paperdoc.Span, words *paperdoc.Style) []*paperdoc.Span {
	last := content[len(content)-1]
	if last.Type == "text" && last.Text != nil && last.Style == words && last.Decoration == nil && last.Script == nil && !last.LineBreak {
		text := *last.Text + " "
		last.Text = &text
		return content
	}
	space := " "
	return append(content, &paperdoc.Span{Type: "text", Text: &space, Style: words})
}

func typewriter(span *paperdoc.Span) bool {
	return span.Type == "text" && span.Text != nil && span.Style != nil && span.Style.Generic != nil && *span.Style.Generic == "monospace"
}

func singleSpace(text string) bool {
	return len(text) > 1 && strings.HasPrefix(text, " ") && !strings.HasPrefix(text, "  ")
}
