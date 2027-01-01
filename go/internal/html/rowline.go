package html

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// TeX sets the cells of a row on one baseline. A browser that starts every cell at the top of its row sets each on the baseline of its
// own font: beside words of the paper's font a cell with a formula alone, whose line has the height of the browser's font, stood
// higher (papers6/0926, papers3/0662, papers/0121). In a row whose cells differ, every cell has a line of the row's text.

// rowLineCSS gives the last line of a cell the height of the row's text, which moves the only line of a cell to the baseline of the row. It is
// an empty line of no height after the paragraphs of a cell.
const rowLineCSS = `tr[style*="--line:"] > * > [data-cell-content]::after { content: ""; font: var(--line); }
`

// textFont is the font of a piece of text: its family, and its size in sp.
type textFont struct {
	family string
	size   int64
}

// rowLine is the style of a row on the page that names the font of its text, "" where its cells have one font.
func (p *Paper) rowLine(cells []*tablemodel.Cell, typed map[string]*paperdoc.Cell) string {
	if p.pixelTables || p.doc == nil || p.base <= 0 {
		return ""
	}
	counts := map[textFont]int{}
	var held []map[textFont]int
	for _, cell := range cells {
		if own := typed[cell.ID]; own != nil && len(own.Content) > 0 {
			held = append(held, p.cellFonts(own))
		}
	}
	for _, fonts := range held {
		for font, count := range fonts {
			counts[font] += count
		}
	}
	line := highestFont(counts)
	if line.size == 0 || !slices.ContainsFunc(held, func(fonts map[textFont]int) bool { return fonts[line] == 0 }) {
		return ""
	}
	return ";--line:" + htmlkit.Escape(remSize(line.size, p.base)+" "+line.family)
}

func remSize(size, base int64) string {
	return strings.TrimPrefix(stylemodel.SizeOf(stylemodel.Style{SizeSP: size}, base), "font-size:")
}

// cellFonts counts the letters of a cell's own text by font.
func (p *Paper) cellFonts(cell *paperdoc.Cell) map[textFont]int {
	counts := map[textFont]int{}
	for _, span := range cell.Content {
		size := paperdoc.TextSize(span)
		if size <= 0 {
			continue
		}
		if family := p.resolvedFontFamily(span.Style); family != "" {
			counts[textFont{family, size}] += utf8.RuneCountInString(strings.TrimSpace(*span.Text))
		}
	}
	return counts
}

// highestFont is the font of the largest text, and of those the one with the most letters.
func highestFont(counts map[textFont]int) textFont {
	best := textFont{}
	for font, count := range counts {
		switch {
		case count == 0 || font.size < best.size:
			continue
		case font.size > best.size, count > counts[best], count == counts[best] && font.family < best.family:
			best = font
		}
	}
	return best
}
