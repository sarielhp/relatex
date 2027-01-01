package mathexport

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/mathml"
)

// Signs with the slash of \not through them (mathml.Struck). A speech engine knows the negated characters of Unicode but
// reads a sign with a combining slash by its characters or as the sign alone, which says the opposite: such a token has a
// literal intent with its words.

// struckWords are the negated signs that are not said as "not" and the words of their sign.
var struckWords = map[string]string{"≠": "not equal to", "∉": "not an element of", "∤": "does not divide", "∦": "not parallel to",
	"∄": "there does not exist"}

// struckRelations are the words of relations after "not"; other signs keep the words of spokenMarks.
var struckRelations = []spokenSigns{
	{"≡", "equivalent to"}, {"∼", "similar to"}, {"≃", "similar or equal to"}, {"≅", "congruent to"},
	{"⊃", "superset of"}, {"⊇⫆", "superset of or equal to"}, {"⫅", "subset of or equal to"}, {"≺", "preceding"}, {"≻", "succeeding"},
	{"⪯≼", "preceding or equal to"}, {"⪰≽", "succeeding or equal to"}, {"⊥⟂", "perpendicular to"}, {"⊢", "turnstile"},
	{"⊩", "forcing"}, {"≜", "defined as"}, {"≐", "approaching"}, {"∋", "containing"},
	{"⊏", "square subset of"}, {"⊐", "square superset of"}, {"⊑", "square subset of or equal to"}, {"⊒", "square superset of or equal to"},
	{"⩽≦", "less than or equal to"}, {"⩾≧", "greater than or equal to"}, {"≲", "less than or similar to"}, {"≳", "greater than or similar to"},
	{"≍", "asymptotic to"}, {"⇒", "right double arrow"}, {"⇐", "left double arrow"}, {"⇔", "left right double arrow"},
	{"⊲", "left triangle"}, {"⊳", "right triangle"}, {"⊴", "left triangle or equal to"}, {"⊵", "right triangle or equal to"},
	{"⟹", "long right double arrow"}, {"⟸", "long left double arrow"}, {"⟺", "long left right double arrow"}, {"⟶", "long right arrow"},
	{"⟵", "long left arrow"}, {"⟷", "long left right arrow"},
}

// struckUnnamed is said of a slash through a sign without a name.
const struckUnnamed = "struck out sign"

// struckDigits are the names of the digits, which a literal intent cannot hold.
var struckDigits = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

// struckSign is the sign a token shows with a slash through it, "" for any other token.
func struckSign(text string) string {
	if signs := mathml.StruckSigns(text); len(signs) > 0 {
		return signs[0]
	}
	return ""
}

// struckSpeech are the words of a sign with a slash through it; known is false when the sign has none.
func struckSpeech(text string) (words string, known bool) {
	if words, ok := struckWords[text]; ok {
		return words, true
	}
	sign := struckSign(text)
	for _, relations := range [][]spokenSigns{struckRelations, rareStruck} {
		for _, relation := range relations {
			if sign != "" && strings.Contains(relation.signs, sign) {
				return "not " + relation.words, true
			}
		}
	}
	if character, _ := utf8.DecodeRuneInString(norm.NFKC.String(sign)); character >= '0' && character <= '9' {
		return "slashed " + struckDigits[character-'0'], true
	}
	reader := &speaker{}
	name := joinedSpeech(reader.piece(sign)).text
	switch {
	case reader.failed || name == "" || strings.ContainsAny(sign, uncertainLetters):
		return struckUnnamed, false
	case mathml.IsRelation(sign):
		return "not " + name, true
	}
	return "slashed " + name, true
}

// struckIntent is the literal of a token whose sign has no negated character of its own.
func struckIntent(text string) (string, bool) {
	if utf8.RuneCountInString(text) < 2 || struckSign(text) == "" {
		return "", false
	}
	words, _ := struckSpeech(text)
	return strings.ReplaceAll(words, " ", "-"), true
}
