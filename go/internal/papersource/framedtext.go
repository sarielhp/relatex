package papersource

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/nativetrace"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// An \fbox around a minipage of text (the head of a manuscript in aa.cls, papers4/1116): TeX ships the text of the box before the line that
// holds the box, so the document has the text as one paragraph and the four rules, with nothing between them, as the next. Where the rules
// were printed tells that the text stands inside them.
//
// Without the color packages LaTeX itself draws the \fbox, and the upright rules, as high as the line they stand in, are none of the text's
// (papers4/0999): the paragraph of the text ends in the rule below it, and the rule above it is a paragraph of its own before it.

// framePlace is the rounding of a rule's place, in bp.
const framePlace = 0.5

// textFrame is a paragraph with a frame of its own: the paragraph, the one that holds its rules, or only the one above it (above), and the
// frame's size in bp.
type textFrame struct {
	text, rules   *paperdoc.Node
	above         bool
	width, height float64
	page          int
}

// frameText puts the rules of a frame around the paragraph they were printed around. It returns the room inside each frame.
func (s *Source) frameText(document *paperdoc.Document, reader *lineReader) map[string]reading.Extent {
	frames := slices.Concat(framesAfterText(document, reader.places), framesOverText(document, reader.places))
	tails := frameTails(document, reader.places)
	if len(frames) == 0 && len(tails) == 0 {
		return nil
	}
	pages := make([]int, 0, len(frames)+len(tails))
	for _, frame := range frames {
		pages = append(pages, frame.page)
	}
	for _, tail := range tails {
		pages = append(pages, tail.page)
	}
	slices.Sort(pages)
	trace := s.tracePages(slices.Compact(pages))
	printed, upright := parseTraceHorizontalRules(trace), parseTraceUprightRules(trace)
	s.keepFrameStarts(document, reader, tails, printed, upright)
	rooms, removed := map[string]reading.Extent{}, map[string]bool{}
	for _, frame := range frames {
		places := reader.places[frame.text.ID]
		frame.measure(printed[frame.page], upright[frame.page])
		left, around := frame.around(printed[frame.page], places[0].base, places[len(places)-1].base)
		if !around {
			continue
		}
		edge := frameEdge(document.PageGeometry)
		rooms[frame.text.ID] = reading.Extent{Left: left + edge, Right: left + frame.width - edge}
		frame.join()
		s.joined(frame.rules.ID, frame.text.ID)
		for _, run := range flowOf(frame.rules) {
			s.moveFlowItems(nodeInspectionKey(frame.rules), nodeInspectionKey(frame.text), reading.SlotKey{Owner: run[0], Slot: run[1]})
		}
		removed[frame.rules.ID] = true
		delete(document.Nodes, frame.rules.ID)
	}
	drop := func(id string) bool { return removed[id] }
	for _, node := range document.Nodes {
		if node != nil && len(removed) > 0 {
			node.Children = slices.DeleteFunc(node.Children, drop)
		}
	}
	document.BlockOrder = slices.DeleteFunc(document.BlockOrder, drop)
	document.MainBlockOrder = slices.DeleteFunc(document.MainBlockOrder, drop)
	return rooms
}

// framesAfterText are the paragraphs of nothing but the four rules of a frame that follow a paragraph printed on one page.
func framesAfterText(document *paperdoc.Document, places map[string][]linePlace) []textFrame {
	var frames []textFrame
	for _, parent := range document.Nodes {
		if parent == nil {
			continue
		}
		for at := 1; at < len(parent.Children); at++ {
			text, rules := document.Nodes[parent.Children[at-1]], document.Nodes[parent.Children[at]]
			if text == nil || text.Type != "paragraph" || holdsTable(text) || slices.ContainsFunc(text.Content, isRule) {
				continue
			}
			lines := places[text.ID]
			size, empty := emptyFrame(rules)
			if empty && len(lines) > 0 && lines[0].page == lines[len(lines)-1].page {
				frames = append(frames, textFrame{text: text, rules: rules, page: lines[0].page,
					width: bigPoints(size.across), height: bigPoints(size.upright)})
			}
		}
	}
	return frames
}

// framesOverText are the paragraphs printed on one page that end in a rule, the only one they hold, behind a paragraph of nothing but a
// rule of the same size.
func framesOverText(document *paperdoc.Document, places map[string][]linePlace) []textFrame {
	var frames []textFrame
	for _, parent := range document.Nodes {
		if parent == nil {
			continue
		}
		for at := 1; at < len(parent.Children); at++ {
			rules, text := document.Nodes[parent.Children[at-1]], document.Nodes[parent.Children[at]]
			lines := places[parent.Children[at]]
			if len(lines) == 0 || lines[0].page != lines[len(lines)-1].page || holdsTable(text) {
				continue
			}
			if over, under := marks(rules), marks(text); len(over) == 1 && len(under) > 1 &&
				isRuleAcross(rules.Content[over[0]]) && isRuleAcross(text.Content[under[len(under)-1]]) &&
				sameSize(rules.Content[over[0]], text.Content[under[len(under)-1]]) && !slices.ContainsFunc(text.Content[:under[len(under)-1]], isRule) {
				frames = append(frames, textFrame{text: text, rules: rules, above: true, page: lines[0].page,
					width: bigPoints(*rules.Content[over[0]].WidthSP)})
			}
		}
	}
	return frames
}

func isRuleAcross(span *paperdoc.Span) bool {
	return isRule(span) && span.WidthSP != nil && span.HeightSP != nil && *span.WidthSP >= 10*max(*span.HeightSP, 1)
}

func sameSize(one, other *paperdoc.Span) bool {
	return *one.WidthSP == *other.WidthSP && *one.HeightSP == *other.HeightSP
}

// measure reads the height of a frame whose upright rules TeX does not name from the print: two of them, one at each end of a rule across.
// It stays 0, the height of no frame, without them.
func (f *textFrame) measure(printed, upright []pdfHorizRule) {
	if !f.above {
		return
	}
	for _, rule := range printed {
		beside := func(edge float64, side func(pdfHorizRule) float64) func(pdfHorizRule) bool {
			return func(line pdfHorizRule) bool {
				return math.Abs(side(line)-edge) <= framePlace && math.Abs(line.top-rule.bottom) <= framePlace
			}
		}
		if math.Abs(rule.right-rule.left-f.width) > framePlace {
			continue
		}
		left := slices.IndexFunc(upright, beside(rule.left, func(line pdfHorizRule) float64 { return line.left }))
		if left >= 0 && slices.ContainsFunc(upright, beside(rule.right, func(line pdfHorizRule) float64 { return line.right })) {
			f.height = upright[left].bottom - upright[left].top
			return
		}
	}
}

func isRule(span *paperdoc.Span) bool { return span.Type == "rule" }

// emptyFrame is the size of the frame that a paragraph of its four rules alone draws.
func emptyFrame(node *paperdoc.Node) (frameEnd, bool) {
	at := marks(node)
	size, opens := openingFrame(node)
	if !opens || len(at) != 4 {
		return size, false
	}
	across, upright, closes := rulePair(node.Content[at[3]], node.Content[at[2]])
	return size, closes && size == frameEnd{across, upright}
}

// around is whether the frame is printed around lines from the baseline first to the baseline last: two rules of its width, one over the
// other as far apart as it is high, one above the lines and one below them. It returns the frame's left side.
func (f *textFrame) around(printed []pdfHorizRule, first, last float64) (float64, bool) {
	over, around := f.over(printed, first, last)
	return over.left, around
}

// over is the upper rule of a frame printed around lines.
func (f *textFrame) over(printed []pdfHorizRule, first, last float64) (pdfHorizRule, bool) {
	if f.height <= 0 {
		return pdfHorizRule{}, false
	}
	wide := func(rule pdfHorizRule) bool { return math.Abs(rule.right-rule.left-f.width) <= framePlace }
	for _, above := range printed {
		if !wide(above) || above.top >= first || above.top+f.height <= last {
			continue
		}
		if slices.ContainsFunc(printed, func(below pdfHorizRule) bool {
			return wide(below) && math.Abs(below.left-above.left) <= framePlace && math.Abs(below.top-above.bottom-f.height) <= framePlace
		}) {
			return above, true
		}
	}
	return pdfHorizRule{}, false
}

// join puts the rules above the text before it and those below it behind it.
func (f *textFrame) join() {
	nodes, before := []*paperdoc.Node{f.text, f.rules}, len(f.text.Content)
	if f.above {
		nodes = []*paperdoc.Node{f.rules, f.text}
		f.text.Content = slices.Concat(f.rules.Content, f.text.Content)
		moveTitle(f.text, len(f.text.Content)-before)
	} else {
		at := marks(f.rules)
		moveTitle(f.text, at[1]+1-at[0])
		f.text.Content = slices.Concat(f.rules.Content[at[0]:at[1]+1], f.text.Content, f.rules.Content[at[2]:])
	}
	f.text.Align = nil
	runs := []any{}
	for _, node := range nodes {
		for _, run := range flowOf(node) {
			runs = append(runs, []any{run[0], run[1], run[2]})
		}
	}
	f.text.Extra = withFlow(f.text.Extra, nodeInspectionKey(f.text), runs)
}

// moveTitle counts the spans put before the title a paragraph opens with (\paragraph in a box) among those of the title, which are its first.
func moveTitle(node *paperdoc.Node, spans int) {
	if node.Semantics != nil && node.Semantics.TitleSpans != nil && *node.Semantics.TitleSpans > 0 {
		count := *node.Semantics.TitleSpans + int64(spans)
		node.Semantics.TitleSpans = &count
	}
}

// frameEdge is how far the text of a frame stands inside it: the rule and \fboxsep.
func frameEdge(geometry *paperdoc.PageGeometry) float64 {
	edge := int64(0)
	if geometry != nil && geometry.FBoxRuleSP != nil && geometry.FBoxSepSP != nil {
		edge = *geometry.FBoxRuleSP + *geometry.FBoxSepSP
	}
	return bigPoints(edge)
}

// breakFramed ends the lines of a framed paragraph that TeX was told to end: the next word had room on the line, or the line is stretched
// at one place (\hfill), which a line broken between words is not.
func breakFramed(node *paperdoc.Node, lines []flushLine, texts []*wordsOfLine, room reading.Extent) {
	if len(lines) != len(texts) || len(lines) < 2 {
		return
	}
	extents := make([]reading.Extent, len(lines))
	for at, line := range lines {
		extents[at] = reading.Extent{Left: line.left, Right: line.right}
	}
	printed, places := forcedBreaks(extents, texts, room.Right-room.Left)
	letters := 0
	for at, line := range lines[:len(lines)-1] {
		letters += utf8.RuneCountInString(texts[at].text.String())
		if _, stretched := detectFlushSplit(line, lines, false, []reading.Extent{room}); stretched && !slices.Contains(places, letters) {
			places = append(places, letters)
		}
	}
	slices.Sort(places)
	breakAt(node, printed, places)
}

// parseTraceUprightRules are the thin upright rules of a trace's pages, painted as a filled box or as one line.
func parseTraceUprightRules(data []byte) map[int][]pdfHorizRule {
	out := map[int][]pdfHorizRule{}
	root, err := nativetrace.ParseTree(data)
	if err != nil {
		return out
	}
	for _, page := range root.Descendants("page") {
		number, _ := strconv.Atoi(page.Attrs["number"])
		for _, path := range slices.Concat(page.Descendants("fill_path"), page.Descendants("stroke_path")) {
			if rule, ok := uprightRule(path); ok {
				out[number] = append(out[number], rule)
			}
		}
	}
	return out
}

func uprightRule(path *nativetrace.Node) (pdfHorizRule, bool) {
	matrix := nativetrace.Floats(path.Attrs["transform"])
	if len(matrix) < 6 {
		return pdfHorizRule{}, false
	}
	points, straight := pathPoints(path, matrix)
	if !straight || len(points) < 2 || len(points) > 5 {
		return pdfHorizRule{}, false
	}
	rule := pdfHorizRule{left: points[0][0], top: points[0][1], right: points[0][0], bottom: points[0][1]}
	for _, point := range points[1:] {
		rule.left, rule.right = min(rule.left, point[0]), max(rule.right, point[0])
		rule.top, rule.bottom = min(rule.top, point[1]), max(rule.bottom, point[1])
	}
	if path.Name == "stroke_path" {
		thickness, _ := strconv.ParseFloat(strings.TrimSpace(path.Attrs["linewidth"]), 64)
		half := float64(thickness * math.Hypot(matrix[0], matrix[1]) / 2)
		rule.left, rule.right = rule.left-half, rule.right+half
	}
	width, height := rule.right-rule.left, rule.bottom-rule.top
	return rule, width > 0 && width <= 3 && height >= 3*width
}
