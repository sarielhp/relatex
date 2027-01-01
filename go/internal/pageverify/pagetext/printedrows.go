package pagetext

import (
	"math"
	"slices"
)

// The printed lines, and where the columns of text stand on a page: what the place of a line across the page is told from.

const (
	// A piece of a line belongs to the one before it when it begins after its end, by lineBack at the least, and stands on its line: a raised
	// mark is less than sameRow of the size of the letters higher.
	lineBack = 1.0
	sameRow  = 0.5
	// So many lines of one left and one right side, sideNear apart at the most, are full lines of a column at least measureWidth wide.
	fullLines    = 3
	sideNear     = 0.6
	measureWidth = 100.0
	// A line begins at an edge when it is atEdge bp from it at the most.
	atEdge = 0.5
	// indented lines that end at the right edge show an indent.
	indented = 2
	// What this part of all lines shows is the layout of the document.
	commonPart = 0.03
)

// PrintedLine is a printed line, without page furniture: where its signs begin and end, the line they stand on and their size, in bp.
type PrintedLine struct {
	Page                     int
	Left, Right, Below, Size float64
}

func (l PrintedLine) middle() float64 { return float64((l.Left + l.Right) / 2) }

// Lines are the printed lines, in the order of print; the Line of a word is its place there, counted from 1.
func (p *Places) Lines() []PrintedLine { return p.lines }

// goesOn is whether a sign of a size belongs to a line that was read before it.
func (l PrintedLine) goesOn(page int, sign edgeGlyph, size float64) bool {
	return l.Page == page && sign.left >= l.Right-lineBack && math.Abs(sign.below-l.Below) < float64(sameRow*max(l.Size, size))
}

// addToLine notes the last sign read as one of its line, and says which line that is.
func (r *reader) addToLine() int {
	lines, sign := r.places.lines, r.last
	last := len(lines) - 1
	if r.newLine && (last < 0 || !lines[last].goesOn(r.page, sign, r.size)) {
		lines = append(lines, PrintedLine{r.page, sign.left, sign.right, sign.below, r.size})
	} else {
		own := &lines[last]
		own.Left, own.Right = min(own.Left, sign.left), max(own.Right, sign.right)
		// A line stands where its largest signs do.
		if r.size > own.Size {
			own.Below, own.Size = sign.below, r.size
		}
	}
	r.places.lines, r.newLine = lines, false
	return len(lines)
}

// measure is the room of a column of text: its left and right side.
type measure struct{ left, right float64 }

func (m measure) middle() float64 { return float64((m.left + m.right) / 2) }

// justified is whether a line ends at the right edge and begins further in: it is a line of a paragraph with an indent.
func (m measure) justified(line PrintedLine) bool {
	return math.Abs(line.Right-m.right) <= sideNear && line.Left-m.left > 2*sideNear
}

func (m measure) holds(line PrintedLine) bool {
	return line.Left >= m.left-sideNear && line.Right <= m.right+sideNear
}

// layout is what the printed lines together show: the rooms of text on each page, and the lines that begin at each place across it. Page 0
// stands for the whole document.
type layout struct {
	rooms map[int][]measure
	begun map[[2]int][]PrintedLine
	count int
}

func newLayout(lines []PrintedLine) layout {
	found := layout{map[int][]measure{}, map[[2]int][]PrintedLine{}, len(lines)}
	type sides struct{ page, left, right int }
	alike := map[sides][]PrintedLine{}
	for _, line := range lines {
		for _, page := range []int{0, line.Page} {
			at := [2]int{page, int(math.Round(line.Left))}
			found.begun[at] = append(found.begun[at], line)
			if line.Right-line.Left >= measureWidth {
				key := sides{page, int(math.Round(line.Left / sideNear)), int(math.Round(line.Right / sideNear))}
				alike[key] = append(alike[key], line)
			}
		}
	}
	for key, own := range alike {
		if len(own) >= fullLines && (key.page > 0 || float64(len(own)) >= float64(commonPart*float64(len(lines)))) {
			found.rooms[key.page] = append(found.rooms[key.page], measure{own[0].Left, own[0].Right})
		}
	}
	for page, own := range found.rooms {
		found.rooms[page] = append(own, spanned(own))
	}
	return found
}

// spanned is the room of several columns together: a title stands over them all.
func spanned(rooms []measure) measure {
	whole := rooms[0]
	for _, one := range rooms {
		whole = measure{min(whole.left, one.left), max(whole.right, one.right)}
	}
	return whole
}

// beginning are the lines of a page, of the document for page 0, that begin where a line does, itself among them.
func (l layout) beginning(page int, line PrintedLine) []PrintedLine {
	var found []PrintedLine
	place := int(math.Round(line.Left))
	for cell := place - 1; cell <= place+1; cell++ {
		for _, other := range l.begun[[2]int{page, cell}] {
			if math.Abs(other.Left-line.Left) <= atEdge {
				found = append(found, other)
			}
		}
	}
	return found
}

// atAnEdge is whether a line begins where others do, at an edge or an indent of the text: it stands there for that, and in the middle only
// by chance. Two lines that go on to the right edge from there show the indent of the paragraphs.
func (l layout) atAnEdge(line PrintedLine) bool {
	if len(l.beginning(line.Page, line)) > fullLines {
		return true
	}
	others, full := l.beginning(0, line), 0
	for _, other := range others {
		if l.reachesRight(other) {
			full++
		}
	}
	return full >= indented || float64(len(others)) > max(fullLines, float64(commonPart*float64(l.count)))
}

func (l layout) reachesRight(line PrintedLine) bool {
	return slices.ContainsFunc(l.rooms[line.Page], func(room measure) bool { return math.Abs(line.Right-room.right) <= sideNear })
}
