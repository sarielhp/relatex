package html

import (
	"maps"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A rule frame is a box TeX draws with four rules around some paragraphs: Springer's svjour3
// \makeheadbox ("Noname manuscript No. (will be inserted by the editor)") sets a top rule and the
// left rule at the end of the first line of the box, the lines of text, and the right rule and the
// bottom rule after its last line. As inline rules in three paragraphs they paint broken strokes;
// as one bordered block around those paragraphs they paint the frame.
//
// The frame is recognised by its rules alone: a paragraph ending in a rule as wide as the line and
// a vertical rule kerned back over its own width (the left side), and, within the next
// maxFrameBlocks siblings, one ending in the vertical rule that stands one line width to the right
// (margin_left = width - stroke, margin_right = -width) and a rule of the same width.
const maxFrameBlocks = 8

// frameTail is the two rules a paragraph's tail holds: their indexes and the frame they state.
type frameTail struct {
	horizontal, vertical int
	width, stroke        float64
}

// ruleFrame is a frame found among a node's children: the first and last child it surrounds.
type ruleFrame struct {
	first, last int
	shadow      bool
	// wide: the frame is as wide as the column, not as its words.
	wide bool
	// room: beside and above the one picture that the frame holds; nil for a frame around words.
	room []float64
}

func spanDim(ptr *int64, extra map[string]any, key string) float64 {
	if ptr != nil {
		return float64(*ptr)
	}
	value, _ := numberOf(extra[key])
	return value
}

func blankSpan(span *paperdoc.Span) bool {
	return span != nil && span.Type == "text" && (span.Text == nil || strings.TrimSpace(*span.Text) == "")
}

// tailRules reads the last two rules of a content list, ignoring blank spans after them; the
// first returned rule is the earlier one.
func tailRules(content []*paperdoc.Span) (first, second int, ok bool) {
	found := []int{}
	for index := len(content) - 1; index >= 0 && len(found) < 2; index-- {
		span := content[index]
		switch {
		case span != nil && span.Type == "rule":
			found = append(found, index)
		case !blankSpan(span):
			return 0, 0, false
		}
	}
	if len(found) < 2 {
		return 0, 0, false
	}
	return found[1], found[0], true
}

func ruleSize(span *paperdoc.Span) (float64, float64, bool) {
	if span == nil || span.Type != "rule" {
		return 0, 0, false
	}
	width := spanDim(span.WidthSP, span.Extra, "width_sp")
	height := spanDim(span.HeightSP, span.Extra, "height_sp") + spanDim(span.DepthSP, span.Extra, "depth_sp")
	return width, height, true
}

func isHorizontal(span *paperdoc.Span) bool {
	width, height, ok := ruleSize(span)
	return ok && width > 20*height && height > 0
}

func isVertical(span *paperdoc.Span) bool {
	width, height, ok := ruleSize(span)
	return ok && height > 10*width && width > 0
}

// openingTail: a horizontal rule, then a vertical one kerned back over itself.
func openingTail(content []*paperdoc.Span) (frameTail, bool) {
	first, second, ok := tailRules(content)
	if !ok {
		return frameTail{}, false
	}
	horizontal, vertical := content[first], content[second]
	stroke := spanDim(vertical.WidthSP, vertical.Extra, "width_sp")
	if !isHorizontal(horizontal) || !isVertical(vertical) ||
		spanDim(vertical.MarginLeftSP, vertical.Extra, "margin_left_sp") != 0 ||
		spanDim(vertical.MarginRightSP, vertical.Extra, "margin_right_sp") != -stroke {
		return frameTail{}, false
	}
	return frameTail{horizontal: first, vertical: second, width: spanDim(horizontal.WidthSP, horizontal.Extra, "width_sp"), stroke: stroke}, true
}

// closingTail: a vertical rule one line width to the right of the left side, then a horizontal one.
func closingTail(content []*paperdoc.Span, opening frameTail) (frameTail, bool) {
	first, second, ok := tailRules(content)
	if !ok {
		return frameTail{}, false
	}
	vertical, horizontal := content[first], content[second]
	stroke := spanDim(vertical.WidthSP, vertical.Extra, "width_sp")
	if !isVertical(vertical) || !isHorizontal(horizontal) || stroke != opening.stroke ||
		spanDim(horizontal.WidthSP, horizontal.Extra, "width_sp") != opening.width ||
		spanDim(vertical.MarginLeftSP, vertical.Extra, "margin_left_sp") != opening.width-stroke ||
		spanDim(vertical.MarginRightSP, vertical.Extra, "margin_right_sp") != -opening.width {
		return frameTail{}, false
	}
	return frameTail{horizontal: second, vertical: first, width: opening.width, stroke: stroke}, true
}

func sameRule(a, b *paperdoc.Span) bool {
	return spanDim(a.WidthSP, a.Extra, "width_sp") == spanDim(b.WidthSP, b.Extra, "width_sp") &&
		spanDim(a.HeightSP, a.Extra, "height_sp") == spanDim(b.HeightSP, b.Extra, "height_sp") &&
		spanDim(a.DepthSP, a.Extra, "depth_sp") == spanDim(b.DepthSP, b.Extra, "depth_sp")
}

// boxRules finds the four rules of a boxed paragraph among its spans that are not blank: top and
// left, right and bottom, a horizontal and a vertical rule, a vertical and a horizontal one, of
// the same width and the same stroke. The paragraph holds them either around its text (the first
// two and the last two) or after it, the four together at its end (the box's text is read before
// the box's own rules: phd, walk). shadow.sty's \shabox adds a vertical and a horizontal rule
// after the four, the shadow at the right and the bottom: shadow is true then, and the six
// indexes come back.
func boxRules(content []*paperdoc.Span) (indexes []int, shadow, ok bool) {
	var spans []int
	for index, span := range content {
		if !blankSpan(span) {
			spans = append(spans, index)
		}
	}
	for _, tail := range []int{0, 2} {
		count := len(spans) - tail
		if count < 5 {
			return nil, false, false
		}
		for _, quartet := range [][]int{{0, 1, count - 2, count - 1}, {count - 4, count - 3, count - 2, count - 1}} {
			found := []int{spans[quartet[0]], spans[quartet[1]], spans[quartet[2]], spans[quartet[3]]}
			if !isBox(content, found) {
				continue
			}
			if tail == 0 {
				return found, false, true
			}
			dropRight, dropBottom := content[spans[count]], content[spans[count+1]]
			top := content[found[0]]
			if isVertical(dropRight) && isHorizontal(dropBottom) &&
				spanDim(dropBottom.WidthSP, dropBottom.Extra, "width_sp") == spanDim(top.WidthSP, top.Extra, "width_sp") {
				return append(found, spans[count], spans[count+1]), true, true
			}
		}
	}
	return nil, false, false
}

func isBox(content []*paperdoc.Span, indexes []int) bool {
	top, left, right, bottom := content[indexes[0]], content[indexes[1]], content[indexes[2]], content[indexes[3]]
	return isHorizontal(top) && isVertical(left) && isVertical(right) && isHorizontal(bottom) &&
		sameRule(top, bottom) && sameRule(left, right)
}

func (p *Paper) paragraphContent(id string) []*paperdoc.Span {
	node := p.node(id)
	if node.Type != "paragraph" {
		return nil
	}
	return node.Content
}

// ruleFrames finds the frames among a node's children, keyed by their first child's index, and
// records the rule spans to leave out (the border replaces them) in p.frameCuts.
func (p *Paper) ruleFrames(children []string) map[int]ruleFrame {
	frames := map[int]ruleFrame{}
	for index := 0; index < len(children); index++ {
		if p.node(children[index]).Panel != nil {
			p.hidePanelRules(children[index])
			continue // its box is drawn around it (panels.go)
		}
		if rules, shadow, boxed := boxRules(p.paragraphContent(children[index])); boxed {
			content := p.paragraphContent(children[index])
			frame := ruleFrame{first: index, last: index, shadow: shadow, wide: isColumnRule(content[rules[0]], p.columnWidths())}
			if beside, above, ok := pictureRoomIn(content, rules); ok {
				frame.room = []float64{beside, above}
			}
			frames[index] = frame
			p.cutRules(children[index], rules...)
			continue
		}
		opening, ok := openingTail(p.paragraphContent(children[index]))
		if !ok {
			continue
		}
		for next := index + 1; next < len(children) && next <= index+maxFrameBlocks; next++ {
			content := p.paragraphContent(children[next])
			if _, again := openingTail(content); again {
				break
			}
			closing, closed := closingTail(content, opening)
			if !closed {
				continue
			}
			frames[index] = ruleFrame{first: index, last: next}
			p.cutRules(children[index], opening.horizontal, opening.vertical)
			p.cutRules(children[next], closing.horizontal, closing.vertical)
			index = next
			break
		}
	}
	return frames
}

func (p *Paper) cutRules(id string, indexes ...int) {
	if p.frameCuts == nil {
		p.frameCuts = map[string]map[int]bool{}
	}
	if p.frameCuts[id] == nil {
		p.frameCuts[id] = map[int]bool{}
	}
	for _, index := range indexes {
		p.frameCuts[id][index] = true
	}
}

// frameRules is a paragraph's content with the rules a frame's border replaces marked hidden: the
// paper's blocks keep every rule (the browser check reads them back), the border paints the frame.
// Compat: spans.go (Track A) currently reads span.Extra["frame_hidden"]; switch to p.frameCuts on landing.
func (p *Paper) frameRules(identifier string, content []*paperdoc.Span) []*paperdoc.Span {
	cuts := p.frameCuts[identifier]
	if len(cuts) == 0 {
		return content
	}
	marked := make([]*paperdoc.Span, len(content))
	for index, span := range content {
		marked[index] = span
		if cuts[index] {
			copied := *span
			extra := maps.Clone(span.Extra)
			if extra == nil {
				extra = map[string]any{}
			}
			extra["frame_hidden"] = true
			copied.Extra = extra
			marked[index] = &copied
		}
	}
	return marked
}

// frameSides names each frame paragraph's side of the box, "first", "middle" or "last", or that it is a "box" by itself, by index.
// The frame is drawn by borders on the paragraphs themselves, so the page has no wrapper element
// between a node and its children (the browser check reads the structure back).
func frameSides(frames map[int]ruleFrame) map[int]string {
	sides := map[int]string{}
	for _, frame := range frames {
		for index := frame.first; index <= frame.last; index++ {
			sides[index] = "middle"
		}
		sides[frame.first], sides[frame.last] = "first", "last"
		if frame.first == frame.last {
			switch {
			case frame.shadow:
				sides[frame.first] = "shadow"
			case frame.wide:
				sides[frame.first] = "box-wide"
			default:
				sides[frame.first] = "box"
			}
		}
	}
	return sides
}

// markFrameSide gives the element a rendered block opens with its side of a frame.
func markFrameSide(html, side string) string {
	end := strings.IndexAny(html, " >")
	if side == "" || !strings.HasPrefix(html, "<") || end < 0 {
		return html
	}
	return html[:end] + ` data-frame="` + side + `"` + html[end:]
}
