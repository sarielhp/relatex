package html

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// numberedCellCSS sets the number of an equation in a cell at the end of the formula's line: a displayed formula is a block, and
// the number stood below it (papers5/1263). A formula with its printed space before it stays there, another one in the middle.
const numberedCellCSS = `[data-cell-content][data-numbered] { display: flex; align-items: center; justify-content: space-between; column-gap: .5em; }
[data-numbered] > [data-join] { display: contents; }
[data-numbered]:not([style*="padding-left"]) [data-kind="math"] { flex: 1; }
[data-numbered] [data-kind="math"] > math[display="block"] { margin-block: 0; }
[data-cell-content]:not([data-numbered]) > [data-number-line] { display: flex; align-items: center; justify-content: space-between; column-gap: .5em; }
[data-cell-content]:not([data-numbered]) > [data-number-line] > [data-kind="math"] { flex: 1; }
[data-cell-content]:not([data-numbered]) > [data-number-line] > [data-kind="math"] > math[display="block"] { margin-block: 0; }
[data-number-line]:not(:first-child) { margin-top: .5em; }
[data-number-line]:not(:last-child) { margin-bottom: .5em; }
`

// numberedAttr marks a cell that holds a displayed formula and its number, and nothing else.
func (p *Paper) numberedAttr(typed *paperdoc.Cell) string {
	if typed == nil || len(typed.Children) > 0 {
		return ""
	}
	shown := []*paperdoc.Span{}
	for _, span := range typed.Content {
		if span.Type != "text" || span.Text == nil || strings.TrimSpace(*span.Text) != "" {
			shown = append(shown, span)
		}
	}
	if len(shown) != 2 || !paperdoc.EquationNumber(shown[1]) {
		return ""
	}
	if !p.shownFormula(shown[0]) {
		return ""
	}
	return " data-numbered"
}

// numberNext tells that the span is the number of an equation, beside whose formula it stands in a cell with more in it (a program in a
// framed table).
func numberNext(content []*paperdoc.Span, index int) bool {
	return index < len(content) && paperdoc.EquationNumber(content[index])
}

// shownFormula reports a formula on lines of its own.
func (p *Paper) shownFormula(span *paperdoc.Span) bool {
	return displayedFormula.MatchString(p.cellFormula(span))
}

// displayedFormula is the opening tag of a displayed formula.
var displayedFormula = regexp.MustCompile(`^<math\b[^>]*\bdisplay=["']block["']`)
