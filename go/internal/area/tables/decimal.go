package tables

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// decimalAlignment is the alignment of a number cell of a siunitx S column: the numbers sit on their decimal marker
// (decision 196, papers5/1411). The collector records the column's own letter in the table's preamble; a cell of braces
// ({>100k}) is text and keeps its column's kind.
const decimalAlignment = "d"

// plainNumber is a number siunitx sets on its marker: an optional sign, digits and one decimal marker.
var plainNumber = regexp.MustCompile(`^[+\-\x{2212}]?(\d+([.,]\d*)?|[.,]\d+)$`)

// columnLetters is the column letter of each column of a preamble as the collector recorded it ("l S[table-format=5.0] S l"
// is l, S twice, l): rules, @{} and !{} separators and >{} <{} modifiers are no column, *{n}{spec} repeats its spec. A nil
// result means the preamble could not be read.
func columnLetters(preamble string) []string {
	letters, ok := scanColumns(preamble)
	if !ok {
		return nil
	}
	return letters
}

func scanColumns(text string) ([]string, bool) {
	letters := []string{}
	for text != "" {
		letter := text[0]
		var ok bool
		switch letter {
		case ' ', '|', '\t', '\n':
			text = text[1:]
		case '@', '!', '>', '<':
			_, text, ok = bracedGroup(strings.TrimLeft(text[1:], " "))
			if !ok {
				return nil, false
			}
		case '*':
			letters, text, ok = repeatColumns(letters, text[1:])
			if !ok {
				return nil, false
			}
		default:
			letters = append(letters, string(letter))
			text = skipArguments(text[1:])
		}
	}
	return letters, true
}

// repeatColumns is *{n}{spec}: the columns of spec, n times.
func repeatColumns(letters []string, text string) ([]string, string, bool) {
	count, text, ok := bracedGroup(strings.TrimLeft(text, " "))
	if !ok {
		return nil, text, false
	}
	spec, text, ok := bracedGroup(strings.TrimLeft(text, " "))
	if !ok {
		return nil, text, false
	}
	times, err := strconv.Atoi(strings.TrimSpace(count))
	inner := columnLetters(spec)
	if err != nil || times < 0 || times > 64 || inner == nil {
		return nil, text, false
	}
	for range times {
		letters = append(letters, inner...)
	}
	return letters, text, true
}

// skipArguments drops the [options] and {arguments} written right after a column letter (S[table-format=5.0], p{2.7cm}).
func skipArguments(text string) string {
	for text != "" && (text[0] == '[' || text[0] == '{') {
		if text[0] == '[' {
			end := strings.IndexByte(text, ']')
			if end < 0 {
				return ""
			}
			text = text[end+1:]
			continue
		}
		_, after, ok := bracedGroup(text)
		if !ok {
			return ""
		}
		text = after
	}
	return text
}

// bracedGroup is the contents of the {group} text starts with and what follows it.
func bracedGroup(text string) (group, rest string, ok bool) {
	if text == "" || text[0] != '{' {
		return "", text, false
	}
	depth := 0
	for index := range len(text) {
		switch text[index] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[1:index], text[index+1:], true
			}
		}
	}
	return "", text, false
}

// markDecimalCells sets the alignment of the number cells of the S columns of the preamble to decimal. A preamble that
// does not account for exactly the table's columns marks nothing.
func (e *rich) markDecimalCells(table any, cells []*GridCell, preamble any, columns int, noalign map[string]bool) {
	text, _ := preamble.(string)
	letters := columnLetters(text)
	if len(letters) != columns {
		return
	}
	for _, cell := range cells {
		column := int(cell.Column)
		if noalign[key(cell.SourceCell)] || cell.Colspan != 1 || column < 0 || column >= len(letters) || letters[column] != "S" {
			continue
		}
		if num := e.printedText(table, cell.SourceCell); plainNumber.MatchString(num) {
			cell.Alignment = decimalAlignment
			// The number from its decimal marker on ("" for an integer): the product pads the cell by it.
			fraction := ""
			if at := strings.IndexAny(num, ".,"); at >= 0 {
				fraction = num[at:]
			}
			cell.DecimalFraction = &fraction
		}
	}
}

// printedText is the text TeX printed in a cell, in the order of its glyphs on the line (a siunitx number is set in
// math, so the grid's content holds a formula, not its digits).
func (e *rich) printedText(table, id any) string {
	type placed struct {
		at   float64
		text string
	}
	var glyphs []placed
	for _, event := range e.events {
		if event.Type != "glyphs" || !equalValues(event.Table, table) {
			continue
		}
		for _, glyph := range event.Glyphs {
			if equalValues(glyph.Cell, id) {
				glyphs = append(glyphs, placed{number(glyph.BaselineSP[0]), glyph.Text})
			}
		}
	}
	slices.SortStableFunc(glyphs, func(a, b placed) int { return cmp.Compare(a.at, b.at) })
	var text strings.Builder
	for _, glyph := range glyphs {
		text.WriteString(glyph.text)
	}
	return strings.TrimSpace(text.String())
}
