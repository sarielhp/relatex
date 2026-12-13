package typstsource

import "github.com/sarielhp/relatex/internal/paperdoc"

// Front-matter span spacing (frontspans.go, split from front.go): a space where the model
// glued two fields of a front line together with layout glue.

// spacedFrontSpans: a front-matter line whose fields the model set with layout glue (a running
// head's "manuscript no. X©ESO 2026") has no space where LaTeX's fields part: a letter or number
// ending a span meets the next field's symbol or letter with nothing between. A space goes there.
func spacedFrontSpans(spans []*paperdoc.Span) []*paperdoc.Span {
	out := []*paperdoc.Span{}
	for index, span := range spans {
		if index > 0 && gluedField(spans[index-1], span) {
			space := " "
			out = append(out, &paperdoc.Span{Type: "text", Text: &space})
		}
		out = append(out, span)
	}
	return out
}

func gluedField(prev, cur *paperdoc.Span) bool {
	if ptrText(prev.Script) == "super" || ptrText(cur.Script) == "super" {
		return false
	}
	if prev.Type != "text" && prev.Type != "symbol" {
		return false
	}
	if cur.Type != "symbol" && cur.Type != "text" {
		return false
	}
	before := []rune(plainTextOf(prev))
	after := []rune(plainTextOf(cur))
	if len(before) == 0 || len(after) == 0 {
		return false
	}
	last, first := before[len(before)-1], after[0]
	if isSpace(last) || isSpace(first) {
		return false
	}
	return letterOrNumber(last) && (letterOrNumber(first) || first == '©') ||
		last == '©' && letterOrNumber(first)
}

func plainTextOf(span *paperdoc.Span) string {
	if span.Type == "text" || span.Type == "symbol" {
		return ptrText(span.Text)
	}
	return ""
}
