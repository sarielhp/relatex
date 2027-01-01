package papersource

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// xcolor draws the frame of an \fbox after its words, so that TeX's records have its four rules together behind them and do not tell which
// words they are. The print does: the frame stands around them. The two rules that open it go before the first of the words.

// letterSpot is a letter of a paragraph's text on its page: where its ink begins and ends, and its baseline.
type letterSpot struct {
	page              int
	left, right, base float64
	count             int
}

// frameWords puts the frames around words of a line around them.
func (s *Source) frameWords(document *paperdoc.Document) error {
	framed := map[string]bool{}
	for id, node := range document.Nodes {
		if node != nil && node.Type == "paragraph" && len(lateFrames(node.Content)) > 0 {
			framed[id] = true
		}
	}
	if len(framed) == 0 {
		return nil
	}
	formulas := map[string]letterSpot{}
	spots, err := s.letterSpots(document, framed, formulas)
	if err != nil {
		return err
	}
	pages := []int{}
	for id := range framed {
		for _, letter := range spots[id] {
			pages = append(pages, letter.page)
		}
		if formula, alone := formulas[formulaAlone(document.Nodes[id])]; alone {
			pages = append(pages, formula.page)
		}
	}
	slices.Sort(pages)
	printed := parseTraceHorizontalRules(s.tracePages(slices.Compact(pages)))
	for id := range framed {
		node := document.Nodes[id]
		surroundWords(node, spots[id], printed)
		if formula, alone := formulas[formulaAlone(node)]; alone {
			surroundFormula(node, formula, printed)
		}
	}
	return nil
}

// formulaAlone is the formula that is all there is before the rules of a paragraph's first late frame, "" when there is more or none.
func formulaAlone(node *paperdoc.Node) string {
	frames := lateFrames(node.Content)
	if len(frames) == 0 {
		return ""
	}
	formula := ""
	for _, span := range node.Content[:frames[len(frames)-1].Top] {
		switch {
		case paperdoc.BlankSpan(span):
		case span.Type != "math" || span.Node == nil || formula != "":
			return ""
		default:
			formula = *span.Node
		}
	}
	return formula
}

// surroundFormula puts the opening rules of the first late frame before the formula that stands alone in front of it, when the print has the
// formula in it: in `$x=$ \fbox{\hspace{2cm}}` it does not.
func surroundFormula(node *paperdoc.Node, formula letterSpot, printed map[int][]pdfHorizRule) {
	frames := lateFrames(node.Content)
	frame := frames[len(frames)-1]
	width, height := frameSize(node.Content, frame)
	if slices.ContainsFunc(printed[formula.page], func(over pdfHorizRule) bool {
		return math.Abs(over.right-over.left-width) <= framePlace && over.holds(formula, height, formula.page)
	}) {
		openBefore(node, frame, 0)
	}
}

func frameSize(content []*paperdoc.Span, frame paperdoc.WordFrame) (width, height float64) {
	return bigPoints(*content[frame.Top].WidthSP), bigPoints(*content[frame.Left].HeightSP + *content[frame.Left].DepthSP)
}

// lateFrames are the frames whose rules stand behind their words, the last first.
func lateFrames(content []*paperdoc.Span) []paperdoc.WordFrame {
	var frames []paperdoc.WordFrame
	for at := len(content) - 1; at > 0; at-- {
		if frame, ok := paperdoc.LateWordFrame(content, at); ok {
			frames = append(frames, frame)
		}
	}
	return frames
}

// letterSpots are the places of the letters of the wanted blocks outside formulas, in the order TeX recorded them. The place of every formula,
// from its first letter to its last on one page and the baseline of its first, goes into formulas.
func (s *Source) letterSpots(document *paperdoc.Document, wanted map[string]bool, formulas map[string]letterSpot) (map[string][]letterSpot, error) {
	index := s.documentOwners(document)
	spots := map[string][]letterSpot{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		g := page.Glyphs
		if !wholeGlyphs(page) || len(g.Formula) != len(g.Text) {
			return true, nil
		}
		x, y := int64(0), int64(0)
		for at := range g.Text {
			x, y = x+g.DX[at], y+g.DY[at]
			if g.Formula[at] != 0 {
				if id := index.formulaNodes[g.Formula[at]]; id != "" {
					addFormulaLetter(formulas, id, page.Page, glyphBox(page, at, x, y), y)
				}
				continue
			}
			if id := index.owner(page.Page, 0, g.Owner[at], g.Slot[at], g.Text[at]); wanted[id] {
				box := glyphBox(page, at, x, y)
				spots[id] = append(spots[id], letterSpot{page.Page, box[0], box[2], bigPoints(y), printedLetters(g.Text[at])})
			}
		}
		return true, nil
	})
	return spots, err
}

// addFormulaLetter widens the place of a formula by the box of a letter on its first page; the first letter gives the page and the baseline.
func addFormulaLetter(formulas map[string]letterSpot, id string, page int, box [4]float64, y int64) {
	spot, seen := formulas[id]
	if !seen {
		spot = letterSpot{page, box[0], box[2], bigPoints(y), 0}
	}
	if spot.page == page {
		spot.left, spot.right = min(spot.left, box[0]), max(spot.right, box[2])
		formulas[id] = spot
	}
}

// surroundWords puts the opening rules of the paragraph's late frames before the words that the print has in them.
func surroundWords(node *paperdoc.Node, letters []letterSpot, printed map[int][]pdfHorizRule) {
	total := 0
	for _, letter := range letters {
		total += letter.count
	}
	of := 0
	for _, span := range node.Content {
		of += lettersOfSpan(span)
	}
	if of != total {
		return // the two count differently: no place of one is known in the other
	}
	for _, frame := range lateFrames(node.Content) {
		before := 0
		for _, span := range node.Content[:frame.Top] {
			before += lettersOfSpan(span)
		}
		if words, found := framedLetters(node.Content, frame, letters, before, printed); found {
			openBefore(node, frame, words)
		}
	}
}

// framedLetters is how many of the letters up to the rules of a frame stand in it, 0 for a formula alone.
func framedLetters(content []*paperdoc.Span, frame paperdoc.WordFrame, letters []letterSpot, before int, printed map[int][]pdfHorizRule) (int, bool) {
	last := 0
	for count := 0; last < len(letters) && count < before; last++ {
		count += letters[last].count
	}
	if last == 0 {
		return 0, false
	}
	width, height := frameSize(content, frame)
	end := letters[last-1]
	formula := lastMath(content[:frame.Top])
	for _, over := range printed[end.page] {
		if math.Abs(over.right-over.left-width) > framePlace || end.base < over.top || end.base > over.top+height+framePlace {
			continue
		}
		words, at := 0, last
		for ; at > 0 && over.holds(letters[at-1], height, end.page); at-- {
			words += letters[at-1].count
		}
		if words > 0 || formula && end.right <= over.left+framePlace && nextStands(letters, last, over, height) {
			return words, true
		}
	}
	return 0, false
}

// nextStands is whether the letter behind a framed formula, if it is on the same line, stands behind the frame.
func nextStands(letters []letterSpot, next int, over pdfHorizRule, height float64) bool {
	if next >= len(letters) || letters[next].page != letters[next-1].page || letters[next].base > over.top+height+framePlace {
		return true
	}
	return letters[next].left >= over.right-framePlace
}

func (r pdfHorizRule) holds(letter letterSpot, height float64, page int) bool {
	return letter.page == page && letter.base > r.top && letter.base < r.top+height+framePlace &&
		letter.left >= r.left-framePlace && letter.right <= r.right+framePlace
}

// lastMath is whether a formula is the last thing before the rules.
func lastMath(content []*paperdoc.Span) bool {
	for _, span := range slices.Backward(content) {
		if !paperdoc.BlankSpan(span) {
			return span.Type == "math"
		}
	}
	return false
}

// openBefore moves the two rules that open a frame before the last letters in front of its rules, or before the formula there.
func openBefore(node *paperdoc.Node, frame paperdoc.WordFrame, words int) {
	content, at := node.Content, frame.Top-1
	found := lettersOfSpan(content[at])
	for at > 0 && found < words || words == 0 && content[at].Type != "math" {
		at--
		found += lettersOfSpan(content[at])
	}
	if found == words {
		moveRules(node, frame, at, content[at:frame.Top])
		return
	}
	if !splittableTextSpan(content[at]) {
		return
	}
	outer, inner := cutLetters(*content[at].Text, found-words)
	framed := slices.Concat([]*paperdoc.Span{copyTextSpan(content[at], inner)}, content[at+1:frame.Top])
	content[at] = copyTextSpan(content[at], outer)
	moveRules(node, frame, at+1, framed)
}

// cutLetters cuts a text before the first letter behind so many.
func cutLetters(text string, letters int) (string, string) {
	count := 0
	for at, char := range text {
		if own := printedLetters(string(char)); own > 0 {
			if count >= letters {
				return text[:at], text[at:]
			}
			count += own
		}
	}
	return text, ""
}

func moveRules(node *paperdoc.Node, frame paperdoc.WordFrame, at int, words []*paperdoc.Span) {
	if node.Semantics != nil && node.Semantics.TitleSpans != nil && *node.Semantics.TitleSpans >= int64(at) {
		return // in a title, whose spans are counted
	}
	node.Content = slices.Concat(node.Content[:at], node.Content[frame.Top:frame.Left+1], words, node.Content[frame.Left+1:])
}
