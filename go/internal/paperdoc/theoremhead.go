package paperdoc

import (
	"regexp"
	"strings"
)

// theoremNote is TypstSourceBlocks::NOTE: a parenthesized or bracketed theorem note.
const theoremNote = `\(([^()]*(?:\([^()]*\)[^()]*)*)\)|\[([^\[\]]*)\]`

// TheoremHeadPattern reads a theorem head opening with title, as the Typst writer reads it: the title, a number, a
// note and the punctuation (groups 1 to 4: title, number, parenthesized note, bracketed note).
func TheoremHeadPattern(title string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\A[ \t\n\v\f\r]*(` + regexp.QuoteMeta(title) + `)(?:[ \t\n\v\f\r]+([\p{L}\p{N}]+(?:\.[\p{L}\p{N}]+)*))?` +
		`[ \t\n\v\f\r]*(?:` + theoremNote + `)?[ \t\n\v\f\r]*[.:]?[ \t\n\v\f\r]*`)
}

// TheoremHead is the head a theorem's first paragraph opens with, read by TheoremHeadPattern with the theorem's
// recorded name, trimmed ("" for no name or no match): the derivation the collector's printed theorem heads are
// compared with (reading.ShadowTheoremHeads). The Typst writer reads a theorem without a name by its first word.
func TheoremHead(text, title string) string {
	if title == "" {
		return ""
	}
	match := TheoremHeadPattern(title).FindStringIndex(text)
	if match == nil {
		return ""
	}
	return strings.TrimSpace(text[match[0]:match[1]])
}

// NumberFirstHeadPattern reads a theorem head that prints its number before its name ("3.2. Theorem.", "1.3 Theorem
// (Key)."): amsthm's \swapnumbers and its likes. Groups 1 to 4: number, title, parenthesized note, bracketed note.
func NumberFirstHeadPattern(title string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\A[ \t\n\v\f\r]*([\p{L}\p{N}]+(?:\.[\p{L}\p{N}]+)*)\.?[ \t\n\v\f\r]+(` + regexp.QuoteMeta(title) + `)` +
		`[ \t\n\v\f\r]*(?:` + theoremNote + `)?[ \t\n\v\f\r]*[.:]?[ \t\n\v\f\r]*`)
}
