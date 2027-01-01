package papersource

import (
	"slices"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// labelsUnderPictures sets the line breaks of a centred paragraph that opens with pictures and goes on with words printed below them: the
// labels (a) and (b) in small pages of their own, in one row under the row of their pictures (papers5/1553). It reports whether it is one.
// Words beside the last picture would begin further from the edge of the column than the picture is wide.
func labelsUnderPictures(node *paperdoc.Node, texts []*wordsOfLine, lines, columns []reading.Extent) bool {
	at := firstWords(node)
	if at < 1 || len(lines) == 0 || len(texts) != len(lines) {
		return false
	}
	pictures := slices.DeleteFunc(slices.Clone(node.Content[:at]), blankSpan)
	column := reading.Tightest(lines, columns)
	if len(pictures) == 0 || slices.ContainsFunc(pictures, unsized) || lines[0].Left-column.Left >= bigPoints(*pictures[len(pictures)-1].WidthSP) {
		return false
	}
	// What stands beside the words before it is no line of its own.
	var beside []int
	letters := 0
	for index, line := range texts[:len(texts)-1] {
		letters += utf8.RuneCountInString(line.text.String())
		if lines[index+1].Left >= lines[index].Right {
			beside = append(beside, letters)
		}
	}
	joinBeside(node, beside)
	printed, places := forcedBreaks(lines, texts, column.Right-column.Left)
	breakAt(node, printed, slices.DeleteFunc(places, func(place int) bool { return slices.Contains(beside, place) }))
	at = firstWords(node)
	head, end := node.Content[:at], []*paperdoc.Span{lineEndSpan()}
	for blankSpan(head[len(head)-1]) {
		head = head[:len(head)-1]
	}
	node.Content = slices.Concat(head, end, []*paperdoc.Span{withoutLeadingSpace(end, node.Content[at])}, node.Content[at+1:])
	return true
}

// firstWords is the place of the first span that is neither a picture nor a space, -1 without one.
func firstWords(node *paperdoc.Node) int {
	return slices.IndexFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type != "image" && !blankSpan(span) })
}

// joinBeside makes the line breaks at the places, counted in letters, spaces: small pages beside each other are paragraphs of their own.
func joinBeside(node *paperdoc.Node, places []int) {
	letters := 0
	for index, span := range node.Content {
		if span.LineBreak && slices.Contains(places, letters) {
			joined := *span
			joined.LineBreak = false
			node.Content[index] = &joined
		}
		letters += utf8.RuneCountInString(spanLetters(span))
	}
}
