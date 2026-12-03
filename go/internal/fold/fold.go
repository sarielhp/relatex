// Package fold holds the text folds the product reads printed text through, once: the asterisk
// operator, the hyphen characters, the minus sign and runs of spaces (decision 196 item 4). Each
// fold is a named function with conformance vectors in profiles/normalisation-vectors.json that the
// Go tests (fold_test.go) and the Ruby checker (lib/relatex/fold.rb, test/fold_test.rb) both run.
//
// The folds are deliberately not one rule: the hyphen sets differ by purpose (a line-break hyphen,
// the hyphens a printed tag drops, the hyphen variants a font prints as a hyphen), and the two
// space folds differ in what counts as a space. Each call site keeps the fold it had; unifying
// them is a separate decision.
package fold

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Asterisk reads the asterisk operator U+2217 (\textasteriskcentered, $\ast$) as the plain asterisk
// the font prints for it (Times in T1). Evidence.same_mark? is the Ruby twin.
func Asterisk(text string) string { return strings.ReplaceAll(text, "∗", "*") }

// Minus reads the minus sign U+2212 as the hyphen-minus.
func Minus(text string) string { return strings.ReplaceAll(text, "−", "-") }

// HyphenVariants reads the hyphen U+2010 and the non-breaking hyphen U+2011 as the hyphen-minus the
// font prints for them.
func HyphenVariants(text string) string {
	return strings.NewReplacer("\u2010", "-", "\u2011", "-").Replace(text)
}

var tagHyphens = strings.NewReplacer("-", "", "−", "", "\u2010", "", "′", "'", "’", "'", "∗", "*")

// PlainTag folds what a printed equation tag and its recorded number spell differently: a math
// italic letter is its plain letter (NFKC), the hyphens (hyphen-minus, minus, U+2010) are dropped,
// a prime or typographic apostrophe is the apostrophe ($A'$ prints A′), and the asterisk operator (U+2217, TeX's
// `*` in math: \tag{$*$} prints (∗)) is the asterisk.
func PlainTag(text string) string { return tagHyphens.Replace(norm.NFKC.String(text)) }

var printedPunctuation = strings.NewReplacer("′", "'", "’", "'", "−", "-", "‐", "-", "‑", "-")

// PrintedText folds the text the collector saw a label number or note mark print (collector step 3,
// docs/reviews/collector-2026-11.md) into the one form the product stores and reads it in: NFKC (a
// math italic letter is its plain letter), a prime or typographic apostrophe as the apostrophe, the
// minus sign and the hyphen variants as the hyphen-minus, runs of white space as one space, trimmed.
// Unlike PlainTag it keeps the hyphens: it is what the document shows, not a comparison key.
func PrintedText(text string) string {
	return strings.TrimSpace(SqueezeSpace(printedPunctuation.Replace(norm.NFKC.String(text)), " "))
}

// lineBreakHyphens are the characters TeX adds at a line break: hyphen-minus, U+2010, soft hyphen.
var lineBreakHyphens = []string{"-", "\u2010", "\u00ad"}

// LineBreakHyphens is the set of strings that mark a hyphen TeX added at a line break. Each
// caller gets its own copy, so changing the returned slice cannot corrupt later readings.
func LineBreakHyphens() []string { return slices.Clone(lineBreakHyphens) }

// IsLineBreakHyphen is whether r is one of the line-break hyphen characters.
func IsLineBreakHyphen(r rune) bool { return r == '-' || r == '\u2010' || r == '\u00ad' }

// TrimLineBreakHyphen drops one trailing line-break hyphen character (/[-\u2010\u00ad]\z/).
func TrimLineBreakHyphen(text string) string {
	last, size := utf8.DecodeLastRuneInString(text)
	if size == 0 || !IsLineBreakHyphen(last) {
		return text
	}
	return text[:len(text)-size]
}

// SqueezeSpace is gsub(/[[:space:]]+/, replacement): every run of Unicode white space becomes
// replacement, and a run at either end too.
func SqueezeSpace(text, replacement string) string {
	return squeeze(text, replacement, unicode.IsSpace)
}

// SqueezeASCIISpace is gsub(/\s+/, replacement) with Go's \s: runs of the ASCII white space
// space, tab, newline, form feed and carriage return become replacement (not the vertical tab and
// not the no-break space, which SqueezeSpace folds).
func SqueezeASCIISpace(text, replacement string) string {
	return squeeze(text, replacement, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\f' || r == '\r'
	})
}

func squeeze(text, replacement string, isSpace func(rune) bool) string {
	var out strings.Builder
	out.Grow(len(text))
	space := false
	for _, character := range text {
		if isSpace(character) {
			space = true
			continue
		}
		if space {
			out.WriteString(replacement)
			space = false
		}
		out.WriteRune(character)
	}
	if space {
		out.WriteString(replacement)
	}
	return out.String()
}
