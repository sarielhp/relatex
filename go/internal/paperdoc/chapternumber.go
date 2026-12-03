package paperdoc

import (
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
