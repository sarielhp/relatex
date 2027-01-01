package typstmath

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// wordLines are the lines of words of a box in a formula (\parbox, a minipage), under each other as printed: one after the other
// their words ran together. A box with anything else than words, with a line drawn in it or with columns, is laid out as a table or an alignment.
func (m *MathWriter) wordLines(node *xmltree.Node) (string, bool) {
	if node.Name != "mpadded" {
		return "", false
	}
	rows, ok := rowsOfWords(unwrapSingle(node).Elements())
	if !ok || len(rows) < 2 || columnsInside(rows) {
		return "", false
	}
	align, lines := "left", make([]string, len(rows))
	for index, row := range rows {
		if row[0].Attrs["lspace"] != rows[0][0].Attrs["lspace"] {
			align = "center"
		}
		lines[index] = argument(m.part(row))
	}
	return "mat(delim: #none, align: #" + align + ", " + strings.Join(lines, "; ") + ")", true
}

// rowsOfWords groups the placed words of a box by line, from above; false when it holds anything else.
func rowsOfWords(chunks []*xmltree.Node) ([][]*xmltree.Node, bool) {
	numbered := stackRowsAt{byOffset: map[float64]int{}}
	rows := [][]*xmltree.Node{}
	for _, chunk := range chunks {
		content := unwrapSingle(chunk)
		if !positionedChunk(chunk) || content.Name != "mspace" && content.Name != "mtext" {
			return nil, false
		}
		if content.Name == "mspace" {
			if content.Attrs["mathbackground"] != "" {
				return nil, false
			}
			continue
		}
		at := numbered.add(chunk)
		if at < len(rows)-1 {
			return nil, false // the next column of a table set column after column
		}
		if at == len(rows) {
			if !strings.ContainsFunc(content.Content(), unicode.IsLetter) {
				return nil, false
			}
			rows = append(rows, nil)
		}
		rows[at] = append(rows[at], chunk)
	}
	return rows, true
}

// columnsInside reports whether words inside two lines start at one place.
func columnsInside(rows [][]*xmltree.Node) bool {
	starts := []string{}
	for _, row := range rows {
		for _, chunk := range row[1:] {
			if slices.Contains(starts, chunk.Attrs["lspace"]) {
				return true
			}
			starts = append(starts, chunk.Attrs["lspace"])
		}
	}
	return false
}
