package notes

import (
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/fold"
)

// splitPrintedLabels moves a mark a class prints inside the note body (rather than as a note_number
// span) into the note's label, from the collector's printed-0.1 record.
func (n *Notes) splitPrintedLabels() {
	n.views.Each(func(_ int64, v *view) { n.splitPrintedLabel(v) })
}

// splitPrintedLabel splits one note's opening text; a label already set and a body not opening with
// exactly the printed mark are left alone. A mark the class sets as a formula ($^{1}$) is split when
// the formula's text is exactly the mark (splitMathLabel).
func (n *Notes) splitPrintedLabel(v *view) {
	if len(v.labels) != 0 || len(v.blocks) == 0 || v.body.Printed == nil || v.body.Printed.Text == "" {
		return
	}
	n.unwrapBracketedMark(v)
	printed := *v.body.Printed
	mark := []rune(fold.Asterisk(printed.Text))
	block := v.blocks[0]
	content := block.Content
	if len(content) > 0 && content[0].Type == "math" {
		n.splitMathLabel(v, block, content, printed.Text)
		return
	}
	spans := []*Span{}
	texts := []string{}
	for _, span := range content {
		if span.Type != "text" {
			break
		}
		spans = append(spans, span)
		texts = append(texts, span.Text)
	}
	if len(spans) == 0 {
		return
	}
	joined := strings.Join(texts, "")
	runes := []rune(joined)
	lead := len(runes) - len([]rune(lstripSpace(joined)))
	if len(runes)-lead < len(mark) || fold.Asterisk(string(runes[lead:lead+len(mark)])) != fold.Asterisk(printed.Text) {
		return
	}
	end := lead + len(mark)
	// A number or a word that only starts with the mark keeps its text ("10", mark "1"; "and", mark
	// "a"); a letter mark set in a span of its own (superscript "a" before "See") is still the label.
	if end < len(runes) {
		sameSpan := spanAt(texts, end-1) == spanAt(texts, end)
		if continuesWord(mark[len(mark)-1], runes[end], sameSpan) {
			return
		}
	}
	styleSpan := spans[spanAt(texts, lead)]
	v.labels = append(v.labels, Label{
		Block: block.ID, Text: string(runes[lead:end]),
		Style: styleSpan.Style, HasStyle: styleSpan.HasStyle,
	})
	remaining := []*Span{}
	position := 0
	for index, span := range spans {
		length := len([]rune(texts[index]))
		if position+length > end {
			if position < end {
				span.Text = string([]rune(texts[index])[end-position:])
			}
			remaining = append(remaining, span)
		}
		position += length
	}
	remaining = append(remaining, content[len(spans):]...)
	block.Content = remaining
}

// unwrapBracketedMark reads a body mark recorded as "[M]" as M when every call of the note printed M
// and the body itself opens with M: revtex4 sets an author's note in the bibliography, where the
// collector's probe of \@makefnmark prints brackets the page does not have (papers6/0637).
func (n *Notes) unwrapBracketedMark(v *view) {
	inner, opened := strings.CutPrefix(v.body.Printed.Text, "[")
	inner, closed := strings.CutSuffix(inner, "]")
	if !opened || !closed || inner == "" || len(v.body.Marks) == 0 {
		return
	}
	for _, id := range v.body.Marks {
		mark, ok := n.marks.Get(id)
		if !ok || mark.Printed == nil || fold.Asterisk(mark.Printed.Text) != fold.Asterisk(inner) {
			return
		}
	}
	content := v.blocks[0].Content
	if len(content) == 0 || !strings.HasPrefix(fold.Asterisk(lstripSpace(n.spanText(content[0]))), fold.Asterisk(inner)) {
		return
	}
	printed := *v.body.Printed
	printed.Text = inner
	v.body.Printed = &printed
}

// splitMathLabel moves a formula opening the body into the note's label when the formula's text
// (its MathML characters, spaces removed) is exactly the printed mark.
func (n *Notes) splitMathLabel(v *view, block *Block, content []*Span, mark string) {
	span := content[0]
	text := n.spanText(span)
	if text == "" || fold.Asterisk(text) != fold.Asterisk(mark) {
		return
	}
	v.labels = append(v.labels, Label{
		Block: block.ID, Text: text,
		Occurrence: span.Occurrence, HasOccurrence: span.HasOccurrence,
	})
	block.Content = content[1:]
}

// continuesWord reports whether the mark's last rune and the next one belong to one number or word:
// two digits, or two letters in the same span.
func continuesWord(last, next rune, sameSpan bool) bool {
	if unicode.IsDigit(last) && unicode.IsDigit(next) {
		return true
	}
	return sameSpan && unicode.IsLetter(last) && unicode.IsLetter(next)
}

// spanAt is the index of the text holding rune offset (the last text when offset is past the end).
func spanAt(texts []string, offset int) int {
	position := 0
	for index, text := range texts {
		position += len([]rune(text))
		if position > offset {
			return index
		}
	}
	return len(texts) - 1
}
