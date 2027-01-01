package html

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The frame of a listing. listings and fancyvrb draw it in pieces: two sides in the box of every line, the line over it at the end of the
// text before the listing or in its first line, the line under it in its last line or at the start of the text behind, and the corners
// beside them. On the page, whose lines stand further apart and are not as wide as the frame, the pieces were broken strokes in the text
// (papers/0073). The listing has the frame as its border; the pieces stay in their places, hidden.
//
// All pieces but the sides fancyvrb sets around a line take no room: their margins give back their width. That tells them from a rule of
// the text, and only such rules next to a listing are read as its frame. The one exception is the line across of a frame that reaches
// further left than the lines (framexleftmargin), which begins there and fills its line.

const codeFrameCSS = `pre[data-code-frame] { position: relative; isolation: isolate; padding: .5em .5em .5em 4rem; }
[data-code-frame]::before { content: ""; position: absolute; inset: 0 0 0 calc(4rem - .5em); pointer-events: none; z-index: -1; background: var(--frame-fill,transparent); border: 0 solid var(--frame-color,currentColor); }
[data-code-frame~="left"]::before { border-left-width: var(--frame-rule,.4pt); }
[data-code-frame~="right"]::before { border-right-width: var(--frame-rule,.4pt); }
[data-code-frame~="top"]::before { border-top-width: var(--frame-rule,.4pt); }
[data-code-frame~="bottom"]::before { border-bottom-width: var(--frame-rule,.4pt); }
[data-code-frame~="double"]::before { border-style: double; --frame-rule: 3px; }
[data-code-frame~="outlined"]::before { border-right: 3px double; border-bottom: 3px double; }
[data-code-frame~="shadow"]::before { box-shadow: 4px 4px 0 var(--frame-shadow); }
[data-frame-pieces] { position: relative; }
[data-code-frame] [data-frame-hidden], [data-frame-pieces] [data-frame-hidden] { position: absolute !important; top: 0; left: 0; margin: 0 !important; }
pre[data-code-frame] > code[data-frame-pieces="only"], p[data-frame-pieces="only"] { display: block; height: 0; margin: 0; overflow: hidden; }
[data-frame-pieces="label"], [data-frame-pieces="boxed-label"] { z-index: 1; text-align: center; text-indent: 0; margin-bottom: calc(-1rem - .8em); }
[data-frame-pieces$="label"] > [data-text-style] { background: var(--bg); padding: 0 .4em; }
[data-frame-pieces="foot-label"] { z-index: 1; text-align: center; text-indent: 0; margin-top: calc(-1rem - .8em); }
[data-frame-pieces="boxed-label"] > [data-text-style] { border: .4pt solid currentColor; }
`

// framePieceSlackSP is how far the margins of a piece may miss its width.
const framePieceSlackSP = 16

// codeFrame is the frame of a listing: the sides it has, a rule of it, which gives its strength and colour, the colour inside it, whether it
// has more lines than one a side, a double frame or one with a shadow, and the colour of the shadow.
type codeFrame struct {
	has    map[string]bool
	rule   *paperdoc.Span
	ground string
	outer  bool
	double bool
	shadow string
}

// ofGround reports a strip of the colour behind the lines.
func (f *codeFrame) ofGround(span *paperdoc.Span) bool {
	return f.ground != "" && span != nil && span.Type == "rule" && span.Color != nil && *span.Color == f.ground
}

// framePiece reports a rule that takes no room, and whether it runs across.
func framePiece(span *paperdoc.Span) (across, ok bool) {
	width, height, rule := ruleSize(span)
	if !rule {
		return false, false
	}
	left, right := spanDim(span.MarginLeftSP, span.Extra, "margin_left_sp"), spanDim(span.MarginRightSP, span.Extra, "margin_right_sp")
	room, flat := left+width+right, isHorizontal(span) && height > 0
	if flat && left < 0 && right == 0 && room > 0 {
		return true, true
	}
	if (left == 0 && right == 0) || room > framePieceSlackSP || room < -framePieceSlackSP {
		return false, false
	}
	return flat, true
}

// frameEdge reports a line of a listing that is only the line over or under it, or a corner.
func frameEdge(content []*paperdoc.Span) bool {
	edge := false
	for _, span := range content {
		if _, ok := framePiece(span); ok && contrast.FillOfSpan(span) == "" {
			edge = true
		}
		if lineSide(span) || span.Type != "rule" && !blankSpan(span) {
			return false
		}
	}
	return edge
}

// lineSide reports the side of a frame in the box of a line: an upright rule over and under the baseline.
func lineSide(span *paperdoc.Span) bool {
	if span == nil || span.Type != "rule" {
		return false
	}
	height, depth := spanDim(span.HeightSP, span.Extra, "height_sp"), spanDim(span.DepthSP, span.Extra, "depth_sp")
	return height > 0 && depth > 0 && height+depth > 2*spanDim(span.WidthSP, span.Extra, "width_sp")
}

// framedCode is a listing among the children of a node, by its place, with its lines.
type framedCode struct {
	at    int
	lines []string
	frame *codeFrame
}

// codeFrames finds the frames of all listings of the document. The sides stand in the lines. The lines over and under a listing stand between it
// and the words before or behind it, whatever item, statement or float these are in; with nothing else between two listings, they are shared out.
func (p *Paper) codeFrames() {
	if p.framed != nil || p.doc.Root == "" {
		return
	}
	p.framed = map[string]*codeFrame{}
	for _, id := range append([]string{p.doc.Root}, p.doc.NoteOrder...) {
		for _, order := range p.flows(id) {
			p.framesOf(order)
		}
	}
}

// framesOf finds the frames of the listings among blocks that follow each other.
func (p *Paper) framesOf(order []string) {
	listings := []framedCode{}
	for at, id := range order {
		if p.node(id).Type != "code" || p.node(id).Panel != nil {
			continue
		}
		if lines := p.codeLines(id); len(lines) > 0 {
			frame := &codeFrame{ground: p.codeGround(p.node(id)), has: map[string]bool{}}
			p.frameSides(frame, lines)
			listings = append(listings, framedCode{at, lines, frame})
		}
	}
	shared := map[int]bool{} // the listings with the next one directly behind them
	for index, own := range listings {
		if index > 0 && p.onlyPieces(listings[index-1], order[listings[index-1].at+1:own.at]) {
			shared[index-1] = true
			p.shareLines(listings[index-1], order[listings[index-1].at+1:own.at], own)
			continue
		}
		p.frameTop(own, order[:own.at])
	}
	for index, own := range listings {
		if !shared[index] {
			p.frameBottom(own, order[own.at+1:])
		}
		p.keepFrame(order[own.at], own)
	}
}

// flows are the blocks with words and the listings below some nodes in the order of the text, and those of every cell of a table by themselves.
func (p *Paper) flows(ids ...string) [][]string {
	own, cells := []string{}, [][]string{}
	var walk func(id string)
	walk = func(id string) {
		node := p.node(id)
		cells = append(cells, p.cellFlows(node)...)
		if node.Type == "code" || len(node.Children) == 0 {
			own = append(own, id)
			return
		}
		for at, child := range node.Children {
			if !p.labelOfListing(node, at) {
				walk(child)
			}
		}
	}
	for _, id := range ids {
		walk(id)
	}
	return append([][]string{own}, cells...)
}

// cellFlows are the flows of the cells of the tables in a block.
func (p *Paper) cellFlows(node *paperdoc.Node) (flows [][]string) {
	for _, span := range node.Content {
		if span.Type != "table_grid" || span.Grid == nil {
			continue
		}
		for _, cell := range span.Grid.Cells {
			if len(cell.Children) > 0 {
				flows = append(flows, p.flows(cell.Children...)...)
			}
		}
	}
	return flows
}

// labelOfListing tells that a block is the label of an item that begins with a listing: it stands beside the listing, not over it.
func (p *Paper) labelOfListing(item *paperdoc.Node, at int) bool {
	if item.Type != "list_item" || at != 0 || len(item.Children) < 2 || p.node(item.Children[1]).Type != "code" {
		return false
	}
	words := slices.DeleteFunc(slices.Clone(p.node(item.Children[0]).Content), blankSpan)
	return len(words) == 1 && words[0].Text != nil && itemLabelPrefix.FindString(*words[0].Text) == *words[0].Text
}

// keepFrame notes the frame of a listing that has one, which then has the colour of its strips.
func (p *Paper) keepFrame(id string, own framedCode) {
	if len(own.frame.has) == 0 {
		return
	}
	p.framed[id] = own.frame
	for _, line := range own.lines {
		for at, span := range p.node(line).Content {
			if own.frame.ofGround(span) {
				p.cutRules(line, at)
			}
		}
	}
}

// codeLines are the lines of a listing, without the floats that stand between them.
func (p *Paper) codeLines(id string) []string {
	return slices.DeleteFunc(slices.Clone(p.node(id).Children), func(line string) bool { return p.node(line).Type != "paragraph" })
}

// framePart is a piece of a frame outside of the lines of a listing: the place of a span in its block.
type framePart struct {
	id     string
	at     int
	across bool
}

// leading are the pieces a block starts with, and whether it holds nothing else.
func (p *Paper) leading(frame *codeFrame, id string) (parts []framePart, all bool) {
	for at, span := range p.node(id).Content {
		if !p.takePiece(frame, &parts, id, at, span) {
			return parts, false
		}
	}
	return parts, true
}

// trailing are the pieces a block ends with, in the order of the text. The rule a float sets under all of it can stand behind them.
func (p *Paper) trailing(frame *codeFrame, id string) (parts []framePart) {
	content := p.node(id).Content
	for at, span := range slices.Backward(content) {
		if _, piece := framePiece(span); at == len(content)-1 && !piece && isHorizontal(span) {
			continue
		}
		if !p.takePiece(frame, &parts, id, at, span) {
			break
		}
	}
	slices.Reverse(parts)
	return parts
}

// takePiece adds a span to the pieces; a blank and a piece another listing has go by, anything else ends them, a side as well.
func (p *Paper) takePiece(frame *codeFrame, parts *[]framePart, id string, at int, span *paperdoc.Span) bool {
	if blankSpan(span) || p.frameCuts[id][at] {
		return true
	}
	across, ok := framePiece(span)
	if frame.ofGround(span) {
		across, ok = false, true
	}
	if !ok || lineSide(span) || highlight(span) && !frame.ofGround(span) {
		return false
	}
	*parts = append(*parts, framePart{id, at, across})
	return true
}

// highlight tells a strip of colour behind words, which stands over and under the baseline, from the lines of a frame, which do not.
func highlight(span *paperdoc.Span) bool {
	return contrast.FillOfSpan(span) != "" && spanDim(span.HeightSP, span.Extra, "height_sp") > 0 && spanDim(span.DepthSP, span.Extra, "depth_sp") > 0
}

// acrossOf are the lines over or under a listing among some pieces, by their places; the short pieces listings sets at both ends of one are none.
func (p *Paper) acrossOf(parts []framePart) []int {
	widest := 0.0
	for _, part := range parts {
		if width, _, _ := ruleSize(p.span(part)); part.across {
			widest = max(widest, width)
		}
	}
	found := []int{}
	for at, part := range parts {
		if width, _, _ := ruleSize(p.span(part)); part.across && width > widest/10 {
			found = append(found, at)
		}
	}
	return found
}

func (p *Paper) span(part framePart) *paperdoc.Span { return p.node(part.id).Content[part.at] }

// onlyPieces reports whether nothing but pieces of frames stands between a listing and the next.
func (p *Paper) onlyPieces(above framedCode, between []string) bool {
	return !slices.ContainsFunc(between, func(id string) bool {
		_, all := p.leading(above.frame, id)
		return !all || p.node(id).Type != "paragraph"
	})
}

// shareLines gives the lines between two listings to the one above and the one below.
func (p *Paper) shareLines(above framedCode, between []string, below framedCode) {
	parts := p.trailing(above.frame, above.lines[len(above.lines)-1])
	for _, id := range between {
		own, _ := p.leading(above.frame, id)
		parts = append(parts, own...)
	}
	parts = append(parts, p.opening(below)...)
	lines := p.acrossOf(parts)
	if len(lines) == 0 {
		return
	}
	share := len(lines) / 2
	switch {
	case len(lines) == 1 && above.owns(below):
		share = 1
	case len(lines) > 1 && above.frame.outer != below.frame.outer:
		share = 1
		if above.frame.outer {
			share = len(lines) - 1
		}
	}
	if share > 0 {
		above.frame.add("bottom", p.span(parts[lines[0]]))
	}
	if share < len(lines) {
		below.frame.add("top", p.span(parts[lines[len(lines)-1]]))
	}
	p.hide(parts, above, below)
}

// owns tells that the one line between two listings is under this one, not over the next. A frame with both sides has both lines; one with a
// single side is a stroke beside the lines and has none. Between two without sides, the one with a line over it has one under it.
func (c framedCode) owns(next framedCode) bool {
	mine, others := c.frame.sideCount(), next.frame.sideCount()
	switch {
	case mine == 2 || others == 2:
		return mine == 2
	case mine != others:
		return others == 1
	}
	return c.frame.has["top"]
}

func (f *codeFrame) sideCount() (count int) {
	for _, side := range []string{"left", "right"} {
		if f.has[side] {
			count++
		}
	}
	return count
}

// hide cuts the pieces a border replaces, and marks the blocks they stand in. A line of a listing that is the only one keeps its height.
func (p *Paper) hide(parts []framePart, listings ...framedCode) {
	for _, part := range parts {
		p.cutRules(part.id, part.at)
	}
	for _, part := range parts {
		if _, marked := p.pieceMarks[part.id]; marked {
			continue
		}
		_, only := p.leading(listings[0].frame, part.id)
		of := slices.IndexFunc(listings, func(own framedCode) bool { return slices.Contains(own.lines, part.id) })
		switch {
		case only && (of < 0 || len(listings[of].lines) > 1):
			p.markPieces(part.id, "only")
		case of < 0:
			p.markPieces(part.id, "")
		}
	}
}

// besideCode tells that a block that stands beside a listing has words, in which the lines of a frame can stand.
func (p *Paper) besideCode(id string) bool {
	return slices.Contains([]string{"paragraph", "heading", "display_math"}, p.node(id).Type)
}

// opening are the pieces a listing starts with; listings gives the corners a line of their own when only one side has them.
func (p *Paper) opening(own framedCode) (parts []framePart) {
	for _, line := range own.lines {
		found, all := p.leading(own.frame, line)
		if parts = append(parts, found...); !all || len(found) == 0 {
			break
		}
	}
	return parts
}

// frameTop finds the line over a listing: in its first line, or at the end of the text before it.
func (p *Paper) frameTop(own framedCode, before []string) {
	parts := p.opening(own)
	lines := p.acrossOf(parts)
	if len(lines) == 0 && len(before) > 0 && p.besideCode(before[len(before)-1]) {
		parts = p.trailing(own.frame, before[len(before)-1])
		lines = p.acrossOf(parts)
	}
	if len(lines) == 0 {
		return
	}
	last := p.span(parts[lines[len(lines)-1]])
	if rightHalf(last) && len(before) > 0 && p.labelledTop(own.frame, before, last) {
		return
	}
	if !own.frame.outer && len(lines) > 1 { // the one before is another's
		parts = parts[lines[len(lines)-2]+1:]
	}
	own.frame.add("top", last)
	p.hide(parts, own)
}

// frameBottom finds the line under a listing: at the end of its last line, or at the start of the text behind it.
func (p *Paper) frameBottom(own framedCode, after []string) {
	parts := p.trailing(own.frame, own.lines[len(own.lines)-1])
	lines := p.acrossOf(parts)
	if len(lines) == 0 && len(after) > 0 && p.besideCode(after[0]) {
		id := after[0]
		behind, all := p.leading(own.frame, id)
		if len(after) > 1 && all && len(p.acrossOf(behind)) == 0 && len(behind) > 0 && p.besideCode(after[1]) {
			parts = append(parts, behind...)
			id = after[1]
			behind, _ = p.leading(own.frame, id)
		}
		parts = append(parts, behind...)
		if lines = p.acrossOf(parts); len(lines) > 0 && p.labelBehind(id, parts[lines[0]]) {
			p.labelledBottom(own, id, parts)
			return
		}
	}
	if len(lines) == 0 {
		return
	}
	if !own.frame.outer && len(lines) > 1 {
		parts = parts[:lines[1]]
	}
	own.frame.add("bottom", p.span(parts[lines[0]]))
	p.hide(parts, own)
}

// labelBehind tells that the line across at the start of a block is the part before a label in it.
func (p *Paper) labelBehind(id string, half framePart) bool {
	width, _, _ := ruleSize(p.span(half))
	for at, span := range p.node(id).Content {
		if across, ok := framePiece(span); at > half.at && ok && across && rightHalf(span) && p.wideAs(id, at, width) {
			return true
		}
	}
	return false
}

// labelledBottom hides the pieces of a line under a listing with a label in its middle, a paragraph of its own; other text keeps its strokes.
func (p *Paper) labelledBottom(own framedCode, id string, parts []framePart) {
	behind := p.trailing(own.frame, id)
	lines := p.acrossOf(behind)
	if len(lines) != 1 || !rightHalf(p.span(behind[lines[0]])) {
		return
	}
	own.frame.add("bottom", p.span(behind[lines[0]]))
	p.markPieces(id, "foot-label")
	p.hide(append(parts, behind...), own)
}

// rightHalf tells that a line across is the part behind a label in it: it starts further from the left end than it is long.
func rightHalf(span *paperdoc.Span) bool {
	width, _, _ := ruleSize(span)
	return spanDim(span.MarginLeftSP, span.Extra, "margin_left_sp") >= width
}

// labelledTop finds the line with a label in its middle that stands over a listing. Its left half begins the paragraph of the label.
func (p *Paper) labelledTop(frame *codeFrame, before []string, last *paperdoc.Span) bool {
	id := before[len(before)-1]
	width, _, _ := ruleSize(last)
	parts, _ := p.leading(frame, id)
	half := -1
	for at, part := range parts {
		if part.across && p.wideAs(id, part.at, width) && p.span(part) != last {
			half = at
		}
	}
	if half < 0 {
		if !p.parted(before, width) {
			return false
		}
		frame.add("top", last)
		return true
	}
	behind, kind := p.trailingRules(id), "label"
	if len(behind) > len(p.trailing(frame, id)) {
		kind = "boxed-label"
	}
	frame.add("top", last)
	for _, part := range parts[half:] {
		p.cutRules(id, part.at)
	}
	p.cutRules(id, behind...)
	p.markPieces(id, kind)
	return true
}

func (p *Paper) wideAs(id string, at int, width float64) bool {
	own, _, _ := ruleSize(p.node(id).Content[at])
	return own-width <= framePieceSlackSP && width-own <= framePieceSlackSP
}

// parted hides the pieces of a line over a listing whose label begins a paragraph of its own, as in an item and in a box: the paragraph before
// the listing is the label with the right half of the line behind it, the one before that ends with the left half. The rules of a box stand
// in both.
func (p *Paper) parted(before []string, width float64) bool {
	if len(before) < 2 || p.node(before[len(before)-2]).Type != "paragraph" {
		return false
	}
	label, above := before[len(before)-1], before[len(before)-2]
	behind, left := p.trailingRules(label), p.trailingRules(above)
	half := slices.IndexFunc(left, func(at int) bool {
		span := p.node(above).Content[at]
		across, piece := framePiece(span)
		return piece && across && p.wideAs(above, at, width) && !rightHalf(span)
	})
	if half < 0 || len(behind) == 0 {
		return false
	}
	kind := "label"
	if p.sameBox(above, left[half+1:], label, behind) {
		kind = "boxed-label"
	}
	p.cutRules(label, behind...)
	p.markPieces(label, kind)
	p.cutRules(above, left[half:]...)
	p.markPieces(above, "")
	return true
}

// sameBox reports whether two blocks each hold one of the two equal rules over and under the words of a box.
func (p *Paper) sameBox(first string, some []int, second string, others []int) bool {
	flat := func(id string, at int) bool {
		_, piece := framePiece(p.node(id).Content[at])
		return !piece && isHorizontal(p.node(id).Content[at])
	}
	return slices.ContainsFunc(some, func(at int) bool {
		width, _, _ := ruleSize(p.node(first).Content[at])
		return flat(first, at) && slices.ContainsFunc(others, func(other int) bool { return flat(second, other) && p.wideAs(second, other, width) })
	})
}

// trailingRules are all rules a block ends with, in the order of the text.
func (p *Paper) trailingRules(id string) []int {
	rules := []int{}
	for at, span := range slices.Backward(p.node(id).Content) {
		switch {
		case span.Type == "rule":
			rules = append(rules, at)
		case !blankSpan(span):
			slices.Reverse(rules)
			return rules
		}
	}
	slices.Reverse(rules)
	return rules
}

// frameSides finds the sides that all lines with anything between them have.
func (p *Paper) frameSides(frame *codeFrame, lines []string) {
	own := map[string]lineSides{}
	left, right := true, true
	for _, id := range lines {
		if frameEdge(p.node(id).Content) {
			continue
		}
		sides := frame.sidesOf(p.node(id).Content)
		own[id] = sides
		left, right = left && len(sides.left) > 0, right && len(sides.right) > 0
	}
	if len(own) == 0 || !left && !right {
		return
	}
	for _, id := range lines {
		sides, content := own[id], p.node(id).Content
		if left && len(sides.left) > 0 {
			frame.add("left", content[sides.left[0]])
			p.cutRules(id, sides.left...)
		}
		if right && len(sides.right) > 0 {
			frame.add("right", content[sides.right[0]])
			p.cutRules(id, sides.right...)
		}
		p.cutRules(id, slices.Concat(sides.shadow, sides.fill)...)
		if len(sides.shadow) > 0 {
			frame.shadow = *content[sides.shadow[0]].Color
		}
		frame.double = frame.double || sides.twoLeft
		frame.outer = frame.outer || sides.twoLeft || sides.twoRight || len(sides.shadow) > 0
	}
}

// lineSides are the places of the sides in a line of a listing, whether two stand beside each other, and the places of the strips
// of a shadow and of a colour in the room beside the words.
type lineSides struct {
	left, right, shadow, fill []int
	twoLeft, twoRight         bool
}

// farSideSP is how far apart the two sides of a frame are at least, nearSideSP how far from its line a left side can begin.
const farSideSP, nearSideSP = 1310720, 6553600

// sidesOf finds the sides in a line. fancyvrb sets one before the first word and one behind the last, with only the number of the line outside
// of them; any other rule belongs to the words.
// listings sets both before the words, where they take no room, and again for every line of print when TeX breaks the line.
func (f *codeFrame) sidesOf(content []*paperdoc.Span) (sides lineSides) {
	first, last, rules, free := len(content), -1, []int{}, []int{}
	for at, span := range content {
		_, piece := framePiece(span)
		switch {
		case f.ofGround(span) || blankSpan(span):
		case lineSide(span) && piece && (at < first || standsLike(content, free, at)):
			free = append(free, at)
		case lineSide(span) && !piece:
			rules = append(rules, at)
		case span.Type != "rule":
			first, last = min(first, at), at
		}
	}
	if len(free) > 0 {
		return freeSides(content, free)
	}
	first, last = withoutNumber(content, rules, first, last)
	for index, at := range rules {
		switch {
		case index == 0 && at < first:
			sides.left = []int{at}
		case index == len(rules)-1 && at > last:
			sides.right = []int{at}
		case index == 1 && at < first && fillsRoom(content[rules[0]], content[at]), index == len(rules)-2 && at > last && fillsRoom(content[rules[index+1]], content[at]):
			sides.fill = append(sides.fill, at)
		}
	}
	return sides
}

// withoutNumber are the places of the first and the last words of a line without the number that stands outside of its sides.
func withoutNumber(content []*paperdoc.Span, rules []int, first, last int) (int, int) {
	if first >= last || len(rules) == 0 {
		return first, last
	}
	words := func(from, by int) int {
		for from += by; from > first && from < last && (content[from].Type == "rule" || blankSpan(content[from])); {
			from += by
		}
		return from
	}
	switch {
	case first < rules[0] && lineNumber(content[first]) && words(first, 1) > rules[0]:
		first = words(first, 1)
	case last > rules[len(rules)-1] && lineNumber(content[last]) && words(last, -1) < rules[len(rules)-1]:
		last = words(last, -1)
	}
	return first, last
}

func lineNumber(span *paperdoc.Span) bool {
	if span.Text == nil {
		return false
	}
	text := strings.TrimSpace(*span.Text)
	return text != "" && strings.Trim(text, "0123456789.:") == ""
}

// fillsRoom tells that a strip beside a side is the colour fancyvrb gives the room between the frame and the words.
func fillsRoom(side, strip *paperdoc.Span) bool {
	width, height, _ := ruleSize(side)
	own, high, _ := ruleSize(strip)
	return strip.Color != nil && own > width && high == height
}

// standsLike tells that a rule behind words of a line is one of the sides before them again: TeX broke the line.
func standsLike(content []*paperdoc.Span, free []int, at int) bool {
	left := func(at int) float64 { return spanDim(content[at].MarginLeftSP, content[at].Extra, "margin_left_sp") }
	return slices.ContainsFunc(free, func(other int) bool { return left(other) == left(at) })
}

// freeSides parts the sides of listings by where they stand: together at the left, or at the right end. Strips of another colour than the
// frame's are its shadow.
func freeSides(content []*paperdoc.Span, places []int) (sides lineSides) {
	margin := func(at int) float64 { return spanDim(content[at].MarginLeftSP, content[at].Extra, "margin_left_sp") }
	byMargin := func(a, b int) int { return cmp.Compare(margin(a), margin(b)) }
	nearest, farthest := slices.MinFunc(places, byMargin), slices.MaxFunc(places, byMargin)
	limit := margin(nearest) + farSideSP
	if margin(farthest) <= limit && margin(nearest) > nearSideSP {
		limit = margin(nearest) - 1 // the right side alone
	}
	for _, at := range places {
		color := content[at].Color
		switch {
		case color != nil && (content[nearest].Color == nil || *color != *content[nearest].Color):
			sides.shadow = append(sides.shadow, at)
		case margin(at) > limit:
			sides.twoRight = sides.twoRight || len(sides.right) > 0 && margin(sides.right[0]) != margin(at)
			sides.right = append(sides.right, at)
		default:
			sides.twoLeft = sides.twoLeft || len(sides.left) > 0 && margin(sides.left[0]) != margin(at)
			sides.left = append(sides.left, at)
		}
	}
	return sides
}

func (f *codeFrame) add(side string, rule *paperdoc.Span) {
	f.has[side] = true
	if f.rule == nil {
		f.rule = rule
	}
}

// markPieces notes that a block holds hidden pieces, and whether it holds nothing else or is the label of a listing.
func (p *Paper) markPieces(id, kind string) {
	if p.pieceMarks == nil {
		p.pieceMarks = map[string]string{}
	}
	p.pieceMarks[id] = kind
}

// pieceAttr is the attribute of a block that holds pieces of a listing's frame.
func (p *Paper) pieceAttr(id string) string {
	kind, ok := p.pieceMarks[id]
	switch {
	case !ok:
		return ""
	case kind == "":
		return " data-frame-pieces"
	default:
		return ` data-frame-pieces="` + kind + `"`
	}
}

// codeFrameAttr is the frame of a listing: its sides, and its strength and colour where they are not a page's usual ones.
func (p *Paper) codeFrameAttr(id string) (attr, style string) {
	frame := p.framed[id]
	if frame == nil {
		return "", ""
	}
	width, height, _ := ruleSize(frame.rule)
	look := slices.DeleteFunc([]string{"top", "left", "right", "bottom"}, func(side string) bool { return !frame.has[side] })
	switch strength := min(width, height); {
	case frame.double:
		look = append(look, "double")
	case frame.outer && frame.shadow == "":
		look = append(look, "outlined")
	case strength > 1.5*usualRuleSP:
		style = "--frame-rule:" + htmlkit.Pixels(strength) + "px;"
	}
	if frame.rule.Color != nil {
		style += "--frame-color:" + p.inkColor(*frame.rule.Color) + ";"
	}
	if frame.shadow != "" {
		look, style = append(look, "shadow"), style+"--frame-shadow:"+p.inkColor(frame.shadow)+";"
	}
	return ` data-code-frame="` + strings.Join(look, " ") + `"`, style
}

// onlyPieces marks a block that holds nothing but pieces of a frame.
const onlyPieces = ` data-frame-pieces="only"`

// usualRuleSP is the strength of TeX's rules, .4pt.
const usualRuleSP = 26214
