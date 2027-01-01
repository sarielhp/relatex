package pageverify

import (
	"cmp"
	"maps"
	"slices"
)

// A formula of the page that print has in several (parts.rb): a formula inside its words, the number of a rule
// set as a formula, the cells of a table that the page writes as one array. The records number every formula
// TeX sets; those that no formula of the page is belong to the last one before them that is, when the page's
// formula has their signs.
type formulaParts struct {
	printed map[int]*PrintedFormula
	follow  map[int][]int
}

func partsOfPrint(printed map[int]*PrintedFormula, numbers map[string]int) formulaParts {
	claimed := map[int]bool{}
	for _, number := range numbers {
		claimed[number] = true
	}
	order := make([]int, 0, len(printed))
	for number := range printed {
		order = append(order, number)
	}
	slices.Sort(order)
	found := formulaParts{printed, map[int][]int{}}
	last, begun := 0, false
	for _, number := range order {
		switch {
		case claimed[number]:
			last, begun = number, true
		case begun:
			found.follow[last] = append(found.follow[last], number)
		}
	}
	return found
}

// whole is the printed formula with as many of the following ones as the page's formula has the signs of, and
// the numbers of those joined to it.
func (p formulaParts) whole(number int, shown DrawnFormula) (*PrintedFormula, []int) {
	own := p.printed[number]
	if len(p.follow[number]) == 0 {
		return own, nil
	}
	// The words beside a display are no signs of its formula: the next display may have some of the same.
	var texts, labels []string
	for _, sign := range shown.Signs {
		switch {
		case sign.Bar:
		case sign.Label:
			labels = append(labels, sign.Text)
		default:
			texts = append(texts, sign.Text)
		}
	}
	wanted, beside := tally(texts), tally(labels)
	for char, times := range tally(glyphTexts(own)) {
		wanted[char] -= times
	}
	all := []*PrintedFormula{own}
	for _, other := range p.follow[number] {
		if part := tally(glyphTexts(p.printed[other])); !maps.Equal(part, beside) && !takes(wanted, part) {
			break
		}
		all = append(all, p.printed[other])
	}
	if len(all) == 1 {
		return own, nil
	}
	return joinedFormulas(all), p.follow[number][:len(all)-1]
}

func glyphTexts(formula *PrintedFormula) []string {
	texts := make([]string, len(formula.Glyphs))
	for index, glyph := range formula.Glyphs {
		texts[index] = glyph.Text
	}
	return texts
}

func tally(texts []string) map[string]int {
	found := map[string]int{}
	for _, text := range texts {
		for _, char := range spell(text) {
			found[char]++
		}
	}
	return found
}

// takes is whether most signs of a part are still wanted; they are then taken.
func takes(wanted, part map[string]int) bool {
	had, total := 0, 0
	for char, times := range part {
		had += min(times, max(wanted[char], 0))
		total += times
	}
	if had*2 <= total {
		return false
	}
	for char, times := range part {
		wanted[char] -= times
	}
	return true
}

// joinedFormulas has the signs of all parts in the order in which TeX shipped them.
func joinedFormulas(all []*PrintedFormula) *PrintedFormula {
	found := &PrintedFormula{Numbers: all[0].Numbers}
	for _, formula := range all {
		found.Glyphs = append(found.Glyphs, formula.Glyphs...)
		found.Lines = append(found.Lines, formula.Lines...)
	}
	slices.SortStableFunc(found.Glyphs, func(a, b PrintedGlyph) int { return cmp.Or(cmp.Compare(a.Page, b.Page), cmp.Compare(a.Place, b.Place)) })
	return found
}
