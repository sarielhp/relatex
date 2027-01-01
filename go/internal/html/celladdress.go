package html

import (
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// narrowLetter is how wide, in the size of its type, a letter of an address is at least on average.
const narrowLetter = 0.4

// brokenAddresses lets the address in a paragraph column break where the line ends, as \url does in print: it made the column as wide as
// itself, and the table with two columns ran past the page (papers6/1140). An address that has room in its cell stays in one line.
func brokenAddresses(markup string, cell *paperdoc.Cell, room float64) string {
	const address, run = `<a data-external-link="`, `<a data-web-run `
	if !strings.Contains(markup, address) && !strings.Contains(markup, run) || widestWord(cell) <= room {
		return markup
	}
	return strings.NewReplacer(address, `<a style="overflow-wrap:anywhere" data-external-link="`, run,
		`<a style="overflow-wrap:anywhere" data-web-run `).Replace(markup)
}

// widestWord is how wide, in sp, the longest word of a cell is at least.
func widestWord(cell *paperdoc.Cell) float64 {
	widest := 0.0
	for _, span := range cell.Content {
		size := paperdoc.TextSize(span)
		if size <= 0 {
			continue
		}
		for word := range strings.FieldsSeq(*span.Text) {
			widest = max(widest, narrowLetter*float64(size)*float64(utf8.RuneCountInString(word)))
		}
	}
	return widest
}
