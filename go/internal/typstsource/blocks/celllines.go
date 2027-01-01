package blocks

import "strings"

const lineBreak = " \\\n  "

// joinCells joins one row's cells by &. A cell may hold lines of its own (a multlined or aligned inside an align,
// papers6/1455 eq. (3.2)): each further line starts in its cell's column, before columns further right for a number at
// the left. Set in the first column it stretched that column until the display was scaled down to fit the page.
func joinCells(row []string, before int) string {
	cells := make([]string, len(row))
	for column, cell := range row {
		cells[column] = strings.Join(cellLines(cell), lineBreak+strings.Repeat("& ", before+column))
	}
	return strings.Join(cells, " & ")
}

// cellLines cuts a cell at its own line breaks: not at one inside brackets, which Typst keeps in the brackets' own
// box, nor in a string.
func cellLines(cell string) []string {
	lines, start, depth, quoted := []string{}, 0, 0, false
	for i := 0; i < len(cell); i++ {
		switch c := cell[i]; {
		case c == '\\' && !quoted && depth == 0 && i > 0 && strings.HasPrefix(cell[i-1:], lineBreak):
			lines = append(lines, cell[start:i-1])
			start = i - 1 + len(lineBreak)
			i = start - 1
		case c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case !quoted && strings.IndexByte("([{", c) >= 0:
			depth++
		case !quoted && strings.IndexByte(")]}", c) >= 0:
			depth--
		}
	}
	return append(lines, cell[start:])
}
