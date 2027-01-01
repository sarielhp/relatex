package front

import (
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Front-matter span spacing (frontspans.go, split from front.go): a space where the model
// glued two fields of a front line together with layout glue.

// SpacedFrontSpans spaces a front-matter line whose fields the model set with layout glue (a running
// head's "manuscript no. X©ESO 2026") has no space where LaTeX's fields part: a letter or number
// ending a span meets the next field's symbol or letter with nothing between. A space goes there.
func SpacedFrontSpans(spans []*paperdoc.Span) []*paperdoc.Span {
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
	if strtext.PtrText(prev.Script) == "super" || strtext.PtrText(cur.Script) == "super" {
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
	if strtext.IsSpace(last) || strtext.IsSpace(first) {
		return false
	}
	if strtext.LetterOrNumber(last) && strtext.LetterOrNumber(first) {
		return !styledInitial(prev, cur)
	}
	return strtext.LetterOrNumber(last) && first == '©' || last == '©' && strtext.LetterOrNumber(first)
}

// styledInitial: the first letter of a word, in a font of its own ("\emph{S}ubject", papers4/1095).
func styledInitial(prev, cur *paperdoc.Span) bool {
	if len([]rune(strtext.Strip(plainTextOf(prev)))) != 1 || prev.Style == nil || cur.Style == nil {
		return false
	}
	return !unicode.IsUpper([]rune(plainTextOf(cur))[0]) &&
		(strtext.PtrText(prev.Style.Shape) != strtext.PtrText(cur.Style.Shape) || strtext.PtrText(prev.Style.Series) != strtext.PtrText(cur.Style.Series))
}

func plainTextOf(span *paperdoc.Span) string {
	if span.Type == "text" || span.Type == "symbol" {
		return strtext.PtrText(span.Text)
	}
	return ""
}
