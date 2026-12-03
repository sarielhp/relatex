package evidence

// frozen: legacy reading for streams without printed-0.1 (collector step 3); no new cases.

import (
	"regexp"
	"strings"
)

// The characters a printed number shows when its auxiliary record wraps them in markup that prints
// only its argument (the Go side of lib/relatex/printed_markup.rb). TeX semantics: a group (braces)
// contributes its content and nothing else; a colour command changes ink, not glyphs; \hbox and
// \mbox typeset their argument, which prints it; a \raise shifts the box after it; \- is a
// discretionary hyphen, which prints nothing unless the line breaks there; and \textit, \textbf,
// \textrm, \textsf, \texttt, \textup, \textsl, \textmd, \textsc, \textnormal and \emph each print the
// one group they are handed in that face. Anything else (another control sequence, math, an
// unbalanced group) has no print this code can vouch for, so the number is not read.

var (
	markupLiteral = regexp.MustCompile(`\A[0-9A-Za-z.()\[\]/:*'+ -]+\z`)
	markupColour  = regexp.MustCompile(`\A[A-Za-z0-9!.]+\z`)
	markupControl = regexp.MustCompile(`\A\\([A-Za-z]+)`)
	markupDimen   = regexp.MustCompile(`\A-?[0-9]*\.?[0-9]+(?:pt|ex|em)`)
	markupFonts   = map[string]bool{"textit": true, "textbf": true, "textrm": true, "textsf": true, "texttt": true,
		"textup": true, "textsl": true, "textmd": true, "textsc": true, "textnormal": true, "emph": true}
)

// printedMarkup is the text the number prints, or nil when it holds markup outside the shapes above.
func printedMarkup(number string) *string {
	text, ok := renderMarkup(strings.TrimSpace(number))
	if !ok || text == "" {
		return nil
	}
	return &text
}

func renderMarkup(text string) (string, bool) {
	var result strings.Builder
	for cursor := 0; cursor < len(text); {
		var ok bool
		switch character := text[cursor]; {
		case character == '\\':
			cursor, ok = markupCommand(text, cursor, &result)
		case character == '{':
			cursor, ok = markupGroup(text, cursor, &result)
		case markupLiteral.MatchString(text[cursor : cursor+1]):
			result.WriteByte(character)
			cursor, ok = cursor+1, true
		}
		if !ok {
			return "", false
		}
	}
	return result.String(), true
}

// markupGroup renders the group at cursor into result; the offset after it.
func markupGroup(text string, cursor int, result *strings.Builder) (int, bool) {
	content, next, ok := markupGroupText(text, cursor)
	if !ok {
		return 0, false
	}
	printed, ok := renderMarkup(strings.TrimSpace(content))
	if !ok || printed == "" {
		return 0, false
	}
	result.WriteString(printed)
	return next, true
}

func skipMarkupSpaces(text string, cursor int) int {
	for cursor < len(text) && strings.ContainsRune(" \t\n\r", rune(text[cursor])) {
		cursor++
	}
	return cursor
}

// markupCommand renders the control sequence at cursor; TeX drops spaces after a control word, and
// the argument group follows them.
func markupCommand(text string, cursor int, result *strings.Builder) (int, bool) {
	if strings.HasPrefix(text[cursor:], `\-`) {
		return cursor + 2, true
	}
	match := markupControl.FindStringSubmatch(text[cursor:])
	if match == nil {
		return 0, false
	}
	name := match[1]
	cursor = skipMarkupSpaces(text, cursor+len(match[0]))
	if name == "raise" {
		dimen := markupDimen.FindString(text[cursor:])
		if dimen == "" {
			return 0, false
		}
		return skipMarkupSpaces(text, cursor+len(dimen)), true
	}
	if name == "color" || name == "textcolor" {
		colour, next, ok := markupGroupText(text, cursor)
		if !ok || !markupColour.MatchString(colour) {
			return 0, false
		}
		if name == "color" {
			return next, true
		}
		cursor = next
	} else if !markupFonts[name] && name != "hbox" && name != "mbox" {
		return 0, false
	}
	argument, next, ok := markupGroupText(text, cursor)
	if !ok || !markupLiteral.MatchString(argument) {
		return 0, false
	}
	result.WriteString(argument)
	return next, true
}

// markupGroupText: TeX's group at cursor, its content and the offset after it; braces balance
// except where a backslash escapes the next character.
func markupGroupText(text string, cursor int) (string, int, bool) {
	if cursor >= len(text) || text[cursor] != '{' {
		return "", 0, false
	}
	depth := 0
	for index := cursor; index < len(text); index++ {
		switch text[index] {
		case '\\':
			index++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[cursor+1 : index], index + 1, true
			}
		}
	}
	return "", 0, false
}
