package frontmatter

import (
	"regexp"
	"strings"
)

// copiedIn is whether the span's text is a copy of text the owner's spans hold: the same letters (copyKey), and whole
// words of it (a line "India" is no copy of the words of "Indian Institute of Technology", papers4/1084). The spaced
// texts keep the words apart.
func copiedIn(span roleSpan, plain, marked, spacedPlain string) bool {
	text := withoutMarkText(span.text)
	// A run of marks ("a,b,c,d,") copies the marks the owner prints; only a word has to be whole words.
	if !wordBound(text, spacedPlain) {
		return false
	}
	return strings.Contains(plain, copyKey(text)) || strings.Contains(marked, copyKey(markText(span.text)))
}

// printedWordRun is a word: three letters in a row.
var printedWordRun = regexp.MustCompile(`\pL{3}`)

// wordBound is whether a copy's text may stand for words of the haystack: a text with a word of its own must be whole
// words of it (wordsIn); a fragment of fewer letters (the "FO" a box measured of a title line's "FOR", papers6/0471) is
// no word and is a copy wherever its letters lie.
func wordBound(text, haystack string) bool {
	return !printedWordRun.MatchString(text) || wordsIn(text, haystack)
}

// wordsIn is whether the words of the text are among the words of the haystack, in a row, on word boundaries.
func wordsIn(text, haystack string) bool {
	key := copyKey(text)
	if key == "" {
		return true
	}
	var pattern strings.Builder
	pattern.WriteString(`(?:\A|[^\pL\pN])`)
	for _, r := range key {
		pattern.WriteString(regexp.QuoteMeta(string(r)) + `\s*`)
	}
	pattern.WriteString(`(?:[^\pL\pN]|\z)`)
	return regexp.MustCompile(pattern.String()).MatchString(formulaSeparators.Replace(haystack))
}
