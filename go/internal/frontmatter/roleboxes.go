package frontmatter

import (
	"regexp"
	"slices"
	"strings"
)

// A box inside a line of the front matter is captured before the line. The paragraph around a table row takes its glyphs
// over, the row itself does not: its own copy of the line lacks what the boxes hold. The row of "\LaTeX\ Project" reads "LTX
// Project", with the A and the E in boxes of their own.

// withoutHoledCopies drops the lines, and the boxes, that a later capture has again with the text of boxes in them. A
// table's other rows, which the paragraph holds as well, are no boxes, and a line without its raised marks is another
// reading of it (markedCopyOf).
func (s printing) withoutHoledCopies(spans []roleSpan) []roleSpan {
	keys := make([]string, len(spans))
	for index, span := range spans {
		keys[index] = strings.ReplaceAll(copyKey(markText(span.text)), "TEX2ε", "TEX2") // a box lacks its formula, too
	}
	holed := make([]bool, len(spans))
	for at, outer := range spans {
		var boxes []string
		for index, span := range spans[:at] {
			if span.owner < outer.owner && s.inner[span.owner] && !isMarkLine(span.text) && !slices.Contains(boxes, keys[index]) {
				boxes = append(boxes, keys[index])
			}
		}
		texts, filled := boxTexts(keys[at], boxes)
		if len(texts) == 0 {
			continue
		}
		for index, span := range spans[:at] {
			switch {
			case span.owner == outer.owner || holed[index]:
			case s.inner[span.owner]:
				holed[index] = slices.Contains(filled, keys[index])
			default:
				holed[index] = subsequence(keys[index], keys[at]) && fill(keys[at], keys[index], texts, true) > 0
			}
		}
	}
	kept := make([]roleSpan, 0, len(spans))
	for index, span := range spans {
		if !holed[index] {
			kept = append(kept, span)
		}
	}
	return kept
}

// boxTexts are the texts the boxes have in a line that holds them, and the boxes that have holes themselves there: the
// box of the \LaTeXe logo is "LTX2" beside the boxes of its A and its E.
func boxTexts(whole string, boxes []string) (texts, filled []string) {
	var rest []string
	for _, box := range boxes {
		if strings.Contains(whole, box) {
			texts = append(texts, box)
		} else {
			rest = append(rest, box)
		}
	}
	held := slices.Clone(texts)
	for _, box := range rest {
		if len(held) == 0 || !subsequence(box, whole) {
			continue
		}
		for start := range whole {
			if end := fill(whole[start:], box, held, false); whole[start] == box[0] && end > 0 {
				texts, filled = append(texts, whole[start:start+end]), append(filled, box)
				break
			}
		}
	}
	return texts, filled
}

// subsequence is whether whole has the bytes of line in order, and more.
func subsequence(line, whole string) bool {
	if line == "" || len(whole) <= len(line) {
		return false
	}
	read := 0
	for at := 0; at < len(whole) && read < len(line); at++ {
		if whole[at] == line[read] {
			read++
		}
	}
	return read == len(line)
}

// fill is where in whole a line ends that begins with it and has the text of one or more boxes set in it, 0 when it does not;
// toEnd: the line is all of whole.
func fill(whole, line string, boxes []string, toEnd bool) int {
	seen := map[[2]int]bool{}
	var fits func(at, read int) int
	fits = func(at, read int) int {
		if read == len(line) && at > read && (!toEnd || at == len(whole)) {
			return at
		}
		place := [2]int{at, read}
		if at == len(whole) || seen[place] {
			return 0
		}
		seen[place] = true
		end := 0
		if read < len(line) && whole[at] == line[read] {
			end = fits(at+1, read+1)
		}
		for index := 0; end == 0 && index < len(boxes); index++ {
			if box := boxes[index]; box != "" && strings.HasPrefix(whole[at:], box) {
				end = fits(at+len(box), read)
			}
		}
		return end
	}
	return fits(0, 0)
}

// logoLetter is whether the small glyphs start..end are the raised A of the \LaTeX logo, a letter of a word and no mark.
func logoLetter(parts []printedPart, start, end int) bool {
	const before, after = "L", "TEX"
	if start == 0 || end+len(after) > len(parts) || partsText(parts[start:end]) != "A" || parts[start-1].text != before {
		return false
	}
	return partsText(parts[end:end+len(after)]) == after
}

// loweredEpsilon is the formula that ends the \LaTeXe logo: a subscript of nothing, below the line where no mark stands.
var loweredEpsilon = regexp.MustCompile(`\A<math[^>]*><msub><mrow/>(?:<mstyle[^>]*>)?<mi[^>]*>([εϵ𝜀𝜖𝜺𝝐])</mi>(?:</mstyle>)?</msub></math>\z`)

// logoEpsilon is the letter the item at slot (from 1) prints when it ends the \LaTeXe logo, "" for any other item.
func (s printing) logoEpsilon(items []FlowItem, slot int64) string {
	const before = "TEX2"
	item := items[slot-1]
	letter := s.epsilons[item.Formula]
	if item.Type != "math" || !item.HasFormula || letter == "" || slot <= int64(len(before)) || spanItemsText(items, slot-int64(len(before)), slot-1) != before {
		return ""
	}
	return letter
}

// withEpsilon is a line whose formulas print as formulaMark with the letter of its \LaTeXe logos: a date line that is declared
// names all it prints.
func (s printing) withEpsilon(line string) string {
	for _, letter := range s.epsilons {
		line = strings.ReplaceAll(line, "TEX2"+formulaMark, "TEX2"+letter)
	}
	return line
}

// formulaLetter is what the formula at slot prints that is text of the line and no mark: a separator, or the logo's letter.
func (s printing) formulaLetter(items []FlowItem, slot int64) string {
	if text := s.markText(items[slot-1]); separatorFormula(text) {
		return text
	}
	return s.logoEpsilon(items, slot)
}

// logoText is the text of the items first..last (from 1) with the letter that ends the \LaTeXe logo.
func (s printing) logoText(items []FlowItem, first, last int64) string {
	var text strings.Builder
	start := max(first, 1)
	for slot := start; slot <= last && slot <= int64(len(items)); slot++ {
		if letter := s.logoEpsilon(items, slot); letter != "" {
			text.WriteString(spanItemsText(items, start, slot-1) + letter)
			start = slot + 1
		}
	}
	return text.String() + spanItemsText(items, start, last)
}
