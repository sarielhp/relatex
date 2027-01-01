package code

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// ---- the places of an algorithm's lines (cases 20261225-algorithm-lines-indented and -outside-a-float) ----
//
// The model says where LaTeX set the words and the number of each line of an algorithm (paperdoc.ProgramLine). A line
// that is a paragraph of its own becomes a Typst block at that place: its number in a box as wide as LaTeX's column, the
// words behind it, and what does not fit in the line under the words. The blocks follow one another at the distance of
// lines. The nested blocks of an algorithm2e float (algonest.go) and the lines of one paragraph (AlgorithmText) keep
// their own ways.
//
// The upright rules algorithm2e draws along its blocks stand in the
// text at the line that opens a block, as tall as the block. They are no words: the model says which bars pass beside each
// line, and each line draws its piece, up to the line above it.

// PlacedLine reports a paragraph that is one line of an algorithm and is written at the place LaTeX gave it.
func PlacedLine(env core.Env, node *paperdoc.Node) bool {
	return len(node.ProgramLines) == 1 && !env.AlgorithmNesting && env.TableDepth == 0
}

// PlacedLineText is that line; anchors are the labels that stand before its words.
func PlacedLineText(ctx *core.Ctx, env core.Env, node *paperdoc.Node, anchors string) string {
	env.ColorText = true
	line := node.ProgramLines[0]
	start, number, words := line.IndentSP, "", withoutLeadingBlanks(withoutEdgeRules(node.Content))
	inline := func(spans []*paperdoc.Span) string {
		return strtext.Strip(ctx.Renderer().Inline(ctx, spans, node.ID, 0, env))
	}
	if line.NumberSP != nil && len(words) > 0 {
		if digits, rest, ok := cutLineNumber(words, line.NumberLength); ok {
			start, words = *line.NumberSP, rest
			// The blank at its end prints nothing, but parts the number from the first word where the text is copied or read.
			number = "#box(width: " + spPoints(line.IndentSP-start) + ")[" + inline(digits) + "~]"
		}
	}
	text := inline(words)
	if text == "" && number == "" {
		return ""
	}
	if anchors != "" {
		anchors += " "
	}
	if len(line.Bars) > 0 {
		return barredLine(line, start, anchors, number, strtext.ProtectStart(text))
	}
	return "#context block(above: par.leading, below: par.leading, inset: (left: " + spPoints(start) + "))[#set par(hanging-indent: " +
		spPoints(line.IndentSP-start) + ", first-line-indent: 0pt)\n#parbreak()" + anchors + number + strtext.ProtectStart(text) + "]"
}

// barStroke is the thickness of algorithm2e's bars, and barTick the length of the tick at their foot.
const (
	barStroke = "0.4pt"
	barTick   = "3.5pt"
)

// barredLine is a line with the bars of its blocks: one block in the other, each with its bar at its left edge. The words
// start behind the last bar, so the number, left of the bars, is reached by a step back.
func barredLine(line paperdoc.ProgramLine, start int64, anchors, number, text string) string {
	var before, after strings.Builder
	edge := line.Bars[0].AtSP
	before.WriteString("#context block(above: par.leading, below: par.leading, inset: (left: " + spPoints(edge) + "))[")
	for index, bar := range line.Bars {
		next := line.IndentSP
		if index+1 < len(line.Bars) {
			next = line.Bars[index+1].AtSP
		}
		room := spPoints(next - bar.AtSP)
		before.WriteString("#block(stroke: (left: " + barStroke + "), outset: (top: par.leading), inset: (left: " + room + "))[")
		if bar.Foot {
			before.WriteString("#place(bottom + left, dx: -" + room + ", line(length: " + barTick + ", stroke: " + barStroke + "))")
		}
		after.WriteString("]")
	}
	if number != "" {
		number = "#h(-" + spPoints(line.IndentSP-start) + ")" + number
	}
	return before.String() + "#set par(hanging-indent: 0pt, first-line-indent: 0pt)\n#parbreak()" + anchors + number + text + after.String() + "]"
}

// withoutEdgeRules is a line of an algorithm without the bars and ticks before and behind its words.
func withoutEdgeRules(line []*paperdoc.Span) []*paperdoc.Span {
	before, behind := paperdoc.EdgeRules(line)
	if len(before)+len(behind) == 0 {
		return line
	}
	return slices.DeleteFunc(slices.Clone(line), func(span *paperdoc.Span) bool {
		return slices.Contains(before, span) || slices.Contains(behind, span)
	})
}

// spPoints writes a length, no shorter than nothing, in points.
func spPoints(sp int64) string {
	text := strconv.FormatFloat(float64(max(sp, 0))/65536.0, 'f', 2, 64)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".") + "pt"
}

// withoutLeadingBlanks is the spans from the first word on, without the blanks before it.
func withoutLeadingBlanks(spans []*paperdoc.Span) []*paperdoc.Span {
	for index, span := range spans {
		if span.Type != "text" || span.Text == nil {
			return spans[index:]
		}
		if words := strings.TrimLeft(*span.Text, " "); words != "" {
			return append([]*paperdoc.Span{markup.WithText(span, words)}, spans[index+1:]...)
		}
	}
	return nil
}

// cutLineNumber parts the line's number, of length characters, from its words.
func cutLineNumber(spans []*paperdoc.Span, length int64) (number, words []*paperdoc.Span, ok bool) {
	first := spans[0]
	if first.Type != "text" || first.Text == nil || int64(utf8.RuneCountInString(*first.Text)) < length {
		return nil, spans, false
	}
	letters := []rune(*first.Text)
	words = append([]*paperdoc.Span{markup.WithText(first, string(letters[length:]))}, spans[1:]...)
	return []*paperdoc.Span{markup.WithText(first, string(letters[:length]))}, withoutLeadingBlanks(words), true
}
