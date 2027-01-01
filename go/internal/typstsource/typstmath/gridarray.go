package typstmath

import (
	"slices"
	"strings"
	"unicode/utf8"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// An array without lines and with at most a brace on its left is a stack of placed entries as well: the rows of a
// cases, or a table set in math. Typst's & sets two columns side by side with no space between them, which is right
// for the two sides of an equation and wrong for the columns of an array.

// columnGap is what stands between a column and the one before it.
type columnGap int

const (
	gapNone   columnGap = iota // no entry before it
	gapOpen                    // a space of the array's
	gapJoined                  // one side of a relation, which brings its own space
	gapSpaced                  // a space the author wrote at the start of the column
)

// joiningSigns are what an entry starts or ends with that belongs to the entry beside it, as the = of an equation;
// punctuation belongs to the entry before it.
const (
	joiningSigns = "=≠<>≤≥≲≳≪≫≈∼≃≅≡≜∝→←↔⟶⟵⟼↦⇒⇐⇔⟹∈∉∋⊂⊆⊃⊇⊨⊢+−±∓:"
	closingSigns = ",;."
)

// columnGaps says for each column how its entries stand beside the ones before them in their rows; a column whose entries
// are all the first of their rows says nothing.
func columnGaps(rows [][]gridEntry, starts []float64) []columnGap {
	both, joined, spaced := make([]int, len(starts)), make([]int, len(starts)), make([]int, len(starts))
	for _, row := range rows {
		for at, entry := range row {
			column := columnAt(starts, entry)
			if startsWithSpace(entry.text) {
				spaced[column]++
			}
			if at == 0 {
				continue
			}
			both[column]++
			if joins(row[at-1].content, entry.content) {
				joined[column]++
			}
		}
	}
	gaps := make([]columnGap, len(starts))
	for at := range gaps {
		switch {
		case spaced[at] > 0:
			gaps[at] = gapSpaced
		case both[at] == 0:
		case joined[at] == both[at]:
			gaps[at] = gapJoined
		default:
			gaps[at] = gapOpen
		}
	}
	return gaps
}

// joins reports whether one of two entries side by side ends or starts with a sign that belongs to the other; the
// sign of a number is its own.
func joins(left, right string) bool {
	first, _ := utf8.DecodeRuneInString(right)
	last, _ := utf8.DecodeLastRuneInString(left)
	return numberWidth(right) == 0 && strings.ContainsRune(joiningSigns+closingSigns, first) || strings.ContainsRune(joiningSigns, last)
}

// startsWithSpace reports whether what is written for an entry begins with a space.
func startsWithSpace(text string) bool {
	for {
		word, _, _ := strings.Cut(text, " ")
		if spaceNames[word] || strings.HasPrefix(word, "#h(") {
			return true
		}
		inside, displayed := strings.CutPrefix(text, "display(")
		if !displayed {
			return false
		}
		text = inside
	}
}

// arrayMargin is the least margin an array leaves before its first column, in points; the accents of an equation start
// up to that far from its left edge.
const arrayMargin = 1.9

// arrayOf is the array a stack without lines makes, of two columns at least.
func (m *MathWriter) arrayOf(stack *xmltree.Node) (placedGrid, bool) {
	if chunks := unwrapSingle(stack).Elements(); len(chunks) < 2 || !positionedChunk(chunks[0]) || len(stackRules(stack)) > 0 {
		return placedGrid{}, false
	}
	grid, ok := m.gridOf(stack)
	return grid, ok && grid.columns > 1
}

// apart reports an array whose columns have a space of its own between two of them, and a diagram.
func (g placedGrid) apart() bool {
	return g.diagram || g.margin >= arrayMargin && slices.Contains(g.gaps[1:], gapOpen)
}

// columnSpace is the \quad of a cases between two columns, and about twice an array's margin.
const columnSpace = "quad "

// cases writes the array after a brace.
func (g placedGrid) cases() string {
	rows := make([]string, len(g.cells))
	for at, cells := range g.cells {
		used := len(cells)
		for used > 1 && cells[used-1] == `""` {
			used--
		}
		var row strings.Builder
		row.WriteString(cells[0])
		for column := 1; column < used; column++ {
			row.WriteString(" & ")
			if gap := g.gaps[column]; gap == gapOpen || gap != gapSpaced && g.margin >= arrayMargin {
				row.WriteString(columnSpace)
			}
			row.WriteString(cells[column])
		}
		rows[at] = row.String()
	}
	return g.size.written("cases(" + strings.Join(rows, ", ") + ")")
}

// casesGap is what separates the cells of a cases recorded as a table: its columns are left aligned with a \quad
// between them, where the two sides of an equation, right and left, have nothing.
func casesGap(table *xmltree.Node) string {
	aligned := strtext.Fields(table.Attrs["columnalign"])
	if isAlignmentClass(table.Attrs["class"]) || slices.Contains(aligned, "right") {
		return " & "
	}
	return " & " + columnSpace
}
