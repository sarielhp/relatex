package paperdoc

// maxLineFrameSP is the greatest height of a frame around words of a line, 24 pt.
const maxLineFrameSP = 24 << 16

// WordFrame is a frame around some words of a line, an \fbox: the four rules around them among a paragraph's spans, the upper one, the left one,
// the words, the right one and the lower one.
type WordFrame struct {
	Top, Left, Right, Bottom int
}

// WordFrameAt is the frame around words that begins at a span. A frame around nothing, or with other rules in it, is none.
func WordFrameAt(content []*Span, top int) (WordFrame, bool) {
	left := nextMark(content, top+1)
	if left >= len(content) || !overRule(content[top]) || !sideRule(content[left]) {
		return WordFrame{}, false
	}
	words := nextMark(content, left+1)
	right := words
	for right < len(content) && content[right].Type != "rule" && !content[right].LineBreak {
		right++
	}
	bottom := nextMark(content, right+1)
	if right == words || bottom >= len(content) || !sameRules(content[left], content[right]) || !sameRules(content[top], content[bottom]) {
		return WordFrame{}, false
	}
	return WordFrame{top, left, right, bottom}, true
}

// LateWordFrame is whether the four rules that begin at a span stand together: they frame the words before them.
func LateWordFrame(content []*Span, top int) (WordFrame, bool) {
	left := nextMark(content, top+1)
	right := nextMark(content, left+1)
	bottom := nextMark(content, right+1)
	if bottom >= len(content) || !overRule(content[top]) || !sideRule(content[left]) || !sameRules(content[left], content[right]) ||
		!sameRules(content[top], content[bottom]) {
		return WordFrame{}, false
	}
	return WordFrame{top, left, right, bottom}, true
}

// nextMark is the next span that is not blank; a break of the line is a mark.
func nextMark(content []*Span, at int) int {
	for at < len(content) && content[at].Type == "text" && !content[at].LineBreak && BlankSpan(content[at]) {
		at++
	}
	return at
}

// overRule is a rule across the line, as a frame has above and below its words.
func overRule(span *Span) bool {
	width, tall, ok := ruleSize(span)
	return ok && tall*4 < width
}

func sideRule(span *Span) bool {
	width, tall, ok := ruleSize(span)
	return ok && width > 0 && width*4 < tall && tall <= maxLineFrameSP
}

func sameRules(one, other *Span) bool {
	width, tall, ok := ruleSize(one)
	otherWidth, otherTall, also := ruleSize(other)
	return ok && also && width == otherWidth && tall == otherTall
}
