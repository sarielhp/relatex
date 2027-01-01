package html

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A mark behind a name, "Sixia Yu¹", is raised by the style alone: a screen reader said the name and the mark as one, "Yu1" (papers/0046, 68 marks
// in 27 of 160 papers). The page's style puts a space before it that takes no room, as it does behind the mark a paragraph opens with
// (raisedMarkCSS). A link and a formula are said apart anyway, and the letters of an ordinal, "19th", "XVIe", belong to its number.
const (
	markApart    = `data-mark-apart `
	markApartCSS = `[data-mark-apart]::before { content: " "; font-size: 0; white-space: pre; }
`
)

// raisedMark is a mark of numbers and signs: "1", "2, 4", "1,*", "†"; letterMark one of single letters: "a", "a,b".
var (
	raisedMark = regexp.MustCompile(`^[\d*∗⋆†‡§¶‖#][\d\s\p{Z},;*∗⋆†‡§¶‖#]*$`)
	letterMark = regexp.MustCompile(`^[a-z](?:[\s\p{Z},]+[a-z\d*])*[\s\p{Z},]*$`)
)

// setApart marks the html of the span at index when it is a raised mark right behind a letter, or the period of a short name.
func setApart(html string, content []*paperdoc.Span, index int) string {
	span := content[index]
	if index == 0 || span.Type != "text" || span.Script == nil || *span.Script != "super" || span.Text == nil || strings.Contains(html, "<a ") {
		return html
	}
	before := content[index-1]
	if before.Type != "text" || before.Script != nil || before.Text == nil {
		return html
	}
	last, _ := utf8.DecodeLastRuneInString(*before.Text)
	marks := raisedMark.MatchString(*span.Text) && (unicode.IsLetter(last) || last == '.')
	if !marks && (!unicode.IsLower(last) || !letterMark.MatchString(*span.Text)) {
		return html
	}
	return strings.Replace(html, `data-script="super"`, markApart+`data-script="super"`, 1)
}
