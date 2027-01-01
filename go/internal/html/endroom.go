package html

import (
	"regexp"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A space at the end of a formula ("$4\,$kpc", "$7~$kpc") is in the formula and, as a word space, in the text after it: Typst, Markdown and
// the contents leave out the one of the formula, and the page had both (papers/0141).

// endSpace is the space that ends a formula, written as a length or as an unbreakable space.
var endSpace = regexp.MustCompile(`(?:<mspace width=['"]([0-9.]+)(em|pt)['"](?:/>|></mspace>)|<mtext>(?:\x{a0}|&#xA0;|&nbsp;)</mtext>)(?:</mrow>)*(?:<annotation|</semantics>|</math>)`)

// wordSpace is the width of a space of the text fonts, in em.
const wordSpace = 0.333

func spaceStarts(content []*paperdoc.Span, index int) bool {
	if index >= len(content) || content[index] == nil {
		return false
	}
	text := spanText(content[index])
	return text != "" && text[0] == ' '
}

// withoutSecondSpace is the style that leaves the wider one of the two spaces.
func (p *Paper) withoutSecondSpace(html string) string {
	if !p.spaceBeside {
		return ""
	}
	found := endSpace.FindStringSubmatch(html)
	if found == nil {
		return ""
	}
	width := wordSpace
	if found[1] != "" {
		width, _ = strconv.ParseFloat(found[1], 64)
		if found[2] == "pt" {
			width /= 12 // the page's text has 16 px, 12 of its points
		}
	}
	if width <= 0 {
		return ""
	}
	return "margin-inline-end:-" + strconv.FormatFloat(min(width, wordSpace), 'f', 3, 64) + "em"
}
