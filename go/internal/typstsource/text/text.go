// Package text holds the Typst writer's string helpers (decision 204): Ruby-compatible stripping, sizes and
// case, Typst string and markup escaping, label names and the comparable form of a printed number. It is a leaf:
// it imports nothing of the writer, so every construct package may use it.
package text

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// Markup is TypstSource::MARKUP: characters with a meaning of their own in Typst markup.
const Markup = "\\#*_`$<>@[]~\"'"

// rubySpace is the whitespace Ruby's String#strip removes (NUL included, on both sides).
const rubySpace = " \t\n\v\f\r\x00"

// Strip removes the whitespace Ruby's String#strip removes from both ends.
func Strip(text string) string { return strings.Trim(text, rubySpace) }

// Rstrip removes the whitespace Ruby's String#rstrip removes from the end.
func Rstrip(text string) string { return strings.TrimRight(text, rubySpace) }

// PtrText is the text a pointer holds, or the empty string for nil.
func PtrText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// TypstString is TypstSource.string: a Typst string literal.
func TypstString(value string) string {
	return `"` + stringEscapes.Replace(value) + `"`
}

// stringEscapes: a string literal's escapes; the writer's float-note marks (typstinline.FloatNoteOpen and the next
// two) are written as escapes, so a model string never carries one into the source.
var stringEscapes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`,
	"\x1d", `\u{1d}`, "\x1e", `\u{1e}`, "\x1f", `\u{1f}`)

// Escape is TypstSource.escape(text, brackets: true).
func Escape(text string) string { return EscapeBrackets(text, true) }

// EscapeBrackets is TypstSource.escape: every character with a meaning of its own is escaped,
// nothing else. Brackets the caller knows to be balanced may stay: balanced brackets are text
// to Typst. A comment opener, a dash ligature, a minus sign and an ellipsis read as text.
func EscapeBrackets(text string, brackets bool) string {
	var builder strings.Builder
	for _, char := range text {
		if char >= '\x1d' && char <= '\x1f' {
			// The writer's float-note marks (typstinline.FloatNoteOpen and the next two) never come from the model.
			continue
		}
		if strings.ContainsRune(Markup, char) && (brackets || (char != '[' && char != ']')) {
			builder.WriteByte('\\')
		}
		builder.WriteRune(char)
	}
	escaped := []rune(builder.String())
	escaped = InsertBefore(escaped, func(runes []rune, at int) bool {
		return runes[at] == '/' && at+1 < len(runes) && (runes[at+1] == '/' || runes[at+1] == '*')
	})
	escaped = InsertBefore(escaped, func(runes []rune, at int) bool {
		if runes[at] != '-' || at+1 >= len(runes) {
			return false
		}
		if runes[at+1] == '-' || runes[at+1] == '?' { // "-?" is a soft hyphen
			return true
		}
		return IsDigit(runes[at+1]) && (at == 0 || !LetterOrNumber(runes[at-1]))
	})
	escaped = InsertBefore(escaped, func(runes []rune, at int) bool {
		return runes[at] == '.' && at+2 < len(runes) && runes[at+1] == '.' && runes[at+2] == '.'
	})
	return string(escaped)
}

// InsertBefore is gsub(/X(?=...)/, '\\X') for a one-character match: a backslash before
// every character the test accepts, the tests seeing the text before any insertion.
func InsertBefore(runes []rune, test func([]rune, int) bool) []rune {
	result := make([]rune, 0, len(runes))
	for at, char := range runes {
		if test(runes, at) {
			result = append(result, '\\')
		}
		result = append(result, char)
	}
	return result
}

// ProtectStart is TypstSource.protect_start: a paragraph's first characters must not start
// a heading, list, enum or term. Typst also reads a run of '=' as a heading ("== X"), a
// lone marker at the end as its (empty) heading or list item, and a tab or newline as the
// space after the marker: all are escaped here (slides/0018: a cell "= RHS" became a
// heading). A marker glued to its text ("=X", "-x", "1.x") is plain text and stays bare,
// so ordinary text keeps its readable form.
func ProtectStart(text string) string {
	return ProtectLineStart(text, 0)
}

// ProtectLineStart escapes the marker at runes[start] (after any spaces) when it opens a
// heading, list item, enum item or term there: '=' runs, '-', '+', '/', and digits + '.'.
func ProtectLineStart(text string, start int) string {
	runes := []rune(text)
	if start < 0 || start > len(runes) {
		return text
	}
	at := start
	for at < len(runes) && (runes[at] == ' ' || runes[at] == '\t') {
		at++
	}
	if at >= len(runes) {
		return text
	}
	// heading: '=' (a run of them) followed by space, tab, newline or the end.
	if runes[at] == '=' {
		end := at
		for end < len(runes) && runes[end] == '=' {
			end++
		}
		if end >= len(runes) || IsSpace(runes[end]) {
			return string(append(append(append([]rune{}, runes[:at]...), '\\'), runes[at:]...))
		}
		return text
	}
	if strings.ContainsRune("-+/", runes[at]) && (at+1 >= len(runes) || IsSpace(runes[at+1])) {
		// "--" is a dash ligature (escapeBrackets already writes "\--"), never a list: the
		// escaped form's first '-' is preceded by '\', so it is not at the line start.
		return string(append(append(append([]rune{}, runes[:at]...), '\\'), runes[at:]...))
	}
	digits := at
	for digits < len(runes) && IsDigit(runes[digits]) {
		digits++
	}
	if digits > at && digits < len(runes) && runes[digits] == '.' &&
		(digits+1 >= len(runes) || IsSpace(runes[digits+1])) {
		return string(append(append(append([]rune{}, runes[:digits]...), '\\'), runes[digits:]...))
	}
	return text
}

// ProtectMarkup escapes a line-start marker wherever the assembled markup starts a new
// line: after a hard break (" \" produced by a line-break span), after a real newline a
// block join left in the text, and at the very start. escape() already handles '#', '<',
// '@', '*', '_', '`', '$', '~', '\', '"' and the comment openers "//" and "/*" everywhere,
// so only the block markers handled by protectStart remain, and only where Typst parses
// them: mid-line they are ordinary text and stay bare. A marker after a hard break that
// still has text of its line before it on the same source line ("x \ - dash") is not at a
// line start in Typst's parse either, so only a marker that opens the line is escaped.
// Markup inside a string literal or a math span is not text and is left alone.
func ProtectMarkup(text string) string {
	runes := []rune(ProtectLineStart(text, 0))
	// Scan for hard breaks and newlines outside strings and math, remembering the output
	// positions to protect (escapes are inserted after the scan, so indices stay valid).
	var starts []int
	inString, inMath := false, false
	for i := 0; i < len(runes); i++ {
		char := runes[i]
		if char == '\\' && i+1 < len(runes) {
			// A backslash pairs with the next character: "\\", "\"", "\$" are escaped text
			// (or string/math content), never a string or math delimiter or a break; only
			// a backslash and a space or newline outside strings and math is a hard break.
			if next := runes[i+1]; !inString && !inMath && (next == ' ' || next == '\n') {
				starts = append(starts, i+2)
			}
			i++
			continue
		}
		switch {
		case inString:
			inString = char != '"'
		case char == '"' && !inMath:
			inString = true
		case char == '$':
			inMath = !inMath
		case char == '\n' && !inMath:
			starts = append(starts, i+1)
		}
	}
	// Back to front, so an inserted escape cannot stale a later start's index.
	for _, start := range slices.Backward(starts) {
		runes = []rune(ProtectLineStart(string(runes), start))
	}
	return string(runes)
}

// LabelName is TypstSource.label_name: a LaTeX label or citation key as a Typst label name:
// letters, digits, _ - . :, ending in a letter, digit or _ so @name cannot swallow the
// punctuation after it. Names that begin with "ltd-" are the writer's own.
func LabelName(name string) string {
	runes := []rune(name)
	for index, char := range runes {
		if !LetterOrNumber(char) && !strings.ContainsRune("_-.:", char) {
			runes[index] = '-'
		}
	}
	end := len(runes)
	for end > 0 && strings.ContainsRune(".:-", runes[end-1]) {
		end--
	}
	cleaned := string(runes[:end])
	if end == 0 || !(unicode.IsLetter(runes[0]) || runes[0] == '_') || strings.HasPrefix(cleaned, "ltd-") {
		cleaned = "l-" + cleaned
	}
	return cleaned
}

var (
	counterReset   = regexp.MustCompile(`\\global[ \t\n\v\f\r]*\\c@[A-Za-z0-9_]+[ \t\n\v\f\r]*[0-9]+[ \t\n\v\f\r]*\\relax[ \t\n\v\f\r]*`)
	appendixPrefix = regexp.MustCompile(`\A[ \t\n\v\f\r]*Appendix[ \t\n\v\f\r]+`)
	texSpaces      = regexp.MustCompile(`\\[,;: ]|~|\x{00A0}`)
	parenthesized  = regexp.MustCompile(`\A\((.*)\)\z`)
)

// ComparableNumber is TypstSource.comparable_number: a printed number as references compare
// it: TeX spaces as spaces, no trailing dot, no parentheses around it. A counter reset a
// class leaves in \@currentlabel and an "Appendix" prefix are not the number.
func ComparableNumber(value string) string {
	number := counterReset.ReplaceAllString(value, "")
	number = appendixPrefix.ReplaceAllString(number, "")
	number = Strip(Squeeze(texSpaces.ReplaceAllString(number, " "), ' '))
	number = strings.TrimSuffix(number, ".")
	return parenthesized.ReplaceAllString(number, "$1")
}

// Squeeze is String#squeeze(char).
func Squeeze(text string, char rune) string {
	var builder strings.Builder
	previous := false
	for _, current := range text {
		if current == char && previous {
			continue
		}
		previous = current == char
		builder.WriteRune(current)
	}
	return builder.String()
}

// IsSpace is Ruby's \s: ASCII whitespace with the vertical tab.
func IsSpace(char rune) bool {
	return char == ' ' || char == '\t' || char == '\n' || char == '\v' || char == '\f' || char == '\r'
}

// IsDigit reports whether char is an ASCII digit.
func IsDigit(char rune) bool { return char >= '0' && char <= '9' }

// LetterOrNumber reports whether char is a Unicode letter or number.
func LetterOrNumber(char rune) bool { return unicode.IsLetter(char) || unicode.IsNumber(char) }

// LeadingSpace counts the space characters at the start of runes.
func LeadingSpace(runes []rune) int {
	index := 0
	for index < len(runes) && IsSpace(runes[index]) {
		index++
	}
	return index
}

// Lead is text[/\A\s*/].
func Lead(text string) string {
	runes := []rune(text)
	return string(runes[:LeadingSpace(runes)])
}

// Trail is text[/\s*\z/].
func Trail(text string) string {
	runes := []rune(text)
	end := len(runes)
	for end > 0 && IsSpace(runes[end-1]) {
		end--
	}
	return string(runes[end:])
}

// Size is String#size: characters.
func Size(text string) int { return len([]rune(text)) }

// From is text[count..] in characters ("" past the end).
func From(text string, count int) string {
	runes := []rune(text)
	if count >= len(runes) {
		return ""
	}
	return string(runes[count:])
}

// Prefix is text[0, count] in characters.
func Prefix(text string, count int) string {
	runes := []rune(text)
	if count > len(runes) {
		count = len(runes)
	}
	if count < 0 {
		count = 0
	}
	return string(runes[:count])
}

// RuneOffset converts a byte offset of text to characters.
func RuneOffset(text string, offset int) int { return len([]rune(text[:offset])) }

// Fields is String#split with no argument: runs of ASCII whitespace separate words.
func Fields(text string) []string { return strings.FieldsFunc(text, IsSpace) }

var lower = cases.Lower(language.Und)

// Downcase is String#downcase: full Unicode case mapping.
func Downcase(text string) string { return lower.String(text) }

// DropTrailingBreaks takes such breaks away: a line break ending inline text says nothing (the text ends there) and, before the
// bracket that closes its content block, reads as an escaped bracket that leaves the block unclosed
// (headings, theorems and bibliography items ending in \\, papers/0173, papers3/0528, papers6/0284).
func DropTrailingBreaks(text string) string {
	for {
		trimmed := strings.TrimRight(text, " \t\n")
		if !strings.HasSuffix(trimmed, ` \`) && trimmed != `\` {
			return text
		}
		text = strings.TrimRight(strings.TrimSuffix(trimmed, `\`), " \t\n")
	}
}
