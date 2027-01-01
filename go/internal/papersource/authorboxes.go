package papersource

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// IEEEtran sets each author of a conference paper in a \vtop{\halign} of its own (\IEEEauthorblockN, \and). TeX reads all of them as one
// paragraph, in which only the rows of a box end a line. Where the lines of the paragraph stand tells the boxes (papers3/0843, papers5/1411).

// sameMiddle is how far the middles of two lines of one centred box may be apart, in bp: a space at the start of a line moves its middle.
const sameMiddle = 5.0

// authorBoxes ends each box of a paragraph before the first section whose lines stand in boxes beside each other.
func (r *lineReader) authorBoxes(document *paperdoc.Document) {
	root := document.Nodes[document.Root]
	if root == nil {
		return
	}
	for _, id := range root.Children {
		node := document.Nodes[id]
		if node != nil && node.Type == "section" {
			return
		}
		if node == nil || node.Type != "paragraph" || holdsTable(node) {
			continue
		}
		if places := boxEnds(r.lines[id], r.places[id], r.texts[id]); len(places) > 0 && contentText(node.Content) == lettersOf(r.texts[id]) {
			centred := reading.Centred
			node.Content, node.Align = endBoxes(node.Content, places), &centred
		}
	}
}

func lettersOf(texts []*wordsOfLine) string {
	var all strings.Builder
	for _, line := range texts {
		all.WriteString(line.text.String())
	}
	return all.String()
}

// boxEnds are the places, counted in letters, at which a box of centred lines ends; none unless the boxes have several lines each, or stand
// beside each other and have so on average.
func boxEnds(lines []reading.Extent, places []linePlace, texts []*wordsOfLine) []int {
	if len(places) != len(lines) || len(texts) != len(lines) {
		return nil
	}
	var ends []int
	letters, first, beside, single := 0, 0, false, false
	for at := 1; at < len(lines); at++ {
		letters += utf8.RuneCountInString(texts[at-1].text.String())
		if texts[at-1].hyphen || places[at].page != places[0].page {
			return nil
		}
		if places[at].base > places[at-1].base && math.Abs(middle(lines[at])-middle(lines[at-1])) <= sameMiddle {
			continue
		}
		box := reading.Hull(lines[first:at])
		if places[at].base <= places[at-1].base {
			if lines[at].Left <= box.Right || sameWidth(lines[at-1], lines[at]) {
				return nil
			}
			beside = true
		}
		single = single || at-first == 1
		ends, first = append(ends, letters), at
	}
	if len(lines) < 2*(len(ends)+1) || !beside && (single || len(lines)-first == 1) {
		return nil
	}
	return ends
}

// sameWidth: the text runs on from the foot of a column to the head of the next, and fills the line in both (papers2/0271, a letter without
// sections, whose paragraphs all stand before the first one).
func sameWidth(foot, head reading.Extent) bool {
	return math.Abs((foot.Right-foot.Left)-(head.Right-head.Left)) <= 1
}

func middle(line reading.Extent) float64 { return float64((line.Left + line.Right) / 2) }

// endBoxes puts the end of a box at each place, counted in letters, or marks the line's end that is there.
func endBoxes(content []*paperdoc.Span, places []int) []*paperdoc.Span {
	var boxed []*paperdoc.Span
	count := 0
	for _, span := range content {
		size := utf8.RuneCountInString(spanLetters(span))
		for len(places) > 0 && places[0] > count && places[0] < count+size && span.Type == "text" {
			head, tail := splitLetters(span, places[0]-count)
			boxed = append(boxed, head, boxEndSpan())
			size -= places[0] - count
			count, span, places = places[0], tail, places[1:]
		}
		if len(places) > 0 && places[0] == count && size > 0 {
			if last := boxed[len(boxed)-1]; last.LineBreak {
				last.BoxEnd = true
			} else {
				boxed = append(boxed, boxEndSpan())
			}
			places = places[1:]
		}
		count += size
		boxed = append(boxed, span)
	}
	return boxed
}

func boxEndSpan() *paperdoc.Span {
	span := lineEndSpan()
	span.BoxEnd = true
	return span
}
