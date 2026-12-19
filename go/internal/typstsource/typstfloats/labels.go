// Package typstfloats writes the Typst writer's lists and floats (decision 204).
package typstfloats

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// explicitParenLabel: an unordered item's parenthesised label of its own, closed by ")"
// and optionally followed by a colon ("(i):"): a numeral, one letter, or a letter and
// digits code ("(C1)", "(CP1)"), validated in explicitParenMatch. A word in parentheses
// ("(Note)", "(civil)", "(ill)", "(mix)") is not a label form.
var explicitParenLabel = regexp.MustCompile(`\A[ \t\n\v\f\r]*\(([^()]*)\):?`)

var explicitCodeLabel = regexp.MustCompile(`\A[A-Za-z]+[0-9]+\z`)

// validExplicitParenLabel: the inside of an unordered item's explicit parenthesised
// label: digits, one letter, letters and digits ("(C1)", "(CP1)"), or a roman numeral
// that parses as a value ("(i)", "(iv)", "(xii)"). A word of roman letters ("(civil)",
// "(ill)", "(mix)") or any other word ("(Note)") is the item's own text.
func validExplicitParenLabel(inner string) bool {
	if explicitCodeLabel.MatchString(inner) {
		return true
	}
	found, ok := numbering.ParseComponent(inner)
	return ok && found.Value.Valid
}

// explicitParenMatch: the leading label-shaped parenthesised text of an unordered item,
// with its trailing whitespace skipped, when it is closed by whitespace, the end of the
// text, or the end of the first text span (the next span's marker). The shape is the
// model's label forms: a numeral, one letter, or letters and digits ("(C1)", "(CP1)",
// "(lF1)"); a parenthesised word ("(Note)") is the item's own text.
func explicitParenMatch(text string) ([]int, string) {
	found := explicitParenLabel.FindStringSubmatchIndex(text)
	if found == nil || !validExplicitParenLabel(text[found[2]:found[3]]) {
		return nil, ""
	}
	end := found[1]
	// The label ends the first text span when the next span's marker follows.
	if end < len(text) && !strings.HasPrefix(text[end:], markup.Marker) {
		if !strings.ContainsRune(" \t\n\v\f\r", rune(text[end])) {
			return nil, ""
		}
		for end < len(text) && strings.ContainsRune(" \t\n\v\f\r", rune(text[end])) {
			end++
		}
	}
	return []int{found[0], end}, strtext.Strip(text[found[0]:found[1]])
}

// parenLabelInner: the inside of text that is one parenthesised label.
func parenLabelInner(text string) (string, bool) {
	if len(text) < 2 || text[0] != '(' || text[len(text)-1] != ')' {
		return "", false
	}
	inner := text[1 : len(text)-1]
	if strings.ContainsAny(inner, "()") {
		return "", false
	}
	return inner, true
}
