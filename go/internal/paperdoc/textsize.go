package paperdoc

// TextSize is the size in sp of a span of words, 0 for any other span: a script or a note mark is smaller than its text.
func TextSize(span *Span) int64 {
	if span == nil || span.Type != "text" || span.LineBreak || span.Script != nil || span.Style == nil || span.Style.SizeSP == nil {
		return 0
	}
	return *span.Style.SizeSP
}

// TextSizesBeside gives the sizes of the nearest words before and after content[index], 0 where there are none. A space has no letters: the
// one that ends "4.005\," has the font of the subscript before it (papers/0069). It counts only where no words stand beside the formula.
func TextSizesBeside(content []*Span, index int) (before, after int64) {
	first, last := index, index
	for first > 0 && !FillGap(content[first-1]) {
		first--
	}
	for last < len(content)-1 && !FillGap(content[last+1]) {
		last++
	}
	before, after = sizesBeside(content[first:last+1], index-first, false)
	for _, spaces := range []bool{false, true} {
		if before == 0 && after == 0 {
			before, after = sizesBeside(content, index, spaces)
		}
	}
	return before, after
}

// FillGap is whether a piece is the room TeX filled between two parts of a line, the title of a contents entry and its page number: what stands
// at the other edge of the line is not beside.
func FillGap(span *Span) bool {
	return span != nil && span.Type == "text" && span.Style == nil && span.Text != nil && *span.Text == "  "
}

func sizesBeside(content []*Span, index int, spaces bool) (before, after int64) {
	size := func(at int) int64 {
		if !spaces && BlankSpan(content[at]) {
			return 0
		}
		return TextSize(content[at])
	}
	for at := index - 1; at >= 0 && before == 0; at-- {
		before = size(at)
	}
	for at := index + 1; at < len(content) && after == 0; at++ {
		after = size(at)
	}
	return before, after
}

// validateTextSize: only a formula has a printed size, a positive one.
func validateTextSize(node *Node) {
	if node != nil && node.TextSizeSP != nil && (node.Type != "math" || *node.TextSizeSP <= 0) {
		fail("Invalid printed size of a formula")
	}
}
