package html

import (
	"cmp"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// textBefore is the text printed directly before the span at index, which tells a raised mark from a power (mathexport.NameRaisedMark); ok is false when
// a formula or a picture stands there, and the text is a space when something else does.
func textBefore(content []*paperdoc.Span, index int) (text string, ok bool) {
	for index--; index >= 0; index-- {
		span := content[index]
		if span == nil || span.Type != "text" || span.Text == nil {
			if text == "" && span != nil && (span.Type == "math" || span.Type == "image") {
				return "", false
			}
			text = cmp.Or(text, " ")
			break
		}
		if text = *span.Text + text; len(text) > 60 {
			break
		}
	}
	return text, true
}
