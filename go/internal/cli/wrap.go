package cli

import (
	"strings"
	"unicode/utf8"
)

// minWrapWidth is the narrowest column wrapHanging wraps to: a narrow terminal still reads a
// few words a line instead of one character a line.
const minWrapWidth = 40

// visibleWidth is how many columns text shows: runes, with ANSI CSI escape sequences (ESC [ ...
// a final byte) taking none.
func visibleWidth(text string) int {
	width := 0
	for index := 0; index < len(text); {
		if text[index] == '\x1b' && index+1 < len(text) && text[index+1] == '[' {
			index += 2
			for index < len(text) {
				character := text[index]
				index++
				if character >= 0x40 && character <= 0x7e {
					break
				}
			}
			continue
		}
		_, size := utf8.DecodeRuneInString(text[index:])
		index += size
		width++
	}
	return width
}

// wrapParagraph wraps prose to width columns, with no prefix.
func wrapParagraph(text string, width int) string {
	return wrapHanging("", "", text, width)
}

// wrapHanging wraps text to width columns: the first line begins with firstPrefix, later lines
// with contPrefix. Words break at spaces and never inside a word (a long path or URL stays
// whole); explicit newlines and blank lines are kept. A width of 0 or less leaves the text as it
// is, so pipes, scripts and tests see what they always saw.
func wrapHanging(firstPrefix, contPrefix, text string, width int) string {
	if width > 0 && width < minWrapWidth {
		width = minWrapWidth
	}
	lines := strings.Split(text, "\n")
	var out strings.Builder
	for index, line := range lines {
		if index > 0 {
			out.WriteByte('\n')
		}
		prefix := contPrefix
		if index == 0 {
			prefix = firstPrefix
		}
		if width <= 0 {
			out.WriteString(prefix)
			out.WriteString(line)
			continue
		}
		writeWrappedLine(&out, prefix, contPrefix, line, width)
	}
	return out.String()
}

// writeWrappedLine writes one source line under prefix, later lines under contPrefix.
func writeWrappedLine(out *strings.Builder, firstPrefix, contPrefix, line string, width int) {
	words := strings.Fields(line)
	if len(words) == 0 {
		out.WriteString(strings.TrimRight(firstPrefix, " \t"))
		return
	}
	out.WriteString(firstPrefix)
	column := visibleWidth(firstPrefix)
	written := false
	for _, word := range words {
		wordWidth := visibleWidth(word)
		switch {
		case !written:
			out.WriteString(word)
			column += wordWidth
			written = true
		case column+1+wordWidth <= width:
			out.WriteByte(' ')
			out.WriteString(word)
			column += 1 + wordWidth
		default:
			out.WriteByte('\n')
			out.WriteString(contPrefix)
			out.WriteString(word)
			column = visibleWidth(contPrefix) + wordWidth
		}
	}
}

// wrapIndented wraps text under a prefix, later lines aligned with the text after it.
func wrapIndented(prefix, text string, width int) string {
	return wrapHanging(prefix, strings.Repeat(" ", visibleWidth(prefix)), text, width)
}

// wrapText wraps each line of an already laid-out human output that is wider than width, keeping
// its indentation for the continuation lines; shorter lines are untouched.
func wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if visibleWidth(line) <= width {
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		lines[index] = wrapHanging(indent, indent, strings.TrimLeft(line, " \t"), width)
	}
	return strings.Join(lines, "\n")
}
