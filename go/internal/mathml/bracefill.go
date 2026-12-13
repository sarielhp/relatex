package mathml

import (
	"regexp"
	"strconv"
	"strings"
)

// braceFillCell is one flattened leader piece of a stretched brace: LuaMML positions every
// glyph of a flattened row in a cell of this shape. stix.sty fills a stretched \underbrace
// or \overbrace with \braceex, its letters slot "AD, which has no Unicode mapping, so
// LuaMML writes the raw slot as U+00AD (a soft hyphen) in each repeated cell.
var braceFillCell = regexp.MustCompile(
	`<mpadded depth="0pt" height="0pt" lspace="(-?[0-9.]+)pt" voffset="(-?[0-9.]+)pt" width="0pt">` +
		`<mpadded depth="0\.000000pt" height="([0-9.]+)pt" width="([0-9.]+)pt">` +
		`<mpadded depth="0pt" height="0pt" lspace="0\.000000pt" voffset="0\.000000pt" width="0pt">` +
		`<mrow><mi>` + "\u00ad" + `</mi></mrow></mpadded></mpadded></mpadded>`)

// braceMoEnd is a stretchy brace glyph cell: what stands immediately before a brace row's
// first fill piece when the row holds only one piece.
var braceMoEnd = regexp.MustCompile(`<mo(?:\s[^>]*)?stretchy="true"(?:\s[^>]*)?>[⏞⏟]</mo></mrow></mpadded>$`)

// braceFillCellSpan is one braceFillCell match: its span and cell measurements as printed.
type braceFillCellSpan struct {
	start, end                     int
	lspace, voffset, height, width string
}

// DropBraceFill removes the leader pieces of a stretched \underbrace or \overbrace. A piece
// is part of the brace, not a character of its own (decision 104: a piece of an extensible
// glyph names no character): the row's one stretchy ⏟ or ⏞ glyph is the brace, as the
// checker's native-extenders row reads the painted pieces (papers2/0414: a 12.9cm
// underbrace repeated the piece 150 times, twice in the flattened display). Only a run of
// adjacent identical cells stepped by the piece width on one baseline, or a lone cell
// right after the stretchy brace, is fill; a soft hyphen anywhere else is kept.
func DropBraceFill(source string) string {
	if !strings.Contains(source, "\u00ad") {
		return source
	}
	cells := braceFillCells(source)
	if len(cells) == 0 {
		return source
	}
	dropped := map[int]bool{}
	for index := 0; index < len(cells); {
		end := index + 1
		for end < len(cells) && continuesBraceFill(cells[end-1], cells[end]) {
			end++
		}
		if end-index > 1 || braceMoEnd.MatchString(source[:cells[index].start]) {
			for at := index; at < end; at++ {
				dropped[at] = true
			}
		}
		index = end
	}
	if len(dropped) == 0 {
		return source
	}
	var out strings.Builder
	out.Grow(len(source))
	last := 0
	for at, cell := range cells {
		if dropped[at] {
			out.WriteString(source[last:cell.start])
			last = cell.end
		}
	}
	out.WriteString(source[last:])
	return out.String()
}

// braceFillCells returns every braceFillCell match in source, in order.
func braceFillCells(source string) []braceFillCellSpan {
	matches := braceFillCell.FindAllStringSubmatchIndex(source, -1)
	cells := make([]braceFillCellSpan, 0, len(matches))
	for _, match := range matches {
		cells = append(cells, braceFillCellSpan{
			start: match[0], end: match[1],
			lspace: source[match[2]:match[3]], voffset: source[match[4]:match[5]],
			height: source[match[6]:match[7]], width: source[match[8]:match[9]],
		})
	}
	return cells
}

// continuesBraceFill reports whether cell continues the fill run after previous: the next
// cell of the row, same baseline and piece size, stepped by one piece width.
func continuesBraceFill(previous, cell braceFillCellSpan) bool {
	if cell.start != previous.end || cell.voffset != previous.voffset ||
		cell.height != previous.height || cell.width != previous.width {
		return false
	}
	step, err := strconv.ParseFloat(cell.lspace, 64)
	if err != nil {
		return false
	}
	before, err := strconv.ParseFloat(previous.lspace, 64)
	if err != nil {
		return false
	}
	width, err := strconv.ParseFloat(cell.width, 64)
	if err != nil {
		return false
	}
	difference := step - before - width
	return difference <= 0.01 && difference >= -0.01
}
