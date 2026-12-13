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

// cellMath is one formula the collector wrote as a plain math element (an IEEEeqnarray cell).
var cellMath = regexp.MustCompile(`\A<math[^>]*>(.*)</math>\z`)

// JoinEqnarrayCells is one row of an alignment TeX set as separate inline cell formulas (an
// IEEEeqnarray's $\displaystyle...$ cells): one eqnarray table of one row, an empty label cell
// (the row's number is a text span of its block, as a flush-left display's is) and each cell's
// math in its own cell, as the kernel eqnarray writes its rows. ok is false unless every part
// is one plain math element with content.
func JoinEqnarrayCells(parts []string) (joined string, ok bool) {
	if len(parts) == 0 {
		return "", false
	}
	var builder strings.Builder
	builder.WriteString(`<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="eqnarray"><mtr><mtd intent=":equation-label"><mtext></mtext></mtd>`)
	for _, part := range parts {
		match := cellMath.FindStringSubmatch(strings.TrimSpace(part))
		// An alignment table is a display, not a cell (a matrix's plain table may stand in one).
		if match == nil || strings.TrimSpace(match[1]) == "" || strings.Contains(match[1], `<mtable class="`) {
			return "", false
		}
		builder.WriteString("<mtd><mrow>")
		builder.WriteString(match[1])
		builder.WriteString("</mrow></mtd>")
	}
	builder.WriteString("</mtr></mtable></math>")
	return builder.String(), true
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
