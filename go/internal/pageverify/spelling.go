package pageverify

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// One spelling for a sign of print and page (spelling.rb): the letter without its alphabet, one character
// for the forms Unicode has of the same printed sign, and the alphabet by itself, in print from the font,
// on the page from the character and its style.

// greekForms are the other forms of letters a Greek alphabet ends with: two different printed signs.
var greekForms = []string{"ϵ", "ϑ", "ϰ", "ϕ", "ϱ", "ϖ"}

const formsFrom = 52

func isLetter(char string) bool {
	return strings.IndexFunc(char, func(r rune) bool { return unicode.In(r, unicode.L, unicode.N) }) >= 0
}

// spell is the spellings a sign of either side is compared by: one, or several for a sign that TeX sets of several.
func spell(text string) []string {
	text = strings.Map(func(r rune) rune {
		if r >= 0xFE00 && r <= 0xFE0F {
			return -1
		}
		return r
	}, text)
	if parts, ok := composed[same(text)]; ok {
		return parts
	}
	if oneRune(text) && (greekForm(text) != "" || pieces[text] != "" || sameSigns[text] != "") {
		return []string{same(text)}
	}
	parts := []rune(strings.ReplaceAll(norm.NFKD.String(text), " ", ""))
	// A line through a sign is set before it.
	if len(parts) > 0 && parts[len(parts)-1] == '\u0338' {
		parts = append([]rune{'\u0338'}, parts[:len(parts)-1]...)
	}
	var spelled []string
	for _, r := range parts {
		char := same(string(r))
		if own, ok := composed[char]; ok {
			spelled = append(spelled, own...)
			continue
		}
		spelled = append(spelled, char)
	}
	return spelled
}

func oneRune(text string) bool {
	count := 0
	for range text {
		count++
	}
	return count == 1
}

func same(char string) string {
	form := ""
	if oneRune(char) {
		form = greekForm(char)
	}
	switch {
	case form != "":
		char = form
	case pieces[char] != "":
		char = pieces[char]
	}
	if plain, ok := sameSigns[char]; ok {
		return plain
	}
	return char
}

// greekForm is the plain form of a sign that is the other form of a Greek letter, "" for any other.
func greekForm(char string) string {
	if slices.Contains(greekForms, char) {
		return char
	}
	code := []rune(char)[0]
	if code < greekStarts[0].start || code >= digitStarts[0].start {
		return ""
	}
	start := greekStarts[0].start
	for _, own := range greekStarts {
		if own.start <= code {
			start = own.start
		}
	}
	if at := int(code - start); at >= formsFrom && at-formsFrom < len(greekForms) {
		return greekForms[at-formsFrom]
	}
	return ""
}

// alphabetOf is the alphabets the character itself is in.
func alphabetOf(text string) Alphabet {
	if text == "" {
		return 0
	}
	code := []rune(text)[0]
	if code < 0x1D400 || code > 0x1D7FF {
		return olderLetters[code]
	}
	starts := latinStarts
	switch {
	case code >= digitStarts[0].start:
		starts = digitStarts
	case code >= greekStarts[0].start:
		starts = greekStarts
	}
	var found Alphabet
	for _, own := range starts {
		if own.start <= code {
			found = own.alphabet
		}
	}
	return found
}
