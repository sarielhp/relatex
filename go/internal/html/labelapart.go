package html

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A row of an align that sets nothing but its label, \tag{\text{(by \ref{h})}}, prints the label on a line of its own; the document has it
// behind the formula of the row before (books/0004). The page sets it below that formula, which stays in line with the other rows.
const labelApartCSS = `.display_math[data-label-apart] { --beside: 0rem; }` + "\n" +
	`.display_math[data-label-apart] > [data-kind="math"] { width: 100%; }` + "\n" +
	`.display_math[data-label-apart] > [data-kind="text"] { min-width: 0; }` + "\n"

// emptyLabel is the cell of a row's own number where it has none, as a stored document and one in memory write it. The label of a row that
// prints one beside its formula stands in the cell, with a link in it too.
var emptyLabel = regexp.MustCompile(`<mtd intent=":equation-label"><mtext(?:/>|></mtext>)</mtd>`)

// labelApart is whether the words behind a formula are the label of a row of its own: the formula's row has the cell of its own number, and
// it is empty.
func (p *Paper) labelApart(content []*paperdoc.Span) bool {
	if len(content) < 2 || content[0].Type != "math" || content[0].Node == nil {
		return false
	}
	math := p.node(*content[0].Node)
	return math != nil && math.MathML != nil && emptyLabel.MatchString(*math.MathML) && !slices.ContainsFunc(content[1:], func(span *paperdoc.Span) bool {
		return span.LineBreak || span.Type != "text" && span.Type != "reference"
	}) && slices.ContainsFunc(content[1:], func(span *paperdoc.Span) bool {
		return span.Text != nil && strings.ContainsFunc(*span.Text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
	})
}
