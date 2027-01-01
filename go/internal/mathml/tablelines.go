package mathml

import (
	"slices"
	"strings"
)

// TableLines are the lines of a mtable, by how many rows stand above a line across and how many columns before an
// upright one: 0 and the last are the sides of a frame. A double line is there twice.
type TableLines struct {
	Across, Down []int
	// AcrossDashed and DownDashed are the places of those that are dashed.
	AcrossDashed, DownDashed []int
}

// TableLinesOf reads the lines of a table of so many rows and columns out of its rowlines, columnlines and frame. The
// last word of a list counts for all the places after it.
func TableLinesOf(rowlines, columnlines, frame string, rows, columns int) TableLines {
	lines := TableLines{}
	lines.Across, lines.AcrossDashed = linesBetween(rowlines, rows)
	lines.Down, lines.DownDashed = linesBetween(columnlines, columns)
	if drawnLine(frame) {
		lines.Across = append(append([]int{0}, lines.Across...), rows)
		lines.Down = append(append([]int{0}, lines.Down...), columns)
		if frame == dashedLine {
			lines.AcrossDashed, lines.DownDashed = append(lines.AcrossDashed, 0, rows), append(lines.DownDashed, 0, columns)
		}
	}
	return lines
}

// Any reports whether the table has a line at all.
func (l TableLines) Any() bool { return len(l.Across)+len(l.Down) > 0 }

// Places are the places of lines, each once.
func Places(lines []int) []int { return slices.Compact(slices.Clone(lines)) }

// Divides reports whether the one line of the table is an upright one between two columns, as in (A|b), a double one too.
func (l TableLines) Divides() bool { return len(l.Across) == 0 && len(Places(l.Down)) == 1 }

func linesBetween(list string, parts int) (places, dashed []int) {
	words := strings.Fields(list)
	if len(words) == 0 {
		return nil, nil
	}
	for place := 1; place < parts; place++ {
		switch word := words[min(place, len(words))-1]; {
		case word == DoubleLine:
			places = append(places, place, place)
		case drawnLine(word):
			places = append(places, place)
		}
		if words[min(place, len(words))-1] == dashedLine {
			dashed = append(dashed, place)
		}
	}
	return places, dashed
}

// DoubleLine is the word for two lines side by side, the || and \hline\hline of an array. MathML has none for them: no output of MathML has it.
const DoubleLine = "double"

const dashedLine = "dashed"

// drawnLine: solid and dashed are the two lines MathML has.
func drawnLine(word string) bool { return word == "solid" || word == dashedLine }

// KnownLines reports whether every word of a line attribute is one that MathML has, or DoubleLine, which a frame does not have.
func KnownLines(attribute, list string) bool {
	words := strings.Fields(list)
	return len(words) > 0 && !slices.ContainsFunc(words, func(word string) bool {
		return word != "none" && !drawnLine(word) && (word != DoubleLine || attribute == "frame")
	})
}
