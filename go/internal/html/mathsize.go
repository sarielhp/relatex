package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// A formula has no size of its own in the document: TeX sets it in the size of the text around it. In the \scriptsize table of
// papers4/1144 the ± of "1.1146±" stood at full size beside digits of 7 pt, and was cut off at the edge of its cell.

// sizeBeside is the size of the text next to content[index]: of the text before it and the text after it the larger one, as the
// small letters of drawn small capitals are no size of the sentence. Where a formula has the smaller one its node says so
// (papersource/formulasize.go).
func sizeBeside(content []*paperdoc.Span, index int) int64 {
	before, after := paperdoc.TextSizesBeside(content, index)
	return max(before, after)
}

// gridTextSize is the size most pieces of text in a table's own cells have, which a cell of formulas alone takes; 0 without text.
func gridTextSize(grid *paperdoc.Grid) int64 {
	count, most := map[int64]int{}, int64(0)
	for _, cell := range grid.Cells {
		if cell == nil {
			continue
		}
		for _, span := range cell.Content {
			if size := paperdoc.TextSize(span); size > 0 {
				count[size]++
				if count[size] > count[most] || count[size] == count[most] && size > most {
					most = size
				}
			}
		}
	}
	return most
}

// formulaSize is the CSS size of a formula in a sentence or a cell, "" where it is that of the page's text.
func (p *Paper) formulaSize() string {
	size := p.sizeBeside
	if size == 0 {
		size = p.gridSize
	}
	base, compact := p.runStyle()
	if size == 0 || base <= 0 || p.classicCell || compact && size == base {
		return ""
	}
	return "font-size:" + stylemodel.SizeOf(stylemodel.Style{SizeSP: size}, base)
}

// noteMarkSize is the style of a note's mark beside text of another size than the page's, as the names of the authors are: it is a share of that
// size, and raised by one (papers6/0470). A mark with a style has its printed size.
func (p *Paper) noteMarkSize(span *paperdoc.Span) string {
	base, _ := p.runStyle()
	if span.Style != nil || p.sizeBeside == 0 || base <= 0 || p.sizeBeside == base || p.classicCell {
		return ""
	}
	size := stylemodel.SizeOf(stylemodel.Style{SizeSP: p.sizeBeside}, base)
	return ` style="font-size:calc(.7 * ` + size + `);vertical-align:calc(.4 * ` + size + `)"`
}

// withFormulaSize sets a formula's size on its span.
func (p *Paper) withFormulaSize(html string, span *paperdoc.Span, css string) string {
	size := ""
	if span.Type == "math" {
		size = appendCSS(p.formulaSize(), p.withoutSecondSpace(html))
	}
	if p.sizeIsSmaller && !p.classicCell {
		html = strings.Replace(html, "data-kind=", `data-text-size="smaller" data-kind=`, 1)
	}
	if css = appendCSS(size, css); css == "" {
		return html
	}
	return strings.Replace(html, "data-kind=", "style=\""+htmlkit.Escape(css)+"\" data-kind=", 1)
}

// smallerSize is the size a formula's node records, where it is that of the smaller words beside it in the list being written, else 0: a
// list may be written in parts (the number of a line of a program by itself).
func (p *Paper) smallerSize(content []*paperdoc.Span, index int) int64 {
	span := content[index]
	if span.Type != "math" || span.Node == nil {
		return 0
	}
	node := p.doc.Nodes[*span.Node]
	before, after := paperdoc.TextSizesBeside(content, index)
	if node == nil || node.TextSizeSP == nil || before == after || min(before, after) != *node.TextSizeSP {
		return 0
	}
	return *node.TextSizeSP
}
