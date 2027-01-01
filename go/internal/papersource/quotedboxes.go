package papersource

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// beamer sets a quotation in a colour box. Behind words without an empty line the box is a part of their paragraph: its words stood in the
// middle of the paragraph's (decision 268). Here such a paragraph is parted at the quotation.
//
// TeX tells where the box is. The flow items of the paragraph are those of all that stands in it, one for each glyph; the page prints the
// glyphs in order, each with the number of the paragraph or box it was set in. So the items are read beside the print, and the quotation
// stands in the items where it stands in the print.

// quotedRun is a quoted paragraph in the flow items of another one: its first and last, and the quotations it stands in.
type quotedRun struct {
	first, last int64
	open        []int64
	paragraph   int64 // 0 for a display between two
}

// printedGlyphs are glyphs of one paragraph printed one behind the other; the paragraph is 0 for those of a box in a line.
type printedGlyphs struct {
	paragraph, count int64
	first            bool   // the paragraph begins with them
	text             []rune // a letter for each of them, nil where TeX tells no such text
}

// boxPlaces reads the records for the quoted paragraphs that may stand in another one.
type boxPlaces struct {
	quotations map[int64][]int64
	items      map[int64][]OwnerFlowItem
	taken      map[int64]bool   // the quoted paragraphs found in another one
	paragraphs map[int64]int64  // the paragraph by the number its glyphs carry
	texts      map[int64][]rune // by the same number
	print      []printedGlyphs
	order      []int64          // the paragraphs as TeX finished them
	places     map[int64][2]int // of each paragraph in the print: its first glyphs and its last
}

// quotedRuns are the quoted paragraphs in each paragraph that is not quoted itself.
func quotedRuns(records []OwnerStreamRecord, quotations map[int64][]int64) map[int64][]quotedRun {
	runs := map[int64][]quotedRun{}
	if len(quotations) == 0 {
		return runs
	}
	p := &boxPlaces{quotations: quotations, items: map[int64][]OwnerFlowItem{}, paragraphs: map[int64]int64{}, taken: map[int64]bool{},
		texts: map[int64][]rune{}, places: map[int64][2]int{}}
	for at, outer := range p.read(records) {
		if len(quotations[outer]) > 0 {
			continue
		}
		found := p.runsIn(outer)
		if _, printed := p.places[outer]; !printed {
			found = p.runsAmong(outer, at, runs)
		}
		if len(found) > 0 {
			runs[outer] = found
			for _, run := range found {
				p.taken[run.paragraph] = true
			}
		}
	}
	return runs
}

// read reads the records and gives the paragraphs as TeX finished them, the inner ones first.
func (p *boxPlaces) read(records []OwnerStreamRecord) []int64 {
	var set int64 // the paragraph whose number comes next
	seen := map[[2]int64]bool{}
	for _, record := range records {
		switch record.Kind {
		case "flow_candidate":
			if set = 0; record.Group == "paragraph" {
				set, p.items[record.Owner] = record.Owner, record.Items
				p.order = append(p.order, set)
			}
		case candidateRecord:
			if set != 0 {
				p.paragraphs[record.Owner] = set
			}
			set = 0
			if text := solid(record.Name); int64(len(text)) == record.Last {
				p.texts[record.Owner] = text
			}
		case occurrenceRecord:
			// The slides of one frame print the same glyphs again.
			if key := [2]int64{record.Owner, record.First}; !seen[key] {
				seen[key] = true
				p.prints(record)
			}
		}
	}
	return p.order
}

func (p *boxPlaces) prints(record OwnerStreamRecord) {
	paragraph, at := p.paragraphs[record.Owner], len(p.print)
	var text []rune
	if all := p.texts[record.Owner]; record.First > 0 && record.Last <= int64(len(all)) {
		text = all[record.First-1 : record.Last]
	}
	p.print = append(p.print, printedGlyphs{paragraph, record.Last - record.First + 1, record.First == 1, text})
	if paragraph == 0 {
		return
	}
	place, printed := p.places[paragraph]
	if !printed {
		place[0] = at
	}
	place[1] = at
	p.places[paragraph] = place
}

// runsIn are the flow items of a paragraph that are those of the quoted ones printed in it, nil where the print tells of more than one way.
func (p *boxPlaces) runsIn(outer int64) []quotedRun {
	place, printed := p.places[outer]
	quoted := func(glyphs printedGlyphs) bool { return len(p.quotations[glyphs.paragraph]) > 0 }
	if !printed || !slices.ContainsFunc(p.print[max(0, place[0]-mostBoxes):min(len(p.print), place[1]+mostBoxes)], quoted) {
		return nil
	}
	reading := newPrintReading(p, outer, place[1])
	ways := reading.all(place[0])
	if len(ways) == 0 { // a box is not among the items
		reading.skips, reading.known = true, map[[2]int][][]quotedRun{}
		ways = reading.all(place[0])
	}
	if len(ways) != 1 {
		return nil
	}
	return withDisplays(ways[0], p.items[outer])
}

// withDisplays adds what stands between two paragraphs of one quotation without a glyph of text, a display.
func withDisplays(runs []quotedRun, items []OwnerFlowItem) []quotedRun {
	var out []quotedRun
	for i, run := range runs {
		if i > 0 {
			last := runs[i-1]
			if last.last+1 < run.first && slices.Equal(last.open, run.open) && glyphsOf(items[last.last:run.first-1]) == 0 {
				out = append(out, quotedRun{last.last + 1, run.first - 1, run.open, 0})
			}
		}
		out = append(out, run)
	}
	return out
}

// printReading reads the print beside the items of one paragraph. The paragraph's own glyphs are all among the items; those of a box are, or
// are not (a list keeps its own).
type printReading struct {
	*boxPlaces
	outer   int64
	last    int // the paragraph's last glyphs in the print
	items   []OwnerFlowItem
	letters []rune // of the items' glyphs, 0 for one of several letters
	behind  []int  // the item behind so many glyphs
	skips   bool   // a box may be left out
	known   map[[2]int][][]quotedRun
}

func newPrintReading(p *boxPlaces, outer int64, last int) *printReading {
	r := &printReading{boxPlaces: p, outer: outer, last: last, items: p.items[outer], behind: []int{0}, known: map[[2]int][][]quotedRun{}}
	for at, item := range r.items {
		text := []rune(item.Text)
		if !isLetter(item) {
			continue
		}
		if !item.HasNoteMark && len(text) != 1 {
			text = []rune{0}
		}
		for _, char := range text {
			r.letters = append(r.letters, char)
			r.behind = append(r.behind, at+1)
		}
	}
	return r
}

// all are the ways to read the items from the paragraph's first glyphs on, or from a box before them.
func (r *printReading) all(first int) [][]quotedRun {
	var ways [][]quotedRun
	for from := first; from >= max(0, first-mostBoxes); from-- {
		ways = addWays(ways, r.taken(from, 0))
	}
	return ways
}

// ways are the quoted runs of the items behind so many glyphs, read from a place in the print on: none, one, or two that differ.
func (r *printReading) ways(at, glyphs int) [][]quotedRun {
	if at > r.last && glyphs == len(r.letters) {
		return [][]quotedRun{nil}
	}
	if at == min(len(r.print), r.last+mostBoxes) {
		return nil
	}
	key := [2]int{at, glyphs}
	if known, ok := r.known[key]; ok {
		return known
	}
	ways := r.taken(at, glyphs)
	if r.skips && r.print[at].paragraph != r.outer {
		ways = addWays(slices.Clone(ways), r.ways(at+1, glyphs))
	}
	r.known[key] = ways
	return ways
}

// taken are the ways in which the next glyphs of the print are those of the items.
func (r *printReading) taken(at, glyphs int) [][]quotedRun {
	next := r.print[at]
	end := glyphs + int(next.count)
	if end > len(r.letters) {
		return nil
	}
	for i, char := range next.text {
		if letter := r.letters[glyphs+i]; letter != 0 && char != letter && (unicode.IsLetter(char) || unicode.IsLetter(letter)) {
			return nil
		}
	}
	rest := r.ways(at+1, end)
	open := r.quotations[next.paragraph]
	if !next.first || len(open) == 0 || len(rest) == 0 {
		return rest
	}
	run, found := r.runAt(at, glyphs, open)
	if !found {
		return nil
	}
	var ways [][]quotedRun
	for _, way := range rest {
		for len(way) > 0 && way[0].first <= run.last {
			way = way[1:] // a quotation in the quoted paragraph
		}
		ways = addWays(ways, [][]quotedRun{append([]quotedRun{run}, way...)})
	}
	return ways
}

// runAt is the run of a quoted paragraph whose first own glyphs are the next of the print; it may begin with boxes printed before them.
func (r *printReading) runAt(at, glyphs int, open []int64) (quotedRun, bool) {
	place, inner := at, r.boxPlaces.items[r.print[at].paragraph]
	for {
		for start := r.behind[glyphs]; start < len(r.items); start++ {
			if beginsWith(r.items[start:], inner) {
				return quotedRun{int64(start + 1), int64(start + len(inner)), open, r.print[place].paragraph}, true
			}
			if isLetter(r.items[start]) {
				break
			}
		}
		if at--; at < 0 || r.print[at].paragraph != 0 || r.print[at].count > int64(glyphs) {
			return quotedRun{}, false
		}
		glyphs -= int(r.print[at].count)
	}
}

// addWays adds the ways that are not among them, up to two.
func addWays(ways, more [][]quotedRun) [][]quotedRun {
	for _, way := range more {
		same := func(other []quotedRun) bool { return slices.EqualFunc(way, other, sameRun) }
		if len(ways) < 2 && !slices.ContainsFunc(ways, same) {
			ways = append(ways, way)
		}
	}
	return ways
}

func sameRun(a, b quotedRun) bool { return a.first == b.first && a.last == b.last }

// mostBoxes is how many boxes are looked for on either side of a paragraph's own glyphs.
const mostBoxes = 100

// runsAmong are the quoted runs of a paragraph without a glyph of its own (a small page alone in it): its items are those of the paragraphs
// set last before it, end to end.
func (p *boxPlaces) runsAmong(outer int64, at int, known map[int64][]quotedRun) []quotedRun {
	var runs []quotedRun
	items := p.items[outer]
	for _, one := range slices.Backward(p.order[max(0, at-mostBoxes):at]) {
		if p.taken[one] {
			continue
		}
		inner := p.items[one]
		end := len(items)
		for end > 0 && !endsWith(items[:end], inner) && glyphsOf(items[end-1:end]) == 0 {
			end--
		}
		if !endsWith(items[:end], inner) {
			continue // it stands in one of those already found
		}
		start := int64(end - len(inner))
		own := known[one]
		if open := p.quotations[one]; len(open) > 0 {
			own = []quotedRun{{1, int64(len(inner)), open, one}}
		}
		for _, run := range slices.Backward(own) {
			runs = append(runs, quotedRun{start + run.first, start + run.last, run.open, run.paragraph})
		}
		items = items[:start]
	}
	if glyphsOf(items) > 0 {
		return nil
	}
	slices.Reverse(runs)
	return runs
}

// glyphsOf counts the items that are glyphs of text; the mark of a note is one item of one glyph or more.
func glyphsOf(items []OwnerFlowItem) int64 {
	count := int64(0)
	for _, item := range items {
		switch {
		case item.HasNoteMark:
			count += int64(utf8.RuneCountInString(item.Text))
		case item.Type == "text":
			count++
		}
	}
	return count
}

// isLetter tells whether an item prints text; so does the mark of a note.
func isLetter(item OwnerFlowItem) bool { return item.Type == "text" || item.HasNoteMark }

func beginsWith(items, inner []OwnerFlowItem) bool {
	same := func(a, b OwnerFlowItem) bool {
		return a.Type == b.Type && a.Text == b.Text && a.Symbol == b.Symbol && a.Formula == b.Formula && a.Position == b.Position
	}
	return len(inner) > 0 && len(inner) <= len(items) && slices.EqualFunc(items[:len(inner)], inner, same)
}

func endsWith(items, inner []OwnerFlowItem) bool {
	return len(inner) <= len(items) && beginsWith(items[len(items)-len(inner):], inner)
}

// splitQuoted parts each paragraph that holds quoted ones.
func (s *Source) splitQuoted(document *paperdoc.Document) {
	hints := s.ownerHints.quotations
	if len(hints.boxed) == 0 {
		return
	}
	for _, id := range treeOrder(document) {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		var children []string
		for at, child := range node.Children {
			parts := s.partQuoted(document, document.Nodes[child], hints)
			if len(parts) > 1 && children == nil {
				children = slices.Clone(node.Children[:at])
			}
			if children != nil {
				children = append(children, parts...)
			}
		}
		if children != nil {
			node.Children = children
		}
	}
}

// partQuoted are the paragraphs a paragraph is parted into, itself alone where its text is not that of its flow items.
func (s *Source) partQuoted(document *paperdoc.Document, node *paperdoc.Node, hints quotationHints) []string {
	whole := []string{node.ID}
	flow := flowOf(node)
	if node.Type != "paragraph" || len(flow) != 1 || node.Semantics != nil {
		return whole
	}
	owner, from, to := flow[0][0], flow[0][1], flow[0][2]
	if len(hints.boxed[owner]) == 0 || to > int64(len(hints.items[owner])) {
		return whole
	}
	items := hints.items[owner][:to]
	if string(textLetters(node.Content)) != string(itemLetters(items[from-1:])) {
		return whole
	}
	var starts []int64 // the flow items the later parts begin with
	for _, run := range hints.boxed[owner] {
		for _, start := range []int64{run.first, run.last + 1} {
			if start > from && start <= to && !slices.Contains(starts, start) {
				starts = append(starts, start)
			}
		}
	}
	type cut struct {
		part, behind []*paperdoc.Span
		start        int64
	}
	rest, cuts := node.Content, []cut{}
	for _, start := range starts {
		part, behind, ok := cutBehind(rest, items[from-1:start-1], items[start-1:])
		if !ok {
			return whole
		}
		cuts = append(cuts, cut{part, behind, start})
		rest, from = behind, start
	}
	ids, own := whole, node
	for _, one := range cuts {
		next := s.splitParagraph(document, own, one.behind, reading.SlotKey{Owner: owner, Slot: one.start})
		own.Content = trimBlank(one.part)
		own, ids = next, append(ids, next.ID)
	}
	own.Content = trimBlank(rest)
	return ids
}

// itemLetters are the letters of the text among flow items, the marks of notes with them.
func itemLetters(items []OwnerFlowItem) []rune {
	var letters []rune
	for _, item := range items {
		if isLetter(item) {
			letters = append(letters, solid(item.Text)...)
		}
	}
	return letters
}

func textLetters(content []*paperdoc.Span) []rune {
	var letters []rune
	for _, span := range content {
		letters = append(letters, quotedLetters(span)...)
	}
	return letters
}

// quotedLetters are the letters of a text or of a note's mark.
func quotedLetters(span *paperdoc.Span) []rune {
	if (span.Type == "text" || span.Type == "note_reference") && span.Text != nil {
		return solid(*span.Text)
	}
	return nil
}

func solid(text string) []rune {
	return slices.DeleteFunc([]rune(text), unicode.IsSpace)
}

// cutBehind cuts the content of a paragraph where its flow items are cut. A formula at the cut goes with the items on its side; with
// one on both sides nothing tells them apart, and it refuses.
func cutBehind(content []*paperdoc.Span, before, behind []OwnerFlowItem) (part, rest []*paperdoc.Span, ok bool) {
	letters := len(itemLetters(before))
	things := func(items []OwnerFlowItem) bool { return len(items) > 0 && !isLetter(items[0]) }
	last := things(before[max(0, len(before)-1):])
	if last && things(behind) {
		return nil, nil, false
	}
	for at, span := range content {
		own := len(quotedLetters(span))
		switch {
		case letters == 0 && (own > 0 || !last && !blankSpan(span)):
			return slices.Clone(content[:at]), slices.Clone(content[at:]), true
		case own <= letters:
			letters -= own
		case span.Type != "text":
			return nil, nil, false
		default:
			head, tail := cutSpan(span, letters)
			return append(slices.Clone(content[:at]), head), append([]*paperdoc.Span{tail}, content[at+1:]...), true
		}
	}
	return content, nil, letters == 0
}

// cutSpan cuts a text behind so many letters, fewer than it has.
func cutSpan(span *paperdoc.Span, letters int) (head, tail *paperdoc.Span) {
	for index, char := range *span.Text {
		if !unicode.IsSpace(char) {
			letters--
		}
		if letters < 0 {
			return copyTextSpan(span, (*span.Text)[:index]), copyTextSpan(span, (*span.Text)[index:])
		}
	}
	return span, span
}

// trimBlank takes the spaces off the ends of a part.
func trimBlank(content []*paperdoc.Span) []*paperdoc.Span {
	for len(content) > 0 && blankSpan(content[0]) {
		content = content[1:]
	}
	for len(content) > 0 && blankSpan(content[len(content)-1]) {
		content = content[:len(content)-1]
	}
	if len(content) == 0 {
		return content
	}
	content = slices.Clone(content)
	last := len(content) - 1
	if span := content[0]; span.Type == "text" && span.Text != nil {
		content[0] = copyTextSpan(span, strings.TrimLeftFunc(*span.Text, unicode.IsSpace))
	}
	if span := content[last]; span.Type == "text" && span.Text != nil {
		content[last] = copyTextSpan(span, strings.TrimRightFunc(*span.Text, unicode.IsSpace))
	}
	return content
}
