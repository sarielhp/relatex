package accessibility

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// headRunes is how many characters of a table's first words name it.
const headRunes = 40

// tableHead is the text of the first row of the grid that has any, its cells separated by " | ".
func tableHead(grid *paperdoc.Grid) string {
	words, row := []string{}, int64(0)
	for _, cell := range grid.CellsInReadingOrder() {
		text := cellText(cell)
		if text == "" {
			continue
		}
		if len(words) > 0 && row0(cell) != row {
			break
		}
		words, row = append(words, text), row0(cell)
	}
	head := []rune(strings.Join(words, " | "))
	if len(head) > headRunes {
		return strings.TrimSpace(string(head[:headRunes])) + "…"
	}
	return string(head)
}

func cellText(cell *paperdoc.Cell) string {
	var text strings.Builder
	for _, span := range cell.Content {
		if span != nil {
			text.WriteString(spanText(span.Text))
		}
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

func row0(cell *paperdoc.Cell) int64 {
	if cell.Row == nil {
		return 0
	}
	return *cell.Row
}
