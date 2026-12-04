package mathml

import (
	"regexp"
	"strings"
)

// multlineTable is a formula the collector wrote as one multline table (relatex-external-equations.lua,
// multline_tree): the math element, the table and its rows.
var multlineTable = regexp.MustCompile(`\A(<math[^>]*><mtable class="multline\*?">)(.*)</mtable></math>\z`)

// rowTag is an mtr start or end tag; lineAlignment is a line's formula cell.
var (
	rowTag        = regexp.MustCompile(`<(/?)mtr(?:\s[^>]*)?(/?)>`)
	lineAlignment = regexp.MustCompile(`<mtd columnalign="(?:left|center|right)">`)
)

// JoinMultline is the one table of a multline TeX set as one display whose lines the collector
// recorded as several formulas (a line ended a column, papers6/1110): the rows of all parts in
// order, the first line flush left, the last flush right and the others centred, as multline_tree
// writes a whole multline. Each line keeps its label cell, so the number stays on the line that
// printed it. ok is false unless every part is one multline table whose rows each have a line cell.
func JoinMultline(parts []string) (joined string, ok bool) {
	if len(parts) == 0 {
		return "", false
	}
	var head string
	rows := []string{}
	for index, part := range parts {
		match := multlineTable.FindStringSubmatch(part)
		if match == nil {
			return "", false
		}
		if index == 0 {
			head = match[1]
		}
		lines, split := topRows(match[2])
		if !split {
			return "", false
		}
		rows = append(rows, lines...)
	}
	var builder strings.Builder
	builder.WriteString(head)
	for index, row := range rows {
		cell := lineAlignment.FindStringIndex(row)
		if cell == nil {
			return "", false
		}
		builder.WriteString(row[:cell[0]])
		builder.WriteString(`<mtd columnalign="` + lineAlign(index, len(rows)) + `">`)
		builder.WriteString(row[cell[1]:])
	}
	builder.WriteString("</mtable></math>")
	return builder.String(), true
}

// strayLabelCell is a multline row's label holding one hyphen and nothing else: a discretionary
// break in a text box of a line (an \mbox{\small b-b}) is not the display's number. amsmath prints a
// multline's number on its last line alone, yet relatex-external-equations.lua's loose_text reads
// that break's hyphen as the line's tag and multline_tree writes it into the row's label (papers6/0689).
var strayLabelCell = regexp.MustCompile(`<mtd intent=":equation-label"><mtext>[-‐‑]</mtext></mtd>`)

// emptyLabelCell is the label cell multline_tree writes for a line that printed no number.
const emptyLabelCell = `<mtd intent=":equation-label"><mtext></mtext></mtd>`

// ClearStrayMultlineLabels blanks a lone-hyphen label on every multline row but the last. The last
// row is kept whatever it holds, so a genuine printed tag is never dropped; a source that is not one
// multline table, or holds no such label, is returned unchanged.
func ClearStrayMultlineLabels(source string) string {
	match := multlineTable.FindStringSubmatchIndex(source)
	if match == nil {
		return source
	}
	rows, ok := topRows(source[match[4]:match[5]])
	if !ok {
		return source
	}
	changed := false
	for index := 0; index+1 < len(rows); index++ {
		if cleared := strayLabelCell.ReplaceAllString(rows[index], emptyLabelCell); cleared != rows[index] {
			rows[index], changed = cleared, true
		}
	}
	if !changed {
		return source
	}
	return source[:match[4]] + strings.Join(rows, "") + source[match[5]:]
}

// lineAlign is multline_tree's alignment of line index (from 0) of count lines.
func lineAlign(index, count int) string {
	switch {
	case index == 0:
		return "left"
	case index == count-1:
		return "right"
	}
	return "center"
}

// topRows splits a table's content into its own rows (an array set in a line has rows of its
// own, inside the line's); ok is false when anything but rows stands at the top.
func topRows(content string) (rows []string, ok bool) {
	depth, start, at := 0, 0, 0
	for _, match := range rowTag.FindAllStringSubmatchIndex(content, -1) {
		closing, empty := match[3] > match[2], match[5] > match[4]
		switch {
		case empty:
			if depth == 0 {
				return nil, false
			}
		case closing:
			depth--
			if depth < 0 {
				return nil, false
			}
			if depth == 0 {
				rows = append(rows, content[start:match[1]])
				at = match[1]
			}
		default:
			if depth == 0 {
				if match[0] != at {
					return nil, false
				}
				start = match[0]
			}
			depth++
		}
	}
	return rows, depth == 0 && at == len(content) && len(rows) > 0
}
