package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// flushRightCSS floats the tail after an \hfill gap to the right edge of the column on the same
// line when it fits, else on the next line at the right, while keeping reading order and a single
// ASCII space on copy (white-space: normal with an inline-block ::after prevents trailing-space
// collapse before the float while browser_inventory still reads the exact textContent).
const flushRightCSS = `p[data-flush-right] { display: flow-root; }
[data-fill-gap] { white-space: normal; }
[data-fill-gap]::after { content: ""; display: inline-block; }
[data-join="flush-right"] { float: right; margin-inline-start: 1rem; white-space: normal; text-align: right; max-width: 100%; }
[data-join="flush-right"] [data-name="qed_open_square"], [data-join="flush-right"] [data-name="qed"] { float: none; margin-left: 0; }
p[data-flush-right] [data-line-break] br { clear: right; }
`

const flushGapText = "  "

type flushRightMarks struct {
	gaps   map[int]bool
	opens  map[int]bool
	closes map[int]bool
}

func findFlushRight(content []*paperdoc.Span, disabled bool) flushRightMarks {
	marks := flushRightMarks{}
	if disabled || len(content) < 3 {
		return marks
	}
	start := 0
	for index := 0; index <= len(content); index++ {
		if index < len(content) && !content[index].LineBreak {
			continue
		}
		if gap := lineFillGap(content, start, index); gap >= 0 {
			if marks.gaps == nil {
				marks.gaps, marks.opens, marks.closes = map[int]bool{}, map[int]bool{}, map[int]bool{}
			}
			marks.gaps[gap] = true
			marks.opens[gap+1] = true
			marks.closes[index] = true
		}
		start = index + 1
	}
	return marks
}

func lineFillGap(content []*paperdoc.Span, start, end int) int {
	for index := end - 1; index > start; index-- {
		if !isFillGapSpan(content[index]) {
			continue
		}
		if hasVisibleSpan(content, start, index) && hasVisibleSpan(content, index+1, end) {
			return index
		}
	}
	return -1
}

func isFillGapSpan(span *paperdoc.Span) bool {
	return joinSafe(span) && span.Style == nil && span.Color == nil && span.Lang == nil &&
		span.Text != nil && *span.Text == flushGapText
}

func hasVisibleSpan(content []*paperdoc.Span, start, end int) bool {
	for index := start; index < end; index++ {
		if content[index] != nil && !paperdoc.BlankSpan(content[index]) {
			return true
		}
	}
	return false
}

func markFillGapHTML(html string) string {
	return strings.Replace(html, "data-kind=", "data-fill-gap data-kind=", 1)
}
