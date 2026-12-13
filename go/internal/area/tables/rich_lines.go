package tables

import (
	"math"
	"slices"
	"strings"
)

// Rows of a box in a cell (tabbing's rows): the reading put a line break span before each later
// row (LineIndentSP in its origin holds the row's indent). A cell that wraps its lines
// (a p, m or b column) reads the rows as the words of its paragraph, as it always did: the
// breaks go and the text they split joins again. A cell that does not wrap keeps them, and
// each row keeps its indent as the em spaces it is wide (a \quad tab stop is one em).

// defaultFontSize is a 10 pt font's size in sp, the indent unit of a cell whose text carries no style.
const defaultFontSize = 655360

// emSpace is one em of indent.
const emSpace = " "

// rowLines is the cell's content with its row breaks read for the cell's kind.
func (e *rich) rowLines(cell any, content []*Span) []*Span {
	marked := slices.ContainsFunc(content, func(sp *Span) bool { return e.rowBreak(sp) })
	if !marked {
		return content
	}
	if slices.Contains([]string{"p", "m", "b"}, e.cell(cell).Kind) {
		return e.unbroken(content)
	}
	size := fontSize(content)
	result := make([]*Span, 0, len(content)+4)
	indent, broken := int64(0), false
	for _, sp := range content {
		if e.rowBreak(sp) {
			if len(result) > 0 {
				result = append(result, sp)
				indent, broken = e.origin(sp).LineIndentSP, true
			}
			continue
		}
		if broken {
			result = e.indented(result, sp, indent, size)
		} else {
			result = append(result, sp)
		}
		indent, broken = 0, false
	}
	return result
}

// rowBreak: the span is a row break of the reading.
func (e *rich) rowBreak(sp *Span) bool {
	return e.origin(sp).HasLineIndent && sp.LineBreak
}

// cloneWithOrigin clones sp and keeps its table origin on the clone: origins are keyed by span
// pointer, so a clone that loses its entry reads as no paragraph/caption start at all (a
// caption set after a row break inside a cell, papers3/0776).
func (e *rich) cloneWithOrigin(sp *Span) *Span {
	clone := sp.Clone()
	if orig, ok := e.origins[sp]; ok && orig != nil {
		copied := *orig
		e.origins[clone] = &copied
	}
	return clone
}

// indented appends span after the em spaces that make up its row's indent.
func (e *rich) indented(result []*Span, sp *Span, indent int64, size float64) []*Span {
	count := int(math.Round(float64(indent) / size))
	if sp.Type == "text" {
		sp = e.cloneWithOrigin(sp)
		sp.Text = strings.TrimLeft(sp.Text, " ")
		sp.HasText = true
	}
	if count > 0 {
		result = append(result, &Span{Type: "text", Text: strings.Repeat(emSpace, count), HasText: true})
	}
	return append(result, sp)
}

// fontSize is the size of the first styled text of a cell, in sp.
func fontSize(content []*Span) float64 {
	for _, sp := range content {
		if sp.StyleSizeSP > 0 {
			return sp.StyleSizeSP
		}
	}
	return defaultFontSize
}

// unbroken is the content of a wrapping cell without its row breaks: the text a break split
// joins again, as the reading joins the glyph runs of one line.
func (e *rich) unbroken(content []*Span) []*Span {
	result := []*Span{}
	split := false
	for _, sp := range content {
		if e.rowBreak(sp) {
			split = true
			continue
		}
		if last := len(result) - 1; split && last >= 0 && joinable(result[last], sp) {
			joined := e.cloneWithOrigin(result[last])
			joined.Text += sp.Text
			joined.HasText = true
			result[last] = joined
		} else {
			result = append(result, sp)
		}
		split = false
	}
	return result
}

func joinable(left, right *Span) bool {
	return sameSpanExceptText(left, right)
}
