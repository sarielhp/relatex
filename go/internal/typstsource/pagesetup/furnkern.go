package pagesetup

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Kerned furniture words: the layout cuts a line into words where the PDF shows a gap, an
// interword space or a kern alike, and the writer joined a segment's words with spaces.
// beamer's folio "1/8" (\insertframenumber\,/\,\inserttotalframenumber, the
// totalframenumber template) is three layout words set apart by thin kerns, and printed
// as "1 / 8" it read as three words where LaTeX's read as one (case 20261216-paren-footline).
// The recorded row tells the two apart: the collector writes a space for interword glue,
// never for a kern. Two words one row holds with no space between them are joined by
// furnKernSpace; at a row boundary or a recorded space they stay apart by a space.

// furnKernSpace is the gap printed for a kern between two words: LaTeX's \, (\thinspace,
// latex.ltx: \kern .16667em in text), the kern beamer's folio and most hand-set text
// kerns use; the record does not hold the kern's width. The semicolon ends the call, so a
// word that starts with a parenthesis or bracket is not read as its arguments.
const furnKernSpace = "#h(0.16667em);"

// furnMarkKerned marks the line's words set apart from the previous word by a kern: the
// previous word ends and this one starts inside one of the chosen rows (the line's text,
// in order) with no white space between them there. Nothing is marked when the words do
// not spell the rows' text exactly.
func furnMarkKerned(line []furnWord, rows []string, chosen []int) {
	for index := range line {
		line[index].kerned = false
	}
	// spaced[k]: compact byte k of the rows' text starts a row or follows white space.
	spaced := []bool{}
	for _, index := range chosen {
		gap := true
		for _, char := range norm.NFKC.String(rows[index]) {
			if unicode.IsSpace(char) {
				gap = true
				continue
			}
			for range len(string(char)) {
				spaced = append(spaced, gap)
				gap = false
			}
		}
	}
	starts := make([]int, len(line))
	offset := 0
	for index, word := range line {
		starts[index] = offset
		offset += len(furnCompact(word.text))
	}
	if offset != len(spaced) {
		return
	}
	for index := 1; index < len(line); index++ {
		line[index].kerned = starts[index] < len(spaced) && !spaced[starts[index]]
	}
}

// join is the segment's word markup joined as LaTeX set the words: a kerned word follows
// its predecessor at furnKernSpace, any other at a space.
func (s furnSegment) join(parts []string) string {
	var builder strings.Builder
	for index, part := range parts {
		if index > 0 {
			if index < len(s.kerned) && s.kerned[index] {
				builder.WriteString(furnKernSpace)
			} else {
				builder.WriteString(" ")
			}
		}
		builder.WriteString(part)
	}
	return builder.String()
}
