package papersource

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Where a class ends a line of a centred paragraph itself, as amsart does for the \\ in its titles and authors (\linebreak, papers/0144), nothing in
// the text tells: the printed line ends though the next word has room on it.

const (
	// formulaMark stands for a formula in the text of a line.
	formulaMark = "\x00"
	// wordRoom is more, in bp, than the space between two words.
	wordRoom    = 8
	addedHyphen = 2
)

// wordsOfLine is what a typeset line says, without its spaces, where its first word ends and whether TeX added a hyphen to it.
type wordsOfLine struct {
	text      strings.Builder
	firstWord float64
	formula   int64
	hyphen    bool
	// begun: a glyph is read; mark: the first one is of a formula, as the raised number before an institute.
	begun, mark bool
	// own is where the glyphs outside pictures stand: the first row of a diagram is on the line of its number.
	own reading.Extent
	// size is the size of the largest letters outside formulas and pictures, in sp.
	size int64
}

func (l *wordsOfLine) glyph(page glyphMapPage, at int, left, right float64) {
	g := page.Glyphs
	if !l.begun {
		l.begun, l.mark = true, g.Formula[at] > 0
	}
	if at >= len(g.Picture) || g.Picture[at] == 0 {
		l.widen(left, right)
		if g.Formula[at] == 0 {
			l.size = max(l.size, page.Fonts[strconv.FormatInt(g.Font[at], 10)].Size)
		}
	}
	switch {
	case g.Formula[at] > 0:
		if g.Formula[at] != l.formula {
			l.text.WriteString(formulaMark)
		}
	case g.Flags[at]&addedHyphen != 0:
		l.hyphen = true
	default:
		l.text.WriteString(nonSpaceText(g.Text[at]))
	}
	l.formula = g.Formula[at]
	if l.firstWord == 0 && g.Flags[at]&wordBoundary != 0 {
		l.firstWord = right
	}
}

// widen takes one more glyph into the words outside pictures.
func (l *wordsOfLine) widen(left, right float64) {
	if l.own == (reading.Extent{}) {
		l.own = reading.Extent{Left: left, Right: right}
	}
	l.own = reading.Extent{Left: min(l.own.Left, left), Right: max(l.own.Right, right)}
}

func appended(texts map[string][]*wordsOfLine, node string, line *wordsOfLine) map[string][]*wordsOfLine {
	if texts == nil {
		texts = map[string][]*wordsOfLine{}
	}
	texts[node] = append(texts[node], line)
	return texts
}

// forcedBreaks are the places, counted in letters, at which a line of a centred paragraph ends with room for the next word in the column. Where
// every line behind such a place opens with a mark, as in a list of numbered institutes, another line that does so opens an entry too, though
// the line before it is full.
func forcedBreaks(lines []reading.Extent, texts []*wordsOfLine, width float64) (string, []int) {
	var all strings.Builder
	var places, full []int
	marked := true
	for index, line := range texts {
		if line.hyphen {
			return "", nil
		}
		all.WriteString(line.text.String())
		if index+1 == len(texts) {
			break
		}
		next := lines[index+1]
		word := next.Right - next.Left
		if texts[index+1].firstWord > 0 {
			word = texts[index+1].firstWord - next.Left
		}
		at := utf8.RuneCountInString(all.String())
		if lines[index].Right-lines[index].Left+word+wordRoom < width {
			places, marked = append(places, at), marked && texts[index+1].mark
		} else if texts[index+1].mark {
			full = append(full, at)
		}
	}
	if marked && len(places) >= listedLines {
		places = append(places, full...)
		slices.Sort(places)
	}
	return all.String(), places
}

// breakCentred sets the line breaks of a paragraph whose text is the printed one.
func breakCentred(node *paperdoc.Node, texts []*wordsOfLine, lines, columns []reading.Extent) {
	column := reading.Tightest(lines, columns)
	printed, places := forcedBreaks(lines, texts, column.Right-column.Left)
	breakAt(node, printed, places)
}

// listedLines is the least number of lines that end with room for the next word in a paragraph that is a list.
const listedLines = 3

// breakListed sets the line breaks of a paragraph that lists something line by line, each line ended by \linebreak (the institutes of a
// collaboration, papers/0121): at least half of its lines end with room for the next word, and all begin at one place. A third of
// them end with that room in the longest line too: a ragged text of a smaller width than the column's, as an abstract in IEEEtran's compsoc
// format, has room in the column behind every line, but its next word never fitted (papers3/0776). Lines that all but the last end at one place too fill a measure of
// their own, as those of a narrower abstract do.
func breakListed(node *paperdoc.Node, texts []*wordsOfLine, lines, columns []reading.Extent) {
	if len(lines) <= listedLines {
		return
	}
	column, ragged, longest := reading.Tightest(lines, columns), false, lines[0].Right
	for at, line := range lines[1:] {
		if math.Abs(line.Left-lines[1].Left) > 1 {
			return
		}
		longest = max(longest, line.Right)
		ragged = ragged || at+2 < len(lines) && math.Abs(line.Right-lines[0].Right) > 1
	}
	if !ragged {
		return
	}
	_, early := forcedBreaks(lines, texts, longest-lines[1].Left)
	printed, places := forcedBreaks(lines, texts, column.Right-lines[1].Left)
	if len(places) >= listedLines && 2*len(places) >= len(lines) && 3*len(early) >= len(lines) {
		breakAt(node, printed, places)
	}
}

// otherSize is how many times larger the letters of one of two lines are when the lines are not of one text.
const otherSize = 1.1

// breakResized ends a line of a paragraph that is not centred where the next line is in letters of another size and its first word had
// room: the names of the authors and, under them in smaller letters, their institute (papers/0069). Text that runs on fills its lines. What begins
// behind the end of the line before stands beside it: the remark after a tall fraction, whose last letters are small and low (papers3/0643).
func breakResized(node *paperdoc.Node, texts []*wordsOfLine, lines, columns []reading.Extent) {
	if len(lines) < 2 || len(texts) != len(lines) {
		return
	}
	column := reading.Tightest(lines, columns)
	printed, places := forcedBreaks(lines, texts, column.Right-lines[0].Left)
	letters, at := 0, []int{}
	for index, line := range texts[:len(texts)-1] {
		letters += utf8.RuneCountInString(line.text.String())
		large, small := float64(max(line.size, texts[index+1].size)), float64(min(line.size, texts[index+1].size))
		if small > 0 && large >= otherSize*small && lines[index+1].Left < lines[index].Right && slices.Contains(places, letters) {
			at = append(at, letters)
		}
	}
	breakAt(node, printed, at)
}

// breakAt ends a line at each place of a paragraph, counted in letters, when it prints that text.
func breakAt(node *paperdoc.Node, printed string, places []int) {
	if len(places) == 0 || contentText(node.Content) != printed {
		return
	}
	var content []*paperdoc.Span
	count := 0
	for _, span := range node.Content {
		if span.LineBreak {
			return
		}
		size := utf8.RuneCountInString(spanLetters(span))
		for len(places) > 0 && places[0] > count && places[0] < count+size {
			if span.Type != "text" {
				return
			}
			head, tail := splitLetters(span, places[0]-count)
			content = append(content, head, lineEndSpan())
			size -= places[0] - count
			count, span, places = places[0], tail, places[1:]
		}
		count += size
		content = append(content, withoutLeadingSpace(content, span))
		if len(places) > 0 && places[0] == count && size > 0 {
			content, places = append(content, lineEndSpan()), places[1:]
		}
	}
	node.Content = content
}

// withoutLeadingSpace is a span of words without the space it begins with, when it begins a line: the page would show the space.
func withoutLeadingSpace(before []*paperdoc.Span, span *paperdoc.Span) *paperdoc.Span {
	if len(before) == 0 || !before[len(before)-1].LineBreak || span.Type != "text" || span.Text == nil {
		return span
	}
	words := strings.TrimLeftFunc(*span.Text, unicode.IsSpace)
	if words == "" || words == *span.Text {
		return span
	}
	copied := *span
	copied.Text = &words
	return &copied
}

func lineEndSpan() *paperdoc.Span {
	return &paperdoc.Span{Type: "text", Text: new(" "), LineBreak: true}
}

func contentText(content []*paperdoc.Span) string {
	var all strings.Builder
	for _, span := range content {
		all.WriteString(spanLetters(span))
	}
	return all.String()
}

func spanLetters(span *paperdoc.Span) string {
	switch {
	case span.Type == "math":
		return formulaMark
	case span.Text == nil:
		return ""
	}
	return nonSpaceText(*span.Text)
}

// splitLetters parts a span after so many letters; the space there goes, for the line ends.
func splitLetters(span *paperdoc.Span, letters int) (*paperdoc.Span, *paperdoc.Span) {
	head, tail := *span, *span
	for at, char := range *span.Text {
		if unicode.IsSpace(char) {
			continue
		}
		if letters == 0 {
			head.Text, tail.Text = new(strings.TrimRightFunc((*span.Text)[:at], unicode.IsSpace)), new((*span.Text)[at:])
			break
		}
		letters--
	}
	return &head, &tail
}
