package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// tabCSS places the parts of a tabbing row at their tab stops while keeping the tab character as a normal space
// for wrapping, copy-paste and screen readers. When the text before a tab stop is wider than the stop, the
// inline-block expands to fit it and the next part starts one space after it.
const tabCSS = `span[data-join="tab"] { display: inline-block; max-width: 100%; white-space: pre-wrap; vertical-align: baseline; }
span[data-tab-gap] { white-space: normal; }
`

const tabStepEm = 2.0

// plainOnly reports an unstyled, non-break text span containing only characters from cutset.
func plainOnly(span *paperdoc.Span, cutset string) bool {
	return span != nil && span.Type == "text" && span.Style == nil && !span.LineBreak &&
		span.Text != nil && len(*span.Text) > 0 && strings.Trim(*span.Text, cutset) == ""
}

func isTabGap(span *paperdoc.Span) bool        { return plainOnly(span, "\t") }
func hasTabGaps(content []*paperdoc.Span) bool { return slices.ContainsFunc(content, isTabGap) }

// tabRuns records where each tabbing cell opens and closes in a paragraph's span slice.
type tabRuns struct {
	openAt  map[int]int
	closeAt map[int]bool
}

func findTabRuns(content []*paperdoc.Span) tabRuns {
	var runs tabRuns
	start := 0
	for index, span := range content {
		if span != nil && span.LineBreak {
			start = index + 1
			continue
		}
		if !isTabGap(span) {
			continue
		}
		for start < index && plainOnly(content[start], "\u2003") {
			start++
		}
		if start < index {
			if runs.openAt == nil {
				runs.openAt, runs.closeAt = map[int]int{}, map[int]bool{}
			}
			runs.openAt[start], runs.closeAt[index] = len(*span.Text), true
		}
		start = index + 1
	}
	return runs
}

func (r tabRuns) open(index int) string {
	steps := r.openAt[index]
	if steps <= 0 {
		return ""
	}
	return `<span data-join="tab" style="min-width:` + emText(max(tabStepEm*float64(steps)-blankEm, 0)) + `">`
}

func (r tabRuns) markGap(index int, html string) string {
	if !r.closeAt[index] {
		return html
	}
	return "</span>" + strings.Replace(html, "data-kind=", "data-tab-gap data-kind=", 1)
}
