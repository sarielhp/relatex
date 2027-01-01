package assets

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/affine"
)

// The page's content as LuaTeX writes it, with some of its text and rules overwritten by spaces: the stream keeps its
// length, so the file around it stays as it is.

// contentToken is one token of a content stream: a literal or hexadecimal string, a name, a bracket, or a word.
var contentToken = regexp.MustCompile(`%[^\r\n]*|\((?:\\[\s\S]|[^\\()])*\)|<<|>>|<[0-9A-Fa-f\s]*>|\[|\]|/[^\s()<>\[\]{}/%]*|[^\s()<>\[\]{}/%]+`)

// originTolerance is how far, in bp, a glyph's origin in the PDF may lie from the glyph map's.
const originTolerance = 0.06

// pageContent is the content stream of the one page of a file in qpdf's QDF form, a part of data.
func pageContent(data []byte) ([]byte, bool) {
	at := bytes.Index(data, []byte("\n%% Contents for page 1\n"))
	if at < 0 {
		return nil, false
	}
	start := bytes.Index(data[at:], []byte("\nstream\n"))
	if start < 0 {
		return nil, false
	}
	begin := at + start + len("\nstream\n")
	end := bytes.Index(data[begin:], []byte("\nendstream"))
	if end < 0 {
		return nil, false
	}
	return data[begin : begin+end], true
}

// contentPart is a stretch of the content's bytes.
type contentPart struct{ start, end int }

// contentRule is a rule LuaTeX painted: its operators' bytes and its box (left, top, right, bottom in bp).
type contentRule struct {
	part contentPart
	box  [4]float64
}

// contentWalk follows the content's graphics and text state as far as the origins of text and rules need it.
type contentWalk struct {
	data     []byte
	glyphs   []PageGlyph
	cuts     [][4]int64
	height   float64
	last     int // the last glyph that is no neighbour
	ctm      affine.Matrix
	stack    []affine.Matrix
	line     affine.Matrix // the text line matrix
	placed   bool          // the next string starts at the line matrix' origin
	operands []contentPart
	recent   [4]string    // the last operators, the newest last
	rule     *contentRule // the last thing painted, when it is a rule
	box      *contentRule // the rectangle just built
	passed   bool         // a neighbour after the last glyph of every picture was shown
	drop     []contentPart
}

// dropNeighbours overwrites with spaces the text whose every glyph is a neighbour, and the rule painted right before
// such a text as its ground when both come after every picture's glyphs (the bar of a slide's foot); it tells whether it did.
func dropNeighbours(content []byte, glyphs []PageGlyph, cuts [][4]int64, height float64) bool {
	walk := &contentWalk{data: content, glyphs: glyphs, cuts: cuts, height: height, last: -1, ctm: affine.Matrix{1, 0, 0, 1, 0, 0}}
	for index, glyph := range glyphs {
		if !glyph.Neighbour {
			walk.last = index
		}
	}
	for _, token := range contentToken.FindAllIndex(content, -1) {
		part := contentPart{token[0], token[1]}
		if !operatorToken(content[part.start:part.end]) {
			walk.operands = append(walk.operands, part)
			continue
		}
		operator := string(content[part.start:part.end])
		if operator == "BI" {
			return false // the bytes of an inline image are no tokens
		}
		walk.step(operator, part)
		walk.operands = walk.operands[:0]
		walk.recent = [4]string{walk.recent[1], walk.recent[2], walk.recent[3], operator}
	}
	for _, part := range walk.drop {
		for index := part.start; index < part.end; index++ {
			content[index] = ' '
		}
	}
	return len(walk.drop) > 0
}

// operatorToken tells an operator from an operand: a word that is no number, name, string or bracket.
func operatorToken(token []byte) bool {
	first := token[0]
	return first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z' || first == '\'' || first == '"'
}

func (w *contentWalk) step(operator string, part contentPart) {
	switch operator {
	case "q":
		w.stack = append(w.stack, w.ctm)
	case "Q":
		if last := len(w.stack) - 1; last >= 0 {
			w.ctm, w.stack = w.stack[last], w.stack[:last]
		}
	case "cm":
		if values, ok := w.numbers(6); ok {
			w.ctm = affine.Matrix(values).Then(w.ctm)
		}
	case "BT":
		w.line, w.placed = affine.Matrix{1, 0, 0, 1, 0, 0}, true
	case "Tm", "Td", "TD":
		w.moveText(operator)
	case "TJ", "Tj":
		w.show(part)
	case "re":
		w.rectangle(part)
	case "f":
		w.fill(part)
	case "T*", "'", "\"", "TL", "Ts":
		w.placed, w.rule = false, nil
	case "S", "s", "F", "f*", "B", "B*", "b", "b*", "Do", "sh":
		w.rule = nil
	}
}

// numbers reads the last count operands.
func (w *contentWalk) numbers(count int) ([]float64, bool) {
	if len(w.operands) < count {
		return nil, false
	}
	values := make([]float64, count)
	for index, part := range w.operands[len(w.operands)-count:] {
		value, err := strconv.ParseFloat(string(w.data[part.start:part.end]), 64)
		if err != nil {
			return nil, false
		}
		values[index] = value
	}
	return values, true
}

func (w *contentWalk) moveText(operator string) {
	if operator == "Tm" {
		values, ok := w.numbers(6)
		if w.placed = ok; ok {
			w.line = affine.Matrix(values)
		}
		return
	}
	values, ok := w.numbers(2)
	if w.placed = ok; ok {
		w.line = affine.Matrix{1, 0, 0, 1, values[0], values[1]}.Then(w.line)
	}
}

// show drops a text whose every glyph is a neighbour, and the rule that is its ground.
func (w *contentWalk) show(part contentPart) {
	rule := w.rule
	w.rule = nil
	if !w.placed || len(w.operands) == 0 {
		return
	}
	w.placed = false
	origin := w.line.Then(w.ctm)
	first, ok := w.neighbour(origin[4], w.height-origin[5])
	text := contentPart{w.operands[0].start, part.end}
	count := shownGlyphs(w.data[text.start:part.start])
	if !ok || count == 0 || first+count > len(w.glyphs) ||
		slices.ContainsFunc(w.glyphs[first:first+count], func(glyph PageGlyph) bool { return !glyph.Neighbour }) {
		return
	}
	w.drop = append(w.drop, text)
	if first > w.last {
		if w.ground(rule, w.glyphs[first]) {
			w.drop = append(w.drop, rule.part)
		}
		w.passed = true
	}
}

// neighbour is the glyph with its origin at a point, when every glyph there is a neighbour.
func (w *contentWalk) neighbour(x, y float64) (int, bool) {
	found := -1
	for index, glyph := range w.glyphs {
		if math.Abs(glyph.X-x) > originTolerance || math.Abs(glyph.Y-y) > originTolerance {
			continue
		}
		if !glyph.Neighbour {
			return 0, false
		}
		if found < 0 {
			found = index
		}
	}
	return found, found >= 0
}

// shownGlyphs counts the glyphs of a text operator's strings as LuaTeX writes them: a byte each in a literal string, four
// digits each in a hexadecimal one; 0 when a string is neither.
func shownGlyphs(operand []byte) int {
	count := 0
	for _, token := range contentToken.FindAll(operand, -1) {
		switch token[0] {
		case '(':
			count += literalBytes(token[1 : len(token)-1])
		case '<':
			if (len(token)-2)%4 != 0 {
				return 0
			}
			count += (len(token) - 2) / 4
		}
	}
	return count
}

// literalBytes is the length of a literal string: an escape is one byte, by three digits or one character.
func literalBytes(text []byte) int {
	count := 0
	for index := 0; index < len(text); index++ {
		count++
		if text[index] != '\\' {
			continue
		}
		index++
		for digits := 1; digits < 3 && octal(text, index) && octal(text, index+1); digits++ {
			index++
		}
	}
	return count
}

func octal(text []byte, index int) bool {
	return index < len(text) && text[index] >= '0' && text[index] <= '7'
}

// rectangle remembers a rule's box as LuaTeX paints one: in a graphics state of its own, moved and nothing else, from
// its own corner. A picture's rectangles have their own coordinates.
func (w *contentWalk) rectangle(part contentPart) {
	w.box = nil
	values, ok := w.numbers(4)
	if !ok || w.recent[2] != "q" || w.recent[3] != "cm" || len(w.operands) != 4 || values[0] != 0 || values[1] != 0 ||
		w.ctm[0] != 1 || w.ctm[1] != 0 || w.ctm[2] != 0 || w.ctm[3] != 1 {
		return
	}
	left, bottom := w.ctm[4], w.height-w.ctm[5]
	w.box = &contentRule{part: contentPart{w.operands[0].start, part.end},
		box: [4]float64{left, bottom - values[3], left + values[2], bottom}}
}

// fill makes the rectangle just built the last thing painted.
func (w *contentWalk) fill(part contentPart) {
	w.rule = nil
	if w.recent[3] == "re" && w.box != nil {
		w.box.part.end = part.end
		w.rule = w.box
	}
}

// ground tells whether a rule lies under a text's first glyph and is no part of a picture. A rule that reaches out of
// every picture is none; one inside a picture is none when the picture has glyphs, all painted before another text.
func (w *contentWalk) ground(rule *contentRule, glyph PageGlyph) bool {
	if rule == nil || glyph.X < rule.box[0] || glyph.X > rule.box[2] || glyph.Y < rule.box[1] || glyph.Y > rule.box[3] {
		return false
	}
	return !slices.ContainsFunc(w.cuts, func(cut [4]int64) bool {
		return within(rule.box, cut) && !(w.passed && w.lettered(cut))
	})
}

// within tells whether a box lies in a cut (left, top, width and height).
func within(box [4]float64, cut [4]int64) bool {
	return box[0] >= float64(cut[0]) && box[1] >= float64(cut[1]) &&
		box[2] <= float64(cut[0]+cut[2]) && box[3] <= float64(cut[1]+cut[3])
}

// lettered tells whether a picture has glyphs of its own.
func (w *contentWalk) lettered(cut [4]int64) bool {
	return slices.ContainsFunc(w.glyphs, func(glyph PageGlyph) bool {
		return !glyph.Neighbour && within([4]float64{glyph.X, glyph.Y, glyph.X, glyph.Y}, cut)
	})
}
