package paperdoc

import (
	"regexp"
	"strings"
	"unicode"
)

// ChapterNumber is the number a chapter heading opens with: the whole heading ("1", "A"), its
// first word when a period ends it ("1. Introduction", "A. Proofs") or when it is a number
// ("1 Introduction"), or the number or letter after a word such as the standard classes'
// "Chapter 1" and "Appendix A" (in any language: "Kapitel 1"); "" otherwise. The book split names
// its files with it; the printed heading-number shadow reads chapters and parts with it.
func ChapterNumber(heading string) string {
	words := strings.Fields(heading)
	switch {
	case len(words) == 1:
		return words[0]
	case len(words) > 1 && strings.HasSuffix(words[0], "."):
		return strings.TrimSuffix(words[0], ".")
	case len(words) > 1 && IsChapterDigits(words[0]):
		return words[0]
	case len(words) > 1 && isWord(words[0]):
		number := strings.TrimRight(words[1], ".:")
		if IsChapterDigits(number) || IsChapterLetter(number) {
			return number
		}
	}
	return ""
}

// IsChapterDigits is a chapter number of one to four digits.
func IsChapterDigits(text string) bool {
	if text == "" || len(text) > 4 {
		return false
	}
	for _, c := range text {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// IsChapterLetter is an appendix letter, one capital.
func IsChapterLetter(text string) bool {
	return len(text) == 1 && text[0] >= 'A' && text[0] <= 'Z'
}

// isWord is a word of letters only, such as "Chapter".
func isWord(text string) bool {
	for _, c := range text {
		if !unicode.IsLetter(c) {
			return false
		}
	}
	return text != ""
}

var (
	// ornament is what a class may print between a heading's number and its title: 1 \\ Title, 1.2 · Title, 1 | Title.
	trailingOrnament = regexp.MustCompile(`\s+[\\∖|∣·•⋅∙–—]+(?:\s*[\\∖|∣·•⋅∙–—]+)*\s*$`)
	headingOrnament  = regexp.MustCompile(`^(` + sureNumber + `)(?:\s+[\\∖|∣·•⋅∙]+)+\s+(\p{L})`)
	letterOrnament   = regexp.MustCompile(`^(\p{Lu})(?:\s+[\\∖]+)+\s+(\p{L})`)
)

// sureNumber is a heading's number that cannot be a word of its title. One capital may be (A · B testing, P | Q and R): behind it only the
// backslashes of a class are an ornament.
const sureNumber = `(?:\d{1,4}|\p{Lu}\.\d{1,4})(?:\.\d{1,4})*\.?|\p{Lu}\.`

var (
	numberBefore     = regexp.MustCompile(`^\s*(?:` + sureNumber + `)\s*[\p{Ll}𝑎-𝑧]?\s*$`)
	ornamentAlone    = regexp.MustCompile(`^[\s\\∖|∣·•⋅∙]+$`)
	letterBefore     = regexp.MustCompile(`^\s*\p{Lu}\s*$`)
	backslashesAlone = regexp.MustCompile(`^[\s\\∖]+$`)
)

// IsOrnament is whether a formula of a heading is the ornament behind its number, the heading's text before it being the number, or the
// number and a letter: 1 \\ Title, 1.1i · Title (books/0010, books/0011).
func IsOrnament(before, formula string) bool {
	return ornamentAlone.MatchString(formula) && numberBefore.MatchString(before) ||
		backslashesAlone.MatchString(formula) && letterBefore.MatchString(before)
}

// NumberAlone is a printed heading number without the ornament behind it.
func NumberAlone(number string) string {
	if alone := trailingOrnament.ReplaceAllString(number, ""); strings.TrimSpace(alone) != "" {
		return alone
	}
	return number
}

// HeadingAloud is a heading's wording as it is said: without the ornament between its number and its title.
func HeadingAloud(heading string) string {
	return letterOrnament.ReplaceAllString(headingOrnament.ReplaceAllString(heading, "$1 $2"), "$1 $2")
}
