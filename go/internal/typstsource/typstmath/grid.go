package typstmath

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// A matrix set by plain TeX's alignment (\pmatrix, \matrix) is no table in the MathML: its entries are
// mpadded chunks placed one by one between the fences.

// gridEntry is an entry of a placed matrix: where it starts, its baseline, what it prints and how wide that can be at
// most, how far its first character may stand above its baseline, whether it is set as small as a script, about how wide
// it is when it is a number (numberWidth), and its characters as the page prints them.
type gridEntry struct {
	drawn          float64 // the length of the arrows and equals signs in it that have one of their own, as those of amscd
	lspace, offset float64
	text           string
	widest         float64
	rise           float64
	small          bool
	scale          float64 // the size its font states beside that of the formula, 1 for none
	number         float64
	content        string
}

// glyphRoom is more than any glyph of the body size is wide, and smallGlyphs the size of a script beside it.
const (
	glyphRoom   = 12.0
	smallGlyphs = 0.7
)

// gridAt: a fence, a stack of placed entries and the matching fence, as a mat (papers4/1059: a 2x2
// matrix was "( b_11 b_12 b_21 b_22 )"). Kerns may stand beside the stack.
func (m *MathWriter) gridAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	open := nodes[index]
	if open.Name != "mo" {
		return "", 0, false
	}
	delimiter, ok := matDelimiters[open.Content()]
	stack := skipSpaces(nodes, index+1)
	closing := skipSpaces(nodes, stack+1)
	if !ok || closing >= len(nodes) || nodes[stack].Name != "mpadded" ||
		nodes[closing].Name != "mo" || nodes[closing].Content() != matchingClose[open.Content()] {
		return "", 0, false
	}
	grid, ok := m.gridOf(nodes[stack])
	if !ok {
		return "", 0, false
	}
	if startsOutside(nodes, index, stack) {
		return grid.withBorder(open.Content(), nodes[closing].Content()), closing - index + 1, true
	}
	return grid.mat(delimiter), closing - index + 1, true
}

func skipSpaces(nodes []*xmltree.Node, at int) int {
	for at < len(nodes) && nodes[at].Name == "mspace" {
		at++
	}
	return at
}

// placedGrid is the matrix a stack of placed entries makes: its cells row by row and where its lines run, as the
// number of rows above a line across and of columns before a line down, how each column is aligned and what stands
// between two, and where its entries start.
type placedGrid struct {
	cells        [][]string
	columns      int
	aligns       []columnAlign
	gaps         []columnGap
	margin       float64
	across, down []int
	size         matrixSize
	diagram      bool // the arrows of a commutative diagram stand between its entries
}

// gridOf is the matrix a stack makes, top row first: the entries of one voffset are a row, and the columns are those
// the entries' places allow. False for a stack that is no matrix of two rows or more.
func (m *MathWriter) gridOf(stack *xmltree.Node) (placedGrid, bool) {
	rows, ok := m.placedRows(unwrapSingle(stack).Elements())
	if !ok {
		return placedGrid{}, false
	}
	return m.gridOfRows(stack, rows)
}

func (m *MathWriter) gridOfRows(stack *xmltree.Node, rows [][]gridEntry) (placedGrid, bool) {
	if len(rows) < 2 {
		return placedGrid{}, false
	}
	body := slices.DeleteFunc(slices.Clone(rows), leaderRow)
	if len(body) == 0 || slices.ContainsFunc(body, holdsLeader) {
		return placedGrid{}, false
	}
	starts := []float64{}
	for _, space := range columnSpaces(body) {
		if starts = columnStarts(body, Length(stack.Attrs["width"]), space); len(starts) > 0 {
			break
		}
	}
	if len(starts) == 0 {
		return placedGrid{}, false
	}
	across, down, partial := gridLines(stack, rows, starts)
	if partial {
		m.lost = undrawnLines
	}
	grid := placedGrid{cells: make([][]string, len(rows)), columns: len(starts), aligns: columnAligns(body, starts), gaps: columnGaps(body, starts), margin: leftMargin(body), across: across, down: down, diagram: diagram(body), size: m.matrixSize(unwrapSingle(stack).Elements())}
	for at, row := range rows {
		cells := leaderCells(len(starts), len(row))
		if !leaderRow(row) {
			cells = gridCells(row, starts)
		}
		grid.cells[at] = cells
	}
	return grid, true
}

// leaderDots is how many periods in a row make a leader (\hdotsfor, \dotfill): no entries of a matrix.
const leaderDots = 5

func periodEntry(entry gridEntry) bool {
	return strings.Trim(strings.TrimPrefix(entry.text, "thin "), `"`) == "."
}

// leaderRow reports a row that is nothing but a leader: it spans the columns and starts none
// (books/0002: 46 periods across a 4 column matrix made 46 columns).
func leaderRow(row []gridEntry) bool {
	return len(row) >= leaderDots && !slices.ContainsFunc(row, func(e gridEntry) bool { return !periodEntry(e) })
}

// holdsLeader reports a row with a leader beside its entries, whose columns cannot be told.
func holdsLeader(row []gridEntry) bool {
	run := 0
	for _, entry := range row {
		if !periodEntry(entry) {
			run = 0
			continue
		}
		if run++; run == leaderDots {
			return true
		}
	}
	return false
}

// leaderCells shares a leader row's periods out among the columns, so as many are printed as TeX set.
func leaderCells(columns, periods int) []string {
	cells := make([]string, columns)
	for at := range cells {
		share := (periods*(at+1))/columns - (periods*at)/columns
		cells[at] = cmp.Or(strings.TrimSpace(strings.Repeat(". ", share)), `""`)
	}
	return cells
}

// placedRows are the printing chunks by row, each row from left to right; spaces and struts, which TeX
// places at voffsets of their own, make no row.
func (m *MathWriter) placedRows(chunks []*xmltree.Node) ([][]gridEntry, bool) {
	entries, size := []gridEntry{}, m.matrixSize(chunks)
	for _, chunk := range chunks {
		if !positionedChunk(chunk) {
			return nil, false
		}
		if unwrapSingle(chunk).Name == "mspace" {
			continue
		}
		if text := m.cell(size, chunk.Elements()); text != "" {
			entry := gridEntry{lspace: Length(chunk.Attrs["lspace"]), offset: chunkBaseline(chunk), text: text, rise: rise(chunk)}
			size, stated := statedSize(unwrapSingle(chunk))
			entry.small, entry.scale = stated && size >= scriptSize, statedScale(unwrapSingle(chunk))
			entry.content = strtext.Strip(chunk.Content())
			entry.widest, entry.number = glyphRoom*float64(max(1, strtext.Size(entry.content))), numberWidth(entry.content)
			if entry.small {
				entry.widest, entry.number = entry.widest*smallGlyphs, entry.number*smallGlyphs
			}
			entry.drawn = signLength(chunk)
			entry.widest += entry.drawn
			entries = append(entries, entry)
		}
	}
	return splitRows(entries), true
}

// signLength is the length of the signs of a chunk that have one of their own.
func signLength(chunk *xmltree.Node) float64 {
	length := Length(chunk.Attrs[mathexport.DrawnLength])
	for _, part := range chunk.Elements() {
		length += signLength(part)
	}
	return length
}

// splitRows splits the entries, which TeX sets row after row and from left to right, into rows: one starts
// where the entries go back to the left or stand on another baseline. Where no two entries share a voffset the stack is
// one column, whose centred entries may well start further right than the one above, unless they start in two places again
// and again.
func splitRows(entries []gridEntry) [][]gridEntry {
	columns := sharesOffset(entries) || startsRepeat(entries)
	rows := [][]gridEntry{}
	for at, entry := range entries {
		if at == 0 || !columns || entry.lspace <= entries[at-1].lspace || !sameRow(entries[at-1].rise, entry.rise, entry.offset-entries[at-1].offset) {
			rows = append(rows, nil)
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], entry)
	}
	return rows
}

// startsRepeat reports two places at least where more than one entry starts: the columns of a cases whose first entries
// are fractions in fences, which stand on voffsets of their own.
func startsRepeat(entries []gridEntry) bool {
	count := map[float64]int{}
	repeated := 0
	for _, entry := range entries {
		if count[entry.lspace]++; count[entry.lspace] == 2 {
			repeated++
		}
	}
	return repeated >= 2
}

func sharesOffset(entries []gridEntry) bool {
	seen := map[float64]bool{}
	for _, entry := range entries {
		if seen[entry.offset] {
			return true
		}
		seen[entry.offset] = true
	}
	return false
}

// columnAt is the column an entry starts in.
func columnAt(starts []float64, entry gridEntry) int {
	column, found := slices.BinarySearch(starts, entry.lspace)
	if !found {
		column--
	}
	return column
}

// gridCells are a row's cells, each entry in the column it starts in.
func gridCells(row []gridEntry, starts []float64) []string {
	cells := make([]string, len(starts))
	for _, entry := range row {
		cells[columnAt(starts, entry)] = argument(entry.text)
	}
	for at := range cells {
		if cells[at] == "" {
			cells[at] = `""`
		}
	}
	return cells
}

// The size of TeX's period at ten points, which the box of placed dots adds to their offsets.
const (
	dotWidth  = 2.8
	dotHeight = 1.1
)

// dotStack: \vdots and \ddots are three periods placed one above another. Each stays where TeX put it, in a
// box of their size: read as rows of an alignment they spread down the page (papers3/0829), and read as a line the
// \ddots of a matrix were level (papers3/0595). The periods of a \ddots stand side by side with spaces between them.
func dotStack(nodes []*xmltree.Node) (string, bool) {
	var placed strings.Builder
	at, width, height, foot, periods := 0.0, 0.0, 0.0, 0.0, 0
	for _, node := range nodes {
		if node.Name == "mspace" {
			at += Length(node.Attrs["width"])
			continue
		}
		if name := unwrapSingle(node).Name; !positionedChunk(node) || name != "mtext" && name != "mo" || strtext.Strip(node.Content()) != "." {
			return "", false
		}
		x, y := at+Length(node.Attrs["lspace"]), Length(node.Attrs["voffset"])
		if periods == 0 {
			foot = y
		}
		periods++
		at += Length(node.Attrs["width"])
		width, height = max(width, x+dotWidth), max(height, y+dotHeight)
		placed.WriteString("#place(bottom + left, dx: " + drawnLength(x) + ", dy: " + drawnLength(-y) + `, $"."$)`)
		foot = min(foot, y)
	}
	if periods != 3 || height-dotHeight-foot < dotHeight {
		return "", false
	}
	// A period is placed by its baseline: in a table cell a line of text reaches below its own by the row's depth, which lifted the
	// periods into the row above (papers2/0344).
	// The empty string ends the code: a ";" or "," after the box itself would be read as the code's end, and
	// the matrix row after it would join this one.
	return "#box(width: " + drawnLength(width) + ", height: " + drawnLength(height) + `)[#set text(bottom-edge: "baseline"); ` + placed.String() + `]""`, true
}
