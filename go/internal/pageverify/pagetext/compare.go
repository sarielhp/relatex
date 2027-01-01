package pagetext

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The comparison of the words of the two sides (compare.rb).

const around = 4

// columnStep is the widest column of a program's letter, in ems; a letter and a space are wider together.
const columnStep = 0.7

// Spot is a place to look at: in print in bp on a Page, on the web page in CSS pixels with Page 0.
type Spot struct {
	Page                     int
	Left, Top, Right, Bottom float64
}

// finding is one difference: page is the printed page, 0 when it has none; printed and shown are the places it is
// about, nil where none is known.
type finding struct {
	kind, text     string
	page           int
	printed, shown *Spot
}

// nearSign is how many atoms further the same sign is looked for.
const nearSign = 12

// run is the places of atoms that follow each other.
type run []int

type comparison struct {
	printed []PrintedWord
	shown   []Word
	// print are the atoms of the print, page those of the words that can be seen, hidden those of the others.
	print, page, hidden []atom
	pairs               []int
	// margin are the printed words of the page furniture that stand beside the text.
	margin []PrintedWord
	// counts are how many words the finding of a text is of.
	counts map[string]int
}

func newComparison(printed []PrintedWord, shown []Word) *comparison {
	c := &comparison{printed: printed, shown: shown, print: atomsOf(printedTexts(printed)), counts: map[string]int{}}
	var seen, unseen []int
	for index, word := range shown {
		if word.Hidden || word.Covered {
			unseen = append(unseen, index)
		} else {
			seen = append(seen, index)
		}
	}
	c.page, c.hidden = c.pageAtoms(seen), c.pageAtoms(unseen)
	return c
}

func (c *comparison) pageAtoms(words []int) []atom {
	texts := make([]string, len(words))
	for index, at := range words {
		texts[index] = c.shown[at].Text
	}
	found := atomsOf(texts)
	for index := range found {
		found[index].word = words[found[index].word]
	}
	return found
}

func keys(atoms []atom) []string {
	found := make([]string, len(atoms))
	for index, own := range atoms {
		found[index] = own.key
	}
	return found
}

func (c *comparison) findings() []finding {
	tiles := newTiling(keys(c.print), keys(c.page))
	tiles.match(func(at int) bool { return !c.shown[c.page[at].word].beside() })
	// A printed table of contents is the page's too.
	tiles.match(nil)
	c.pairs = tiles.pairs
	c.givenBack(tiles.taken)
	var unmatched []int
	for at, pair := range c.pairs {
		if pair < 0 {
			unmatched = append(unmatched, at)
		}
	}
	lost, added := c.rejoined(runs(unmatched), runs(c.surplus(tiles.taken)))
	lost, added = c.unreadable(lost, added)
	lost, added, found := c.spacing(lost, added)
	for _, own := range lost {
		found = append(found, c.counted(c.missing(own), c.print, own))
	}
	for _, own := range added {
		if one := c.extra(own); !c.besideText(own, one.page) {
			found = append(found, c.counted(one, c.page, own))
		}
	}
	return append(found, c.outOfOrder()...)
}

// givenBack: a sign of an addition of the page's own (the number of an equation) may have been taken for the same
// sign of the text next to it: where that one is left over, it is the printed one.
func (c *comparison) givenBack(taken []bool) {
	for printed, at := range c.pairs {
		if at < 0 || !c.shown[c.page[at].word].intended() {
			continue
		}
		for next := at + 1; next < len(c.page) && next <= at+nearSign; next++ {
			if !taken[next] && c.page[next].key == c.page[at].key && !c.shown[c.page[next].word].intended() {
				c.pairs[printed], taken[at], taken[next] = next, false, true
				break
			}
		}
	}
}

func (c *comparison) surplus(taken []bool) []int {
	var found []int
	for at := range c.page {
		if !taken[at] && !c.shown[c.page[at].word].intended() {
			found = append(found, at)
		}
	}
	return found
}

func runs(places []int) []run {
	var found []run
	start := 0
	for index := 1; index <= len(places); index++ {
		if index == len(places) || places[index] != places[index-1]+1 {
			found = append(found, places[start:index])
			start = index
		}
	}
	return found
}

func letters(atoms []atom, own run) string {
	var text strings.Builder
	for _, at := range own {
		text.WriteString(atoms[at].key)
	}
	return text.String()
}

func without(all []run, gone run) []run {
	return slices.DeleteFunc(all, func(own run) bool { return slices.Equal(own, gone) })
}

// rejoined: a word broken at a line end may go on after a float or on the next page: its two halves are lost and
// the whole is added.
func (c *comparison) rejoined(lost, added []run) (stillLost, stillAdded []run) {
	var halves []run
	for _, own := range lost {
		if c.printed[c.print[own[len(own)-1]].word].Broken != "" {
			halves = append(halves, own)
		}
	}
	whole := map[string]run{}
	for _, own := range added {
		whole[letters(c.page, own)] = own
	}
	for _, first := range halves {
		at := slices.IndexFunc(lost, func(second run) bool {
			_, ok := whole[letters(c.print, first)+letters(c.print, second)]
			return ok && second[0] > first[len(first)-1]
		})
		if at < 0 {
			continue
		}
		second := lost[at]
		key := letters(c.print, first) + letters(c.print, second)
		added = without(added, whole[key])
		delete(whole, key)
		lost = without(without(lost, first), second)
	}
	return lost, added
}

// unreadable: a glyph to which the PDF gives no character may be whatever the page shows at its place.
func (c *comparison) unreadable(lost, added []run) (stillLost, stillAdded []run) {
	var kept []run
	for _, own := range lost {
		unknown := !slices.ContainsFunc(own, func(at int) bool { return c.print[at].key != "\uFFFD" })
		other := -1
		if unknown {
			other = slices.IndexFunc(added, func(more run) bool {
				return len(more) == len(own) && context(c.page, more) == context(c.print, own)
			})
		}
		if other < 0 {
			kept = append(kept, own)
			continue
		}
		added = without(added, added[other])
	}
	return kept, added
}

// spacing: a run that is lost and one that is added with the same characters: the words are parted or joined
// otherwise.
func (c *comparison) spacing(lost, added []run) (stillLost, stillAdded []run, parted []finding) {
	byLetters := map[string][]run{}
	for _, own := range added {
		key := letters(c.page, own)
		byLetters[key] = append(byLetters[key], own)
	}
	for _, own := range lost {
		key := letters(c.print, own)
		others := byLetters[key]
		if len(others) == 0 {
			stillLost = append(stillLost, own)
			continue
		}
		other := others[0]
		byLetters[key] = others[1:]
		added = without(added, other)
		// A note's label stands apart from its text on the page.
		label := slices.Contains(c.shown[c.page[other[0]].word].In, "label")
		if !label && !c.halves(own) && !c.inColumns(own) && !c.behindInitial(own, other) {
			text := "«" + c.printedWords(own) + "» is printed, «" + c.pageWords(other) + "» is on the page"
			parted = append(parted, c.counted(finding{kind: "spacing", text: text, page: c.printedPage(own[0]), printed: c.printedSpot(own), shown: c.shownSpot(other)}, c.print, own))
		}
	}
	return stillLost, added, parted
}

// halves: a word TeX hyphenated before a capital, whose two halves the reading left apart.
func (c *comparison) halves(own run) bool {
	first := c.print[own[0]].word
	for _, at := range own {
		if second := c.print[at].word; second != first {
			return second == first+1 && c.printed[first].Broken == brokenAdded
		}
	}
	return false
}

// initialSize is the least size of a large first letter, in sizes of the text beside it.
const initialSize = 2

// behindInitial: the large first letter of a paragraph is printed apart from the rest of its word, S ocial, and the page draws the
// same letter in front of the same word.
func (c *comparison) behindInitial(own, other run) bool {
	first, last := c.print[own[0]].word, c.print[own[len(own)-1]].word
	letter, rest := c.printed[first], c.printed[last]
	initial := c.shown[c.page[other[0]].word].Initial
	return last == first+1 && initial != "" && letter.Text == initial && letter.Points >= initialSize*rest.Points
}

// inColumns: the letters of a program are printed each in a column of its own, with less than a space between them.
func (c *comparison) inColumns(own run) bool {
	for index, at := range own {
		word := c.printed[c.print[at].word]
		if utf8.RuneCountInString(word.Text) != 1 {
			return false
		}
		if index == 0 {
			continue
		}
		before := c.printed[c.print[own[index-1]].word]
		if step := word.X - before.X; before.Y != word.Y || step <= 0 || step > float64(columnStep*word.Points) {
			return false
		}
	}
	return true
}

func (c *comparison) printedPage(at int) int { return c.printed[c.print[at].word].Page }

func (c *comparison) missing(own run) finding {
	kind, fate := "lost", "is not on the page"
	for start := 0; start+len(own) <= len(c.hidden); start++ {
		if !c.hiddenAt(start, own) {
			continue
		}
		kind, fate = "hidden", "cannot be seen on the page"
		if c.shown[c.hidden[start].word].Covered {
			kind = "covered"
		}
		break
	}
	text := "«" + c.printedWords(own) + "» is printed (" + context(c.print, own) + ") and " + fate
	return finding{kind: kind, text: text, page: c.printedPage(own[0]), printed: c.printedSpot(own), shown: c.beforeOnPage(own[0])}
}

func (c *comparison) hiddenAt(start int, own run) bool {
	for index, at := range own {
		if c.hidden[start+index].key != c.print[at].key {
			return false
		}
	}
	return true
}

func (c *comparison) extra(own run) finding {
	named := ""
	if part := strings.Join(c.shown[c.page[own[0]].word].In, " "); part != "" {
		named = " [" + part + "]"
	}
	text := "«" + c.pageWords(own) + "» is on the page (" + context(c.page, own) + ") and not printed" + named
	page, before := c.pageOf(own[0])
	return finding{kind: "added", text: text, page: page, printed: before, shown: c.shownSpot(own)}
}

// besideText: the words are printed there as decoration, beside the lines of the text and not over or under them:
// the numbers of a program's lines, which the page shows too.
func (c *comparison) besideText(own run, page int) bool {
	word := c.pageWords(own)
	at := slices.IndexFunc(c.margin, func(one PrintedWord) bool { return one.Text == word && one.Page >= page && one.Page <= page+1 })
	if at < 0 {
		return false
	}
	c.margin = slices.Delete(c.margin, at, at+1)
	return true
}

// pageOf is the printed page where a page atom without a printed one would stand: that of the printed atom
// whose page atom comes last before it, which is the place to look at in print.
func (c *comparison) pageOf(at int) (int, *Spot) {
	best, last := -1, -1
	for printed, pair := range c.pairs {
		if pair >= 0 && pair < at && pair > best {
			best, last = pair, printed
		}
	}
	if last < 0 {
		return 0, nil
	}
	return c.printedPage(last), c.printedSpot(run{last})
}

// steady is whether TeX sets the word where the page has it.
func (c *comparison) steady(word int) bool {
	own := c.shown[word]
	floating := slices.ContainsFunc(own.In, func(part string) bool { return part == "float" || part == "note" || part == "caption" })
	return !floating && !own.intended()
}

func (c *comparison) outOfOrder() []finding {
	var places []place
	for printed, shown := range c.pairs {
		// Half of a broken word whose other half the reading did not find has no sure place.
		half := strings.HasSuffix(c.printed[c.print[printed].word].Text, "-")
		if shown >= 0 && !half && c.steady(c.page[shown].word) {
			places = append(places, place{shown, printed})
		}
	}
	slices.SortFunc(places, func(a, b place) int { return a.page - b.page })
	var groups [][]place
	for _, own := range moved(places) {
		if last := len(groups) - 1; last >= 0 && own.page <= groups[last][len(groups[last])-1].page+2 {
			groups[last] = append(groups[last], own)
			continue
		}
		groups = append(groups, []place{own})
	}
	return c.distinct(groups)
}

func split(group []place) (printed, page run) {
	for _, own := range group {
		printed, page = append(printed, own.printed), append(page, own.page)
	}
	return printed, page
}

// distinct tells the runs of two words or more: two runs of the same words that changed places are not to be
// told apart.
func (c *comparison) distinct(groups [][]place) []finding {
	count := map[string]int{}
	for _, group := range groups {
		if len(group) > 1 {
			printed, _ := split(group)
			count[letters(c.print, printed)]++
		}
	}
	var found []finding
	for _, group := range groups {
		printed, page := split(group)
		if len(group) > 1 && count[letters(c.print, printed)] == 1 && !c.atFoot(printed, page) {
			text := "«" + c.printedWords(printed) + "» is out of the printed order (on the page: " + context(c.page, page) + ")"
			found = append(found, c.counted(finding{kind: "order", text: text, page: c.printedPage(printed[0]), printed: c.printedSpot(printed), shown: c.shownSpot(page)}, c.print, printed))
		}
	}
	return found
}

// A long run is shown by its first words, with how many more there are.
const shownWords = 20

func wordsOf(atoms []atom, own run, text func(int) string) string {
	var found []string
	last := -1
	for _, at := range own {
		if word := atoms[at].word; word != last {
			found, last = append(found, text(word)), word
		}
	}
	if len(found) <= shownWords {
		return strings.Join(found, " ")
	}
	return fmt.Sprintf("%s ... and %d more words", strings.Join(found[:shownWords], " "), len(found)-shownWords)
}

// counted notes how many words a finding is of.
func (c *comparison) counted(found finding, atoms []atom, own run) finding {
	count, last := 0, -1
	for _, at := range own {
		if word := atoms[at].word; word != last {
			count, last = count+1, word
		}
	}
	c.counts[found.text] = count
	return found
}

func (c *comparison) printedWords(own run) string {
	return wordsOf(c.print, own, func(word int) string { return c.printed[word].Text })
}

func (c *comparison) pageWords(own run) string {
	return wordsOf(c.page, own, func(word int) string { return c.shown[word].Text })
}

func context(atoms []atom, own run) string {
	first, last := own[0], own[len(own)-1]
	before := strings.Join(keys(atoms[max(first-around, 0):first]), " ")
	after := strings.Join(keys(atoms[last+1:min(last+1+around, len(atoms))]), " ")
	return before + " _ " + after
}
