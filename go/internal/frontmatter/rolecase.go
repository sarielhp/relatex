package frontmatter

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A class that prints a role in capitals (amsart's \uppercasenonmath\@title, \MakeUppercase{\authors}) prints no letter
// of the author's own case. Its profile records the value as the author typed it (the role fact's typed text: TeX typed
// the argument in a scratch box just before the class changed its case, tex/relatex-external.sty \ltd@role@typed). The
// printed case is a style; the typed text is the value, where its letters are the printed ones in capitals.

// typedText is a role fact's typed text with its scripts written as "^" and "_" (a run of several characters braced),
// "" when the fact records none.
func typedText(fact RoleFact) string {
	text := fact.Typed.Text
	scripts := fact.Typed.Scripts
	characters := []rune(text)
	if len(characters) != len(scripts) {
		return strings.TrimSpace(text)
	}
	var builder strings.Builder
	for at := 0; at < len(characters); {
		mark := scripts[at]
		end := at + 1
		for end < len(characters) && scripts[end] == mark {
			end++
		}
		run := string(characters[at:end])
		switch {
		case mark == '-':
			builder.WriteString(run)
		case end-at > 1:
			builder.WriteString(string(mark) + "{" + run + "}")
		default:
			builder.WriteString(string(mark) + run)
		}
		at = end
	}
	return strings.TrimSpace(builder.String())
}

// letterKey is a text's letters and digits in capitals, and the byte offset in text of each.
func letterKey(text string) ([]rune, []int) {
	var key []rune
	var offsets []int
	for offset, character := range text {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			key = append(key, []rune(strings.ToUpper(string(character)))...)
			for len(offsets) < len(key) {
				offsets = append(offsets, offset)
			}
		}
	}
	return key, offsets
}

// typedTitle is the typed title when its letters are the printed title's in capitals (a formula, which the class does
// not change, may hold any letters where the printed text has its mark); "" otherwise.
func typedTitle(printed, typed string) string {
	if typed == "" {
		return ""
	}
	parts := strings.Split(printed, formulaMark)
	pattern := make([]string, len(parts))
	for index, part := range parts {
		key, _ := letterKey(part)
		pattern[index] = regexp.QuoteMeta(string(key))
	}
	key, _ := letterKey(typed)
	if regexp.MustCompile(`\A` + strings.Join(pattern, `.*`) + `\z`).MatchString(string(key)) {
		return typed
	}
	return ""
}

// typedNames finds each printed name in the typed names, in order: the stretch of typed text whose letters are the
// name's in capitals; "" for a name not found.
func typedNames(printed []string, typed string) []string {
	key, offsets := letterKey(typed)
	names := make([]string, len(printed))
	from := 0
	for index, name := range printed {
		want, _ := letterKey(name)
		at := runeSearch(key, want, from)
		if len(want) == 0 || at < 0 {
			continue
		}
		last := at + len(want) - 1
		_, size := utf8.DecodeRuneInString(typed[offsets[last]:])
		names[index] = typed[offsets[at] : offsets[last]+size]
		from = last + 1
	}
	return names
}

// ownCaseNames are the authors' names in the author's case, index by index ("" for a printed name the typed names do not
// hold, or one printed with a lower-case letter: it is as typed), when the profile records the typed names; nil
// otherwise. The role's style can miss the capitals: a line of the role the author set in lower case themselves
// (papers/0144's \MakeLowercase e-mail line) leaves the role with a lower-case letter, the names still in capitals.
func (s RoleFront) ownCaseNames() []string {
	if s.NamesTyped == "" {
		return nil
	}
	printed := make([]string, len(s.Authors))
	for index, author := range s.Authors {
		printed[index] = author.Name
	}
	names := typedNames(printed, s.NamesTyped)
	for index, name := range printed {
		if strings.ContainsFunc(name, unicode.IsLower) {
			names[index] = ""
		}
	}
	return names
}

// capitals is whether a printed text holds letters and no lower-case one.
func capitals(text string) bool {
	return strings.ContainsFunc(text, unicode.IsUpper) && !strings.ContainsFunc(text, unicode.IsLower)
}

// runeSearch is the index of want in key at or after from, -1 when absent.
func runeSearch(key, want []rune, from int) int {
	for start := from; start+len(want) <= len(key); start++ {
		if string(key[start:start+len(want)]) == string(want) {
			return start
		}
	}
	return -1
}
