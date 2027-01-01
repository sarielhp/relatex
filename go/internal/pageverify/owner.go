package pageverify

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

// Which formula a printed line belongs to, and the numbers printed beside formulas (printed.rb).

type box struct {
	number                   int
	left, top, right, bottom float64
}

// ownedRule is a printed line and the formula it belongs to.
type ownedRule struct {
	number int
	rule   PageRule
}

// owned gives the lines of a page to their formulas: those of a frame to the formula inside it, those of a table's cells to none.
func owned(formulas formulaGlyphs, rules []PageRule, loose []glyph) []ownedRule {
	if len(rules) == 0 {
		return nil
	}
	upright := formulas
	upright.order = nil
	var boxes []box
	for _, number := range formulas.order {
		if signs := formulas.own[number]; signs[0].matrix == nil {
			upright.order = append(upright.order, number)
			boxes = append(boxes, rows(number, signs)...)
		}
	}
	rules = slices.DeleteFunc(slices.Clone(rules), standingAlone(upright, rules))
	cells := cellLines(upright, rules)
	rules = slices.DeleteFunc(rules, func(rule PageRule) bool { return cells[rule] })
	framed := framedLines(upright, rules)
	var found []ownedRule
	for _, rule := range rules {
		number, ok := framed[rule]
		if !ok {
			number, ok = nearest(formulas, boxes, rule)
			ok = ok && !stray(rule, formulas.own[number], rules, loose)
		}
		if ok {
			found = append(found, ownedRule{number, rule})
		}
	}
	return gridLines(found, rules, formulas, loose)
}

// nearest is the formula whose signs a line lies among or closest to; false when it is of none.
func nearest(formulas formulaGlyphs, boxes []box, line PageRule) (int, bool) {
	var near []box
	for _, row := range boxes {
		long := line.Left < row.left-longerLine || line.Right > row.right+longerLine || line.Bottom-line.Top > row.bottom-row.top+higherLine
		if !long && nearBox(row, line, formulas.own[row.number]) {
			near = append(near, row)
		}
	}
	best, found, least := 0, false, 0.0
	for _, row := range near {
		score := 0.0
		if len(near) > 1 {
			score = gap(distanceTo(row, line), formulas.own[row.number], line) + apartFrom(formulas.own[row.number], line)
		}
		if !found || score < least {
			best, least, found = row.number, score, true
		}
	}
	return best, found
}

// nearBox is whether a line apart from the signs is the formula's: it is when it is as long as a part of it, or
// as all, like that of a frame.
func nearBox(row box, line PageRule, signs []glyph) bool {
	away := distanceTo(row, line)
	if away <= closeLine {
		return true
	}
	// An upright one stands beside its signs: the box at the end of a proof does not.
	if line.Bottom-line.Top > line.Right-line.Left {
		return away <= sidePadding && line.Top < row.bottom && line.Bottom > row.top
	}
	return away <= framePadding && (line.Right-line.Left >= row.right-row.left || fits(signs, line) || overOne(signs, line))
}

// overOne is whether a line stands over one sign alone, shorter than the sign and nearer to it than two thicknesses more than TeX's room: the
// bar of \widebar is drawn within the sides of its letter (books/0005).
func overOne(signs []glyph, line PageRule) bool {
	const leastPart, mostRoom = 0.4, 5
	return slices.ContainsFunc(signs, func(sign glyph) bool {
		room := sign.Top - line.Bottom
		return line.Left >= sign.Left-1 && line.Right <= sign.Right+1 && line.Right-line.Left >= float64(leastPart*(sign.Right-sign.Left)) &&
			room >= 0 && room <= float64(mostRoom*(line.Bottom-line.Top))
	})
}

// gap is how far the signs over or under a line are from where TeX has them, three thicknesses of the line
// away. away is the distance to the box of all signs, for a line beside them; one that is across them is over or
// under signs of its formula.
func gap(away float64, signs []glyph, line PageRule) float64 {
	if line.Bottom-line.Top > line.Right-line.Left {
		return away
	}
	least := math.Inf(1)
	for _, sign := range signs {
		if middle := sign.Left + sign.Right; middle >= 2*line.Left && middle <= 2*line.Right {
			least = math.Min(least, math.Max(line.Top-sign.Bottom, sign.Top-line.Bottom))
		}
	}
	if math.IsInf(least, 1) {
		return away + framePadding
	}
	return math.Abs(least - float64(3*(line.Bottom-line.Top)))
}

// apartFrom is how badly a line fits the signs of a formula: the line of a root begins at the root.
func apartFrom(signs []glyph, line PageRule) float64 {
	if slices.ContainsFunc(signs, func(sign glyph) bool {
		return math.Abs(sign.Right-line.Left) < 0.5 && math.Abs(sign.Top-line.Top) < 0.5
	}) {
		return -framePadding
	}
	if fits(signs, line) {
		return 0
	}
	return framePadding
}

// fits is whether a line begins and ends with signs of the formula, as the line over a part does.
func fits(signs []glyph, line PageRule) bool {
	return slices.ContainsFunc(signs, func(sign glyph) bool { return math.Abs(sign.Left-line.Left) < 1 }) &&
		slices.ContainsFunc(signs, func(sign glyph) bool { return math.Abs(sign.Right-line.Right) < 1.5 })
}

// rows are the boxes of each line of text a formula stands on: a formula in a paragraph may go on in the next
// line. The next row of a matrix is none: the delimiter before it reaches down beside it.
func rows(number int, signs []glyph) []box {
	var found []box
	lowest := math.Inf(-1)
	for index, sign := range signs {
		if index > 0 {
			lowest = math.Max(lowest, signs[index-1].Bottom)
		}
		if index == 0 || (sign.Line-signs[index-1].Line > paragraphNext && sign.Left < signs[index-1].Left-paragraphBack && lowest < sign.Line) {
			found = append(found, box{number, sign.Left, sign.Top, sign.Right, sign.Bottom})
			continue
		}
		own := &found[len(found)-1]
		own.left, own.top = math.Min(own.left, sign.Left), math.Min(own.top, sign.Top)
		own.right, own.bottom = math.Max(own.right, sign.Right), math.Max(own.bottom, sign.Bottom)
	}
	return found
}

func distanceTo(row box, line PageRule) float64 {
	return max(row.top-line.Bottom, line.Top-row.bottom, row.left-line.Right, line.Left-row.right, 0)
}

// besideNumbers gives each formula what is printed on its height in brackets, apart from it and from the text.
func besideNumbers(found map[int]*PrintedFormula, formulas formulaGlyphs, numbers []PrintedNumber) {
	if len(numbers) == 0 {
		return
	}
	for _, number := range formulas.order {
		signs := formulas.own[number]
		top, bottom := signs[0].Top, signs[0].Bottom
		for _, sign := range signs {
			top, bottom = math.Min(top, sign.Top), math.Max(bottom, sign.Bottom)
		}
		for _, one := range numbers {
			if one.Line >= top && one.Line <= bottom+3 {
				found[number].Numbers = append(found[number].Numbers, one)
			}
		}
	}
}

var bracketed = regexp.MustCompile(`^[(\[][^()\[\]]{1,12}[)\]]$`)

// numbersOf are the runs of glyphs outside formulas that are a number in brackets.
func numbersOf(loose []glyph) []PrintedNumber {
	var found []PrintedNumber
	start := 0
	for index := 1; index <= len(loose); index++ {
		if index < len(loose) && goesOn(loose[index-1], loose[index]) {
			continue
		}
		var text strings.Builder
		for _, one := range loose[start:index] {
			text.WriteString(one.Text)
		}
		if bracketed.MatchString(text.String()) {
			found = append(found, PrintedNumber{text.String(), loose[start].Line})
		}
		start = index
	}
	return found
}

func goesOn(one, other glyph) bool {
	gap := other.Left - one.Right
	return math.Abs(one.Line-other.Line) <= 0.5 && gap >= -1 && gap <= 6
}
