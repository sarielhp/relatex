package pagetext

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Where a block stands across the page, in the middle or at the left, and at which height blocks beside each other begin. The page has
// lines of its own, so only what is sure in print is compared: full lines say nothing of the middle, and neither does a line that stands
// in the middle by chance.

const (
	// strayRoom is how far from the axis, in bp, a space of the author may move the middle of a line of several.
	strayRoom = 6.0
	// clearInset is how far, in bp, a line must end within the longest one on both sides to show that the lines have one axis. The first line of
	// a paragraph may begin further in, by parIndent at the most.
	clearInset = 10.0
	parIndent  = 30.0
	// A line alone stands in the middle when its two sides differ by loneOff bp at the most, as TeX sets it, and each is loneInset wide.
	loneOff   = 0.5
	loneInset = 12.0
	// A line shows that it begins at the left when the lines that begin there reach leftRoom bp further.
	leftRoom = 60.0
	// On the page, in px: a line with less than drawnRoom beside it says nothing; the two sides of one in the middle differ by drawnMiddle at
	// the most, those of one that is not by drawnAside at the least.
	drawnRoom   = 40.0
	drawnMiddle = 6.0
	drawnAside  = 24.0
	// Two lines have one baseline in print when they differ by oneLevel bp, and begin at one height on the page when by drawnLevel px at the most.
	oneLevel   = 1.0
	drawnLevel = 8.0
)

// Block is a block of the page with words of its own (drawn_text.js): what it stands in, the sides of its room and the left and right end
// of each line painted in it, in px.
type Block struct {
	In      []string     `json:"in"`
	Heading bool         `json:"heading"`
	Cell    bool         `json:"cell"`
	Item    bool         `json:"item"`
	Left    float64      `json:"left"`
	Right   float64      `json:"right"`
	Lines   [][2]float64 `json:"lines"`
}

// compared is whether the page sets a block where print has it. All headings and captions of the page begin at the left by design, as do its
// notes; cells of tables and what stands in a figure are compared by themselves.
func (b Block) compared() bool { return len(b.In) == 0 && !b.Heading && !b.Cell && !b.Item }

// aside is how much more room, in px, lines that are not full have on their right than on their left: the least and the most.
func (b Block) aside() (least, most float64, known bool) {
	least, most = math.Inf(1), math.Inf(-1)
	for _, line := range b.Lines {
		left, right := line[0]-b.Left, b.Right-line[1]
		if left+right < drawnRoom {
			continue
		}
		least, most, known = min(least, right-left), max(most, right-left), true
	}
	return least, most, known
}

func (b Block) inMiddle() bool {
	least, most, known := b.aside()
	return known && max(-least, most) <= drawnMiddle
}

func (b Block) atLeft() bool {
	least, most, known := b.aside()
	return known && least >= -drawnMiddle && most >= drawnAside
}

// standings are the findings about where blocks stand.
func (c *comparison) standings(lines []PrintedLine, page Page) []finding {
	if len(lines) == 0 {
		return nil
	}
	shape := newLayout(lines)
	var found []finding
	for _, own := range c.linesOfBlocks(len(page.Blocks)) {
		if block := page.Blocks[own.block]; block.compared() {
			found = append(found, c.standing(own, lines, shape, block)...)
		}
	}
	return append(found, c.levels(page.Beside)...)
}

// blockLines are the printed lines of a block of the page, and the atoms printed there that are its own.
type blockLines struct {
	block int
	lines []int
	atoms run
}

// linesOfBlocks gives to each block the printed lines with its words. A block that shares a line with another one is left out: it is a cell
// of a table, or print has it beside the other.
func (c *comparison) linesOfBlocks(count int) []blockLines {
	found := make([]blockLines, count)
	owner, shared := map[int]int{}, make([]bool, count)
	for at, pair := range c.pairs {
		word := c.printed[c.print[at].word]
		if pair < 0 || word.Line == 0 {
			continue
		}
		block := c.shown[c.page[pair].word].Block
		if block < 0 || block >= count {
			continue
		}
		own := &found[block]
		own.block, own.atoms = block, append(own.atoms, at)
		for _, line := range []int{word.Line, word.Ends} {
			before, taken := owner[line]
			if line > 0 && !taken {
				owner[line] = block
				own.lines = append(own.lines, line)
			} else if line > 0 && before != block {
				shared[block], shared[before] = true, true
			}
		}
	}
	return slices.DeleteFunc(found, func(own blockLines) bool { return len(own.lines) == 0 || shared[own.block] })
}

func (c *comparison) standing(own blockLines, all []PrintedLine, shape layout, block Block) []finding {
	lines := make([]PrintedLine, len(own.lines))
	for index, at := range own.lines {
		lines[index] = all[at-1]
		if lines[index].Page != lines[0].Page {
			return nil
		}
	}
	var text string
	switch {
	case block.atLeft() && shape.centred(lines):
		text = "in the middle, on the page at the left"
	case block.inMiddle() && shape.fromLeft(lines):
		text = "at the left, on the page in the middle"
	default:
		return nil
	}
	return []finding{c.counted(finding{kind: "middle", text: fmt.Sprintf("«%s» is printed %s", c.printedWords(own.atoms), text), page: lines[0].Page,
		printed: c.printedSpot(own.atoms), shown: c.shownSpot(run{c.pairs[own.atoms[0]]})}, c.print, own.atoms)}
}

// centred is whether printed lines surely stand in the middle of a room of the page or of the document.
func (l layout) centred(lines []PrintedLine) bool {
	if slices.ContainsFunc(lines, l.atAnEdge) || hangs(lines) {
		return false
	}
	return slices.ContainsFunc(slices.Concat(l.rooms[lines[0].Page], l.rooms[0]), func(room measure) bool { return onAxis(lines, room) })
}

// hangs is whether the lines after the first begin at one place, as those of an entry of the references do.
func hangs(lines []PrintedLine) bool {
	return len(lines) > 2 && !slices.ContainsFunc(lines[1:], func(line PrintedLine) bool { return math.Abs(line.Left-lines[1].Left) > atEdge })
}

func onAxis(lines []PrintedLine, room measure) bool {
	if slices.ContainsFunc(lines, func(line PrintedLine) bool {
		return !room.holds(line) || room.justified(line) || math.Abs(line.middle()-room.middle()) > strayRoom
	}) {
		return false
	}
	if len(lines) == 1 {
		left, right := lines[0].Left-room.left, room.right-lines[0].Right
		return math.Abs(left-right) <= loneOff && min(left, right) >= loneInset
	}
	return oneAxis(lines)
}

// oneAxis is whether a line ends well within the longest one on both sides.
func oneAxis(lines []PrintedLine) bool {
	left, right := lines[0].Left, lines[0].Right
	for _, line := range lines {
		left, right = min(left, line.Left), max(right, line.Right)
	}
	for index, line := range lines {
		inset, least := min(line.Left-left, right-line.Right), clearInset
		if index == 0 {
			least = parIndent
		}
		if inset >= least {
			return true
		}
	}
	return false
}

// fromLeft is whether printed lines surely begin at a left edge of the text, the first of several perhaps with the indent of a paragraph. A
// line that begins at a place of its own may stand in the middle of a box of its own, as an author beside others does.
func (l layout) fromLeft(lines []PrintedLine) bool {
	edge := slices.MinFunc(lines, func(a, b PrintedLine) int { return cmp.Compare(a.Left, b.Left) })
	others := l.beginning(edge.Page, edge)
	if len(others) <= fullLines {
		return false
	}
	reach := slices.MaxFunc(others, func(a, b PrintedLine) int { return cmp.Compare(a.Right, b.Right) }).Right
	shown := false
	for index, line := range lines {
		in := line.Left - edge.Left
		if in > atEdge && (index > 0 || in > parIndent) {
			return false
		}
		shown = shown || reach-line.Right >= leftRoom
	}
	return shown
}

// levels finds blocks beside each other whose first lines have one baseline in print and stand at different heights on the page.
func (c *comparison) levels(pairs [][2]int) []finding {
	printed := map[int]int{}
	for at, pair := range c.pairs {
		if pair < 0 {
			continue
		}
		if number := c.shown[c.page[pair].word].Number; printed[number] == 0 {
			printed[number] = at + 1
		}
	}
	var found []finding
	for _, pair := range pairs {
		one, other := printed[pair[0]]-1, printed[pair[1]]-1
		if one < 0 || other < 0 {
			continue
		}
		left, right := c.printed[c.print[one].word], c.printed[c.print[other].word]
		off := baseline(c.shown[c.page[c.pairs[other]].word]) - baseline(c.shown[c.page[c.pairs[one]].word])
		if left.Page != right.Page || math.Abs(left.Y-right.Y) > oneLevel || math.Abs(off) <= drawnLevel {
			continue
		}
		where := "lower"
		if off < 0 {
			where = "higher"
		}
		text := fmt.Sprintf("the block of «%s» is printed at the height of the block of «%s» beside it, on the page %d px %s", right.Text, left.Text, int(math.Round(math.Abs(off))), where)
		found = append(found, finding{kind: "level", text: text, page: left.Page, printed: c.printedSpot(run{one, other}), shown: c.shownSpot(run{c.pairs[one], c.pairs[other]})})
	}
	return found
}

// baseline is about where the line of a word stands: the box of its letters begins at Top.
func baseline(word Word) float64 { return word.Top + word.Size }
