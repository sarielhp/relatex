package pagetext

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
)

// What the output routine sets at the head or foot of the first page is shown by the page (a preprint number, a
// licence, the journal's block), except a page number and a running head, which stands on other pages too
// (decoration.rb).

// Words on one line differ by less in height, in points.
const sameLine = 3.0

// headShown is how much of the head of the web page is looked at for what is lost of the printed one, in pixels.
const headShown = 400

var (
	folio       = regexp.MustCompile(`(?i)^[\divxlc\-–—.|]+$`)
	firstNumber = regexp.MustCompile(`^(1|[iI])$`)
	digitSpaced = regexp.MustCompile(`\d `)
)

func decorationLines(words []PrintedWord) [][]PrintedWord {
	var decorated []PrintedWord
	for _, word := range words {
		if word.Decoration && !word.again {
			decorated = append(decorated, word)
		}
	}
	// The pages come in order from the print, so sorting by page keeps them apart.
	slices.SortStableFunc(decorated, func(a, b PrintedWord) int { return cmp.Or(cmp.Compare(a.Page, b.Page), cmp.Compare(a.Y, b.Y)) })
	var found [][]PrintedWord
	start := 0
	for index := 1; index <= len(decorated); index++ {
		if index < len(decorated) && decorated[index].Page == decorated[start].Page && math.Abs(decorated[index].Y-decorated[index-1].Y) <= sameLine {
			continue
		}
		line := slices.Clone(decorated[start:index])
		slices.SortStableFunc(line, func(a, b PrintedWord) int { return cmp.Compare(a.X, b.X) })
		found = append(found, line)
		start = index
	}
	return found
}

// withoutNotices are the words of the page but for its notices (decision 016, amendment 2) that the head or foot of the first page
// prints: a word of the notices printed nowhere there stays, and is an addition.
func withoutNotices(printed []PrintedWord, shown []Word) []Word {
	var lines []string
	for _, line := range decorationLines(printed) {
		if line[0].Page == 1 {
			lines = append(lines, solid(printedTexts(line)))
		}
	}
	return slices.DeleteFunc(slices.Clone(shown), func(word Word) bool {
		text := solid([]string{word.Text})
		at := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, text) })
		if at < 0 || text == "" || !slices.Contains(word.In, "notices") {
			return false
		}
		// Each print is for one word.
		lines[at] = strings.Replace(lines[at], text, "\x00", 1)
		return true
	})
}

// solid is a text as the two sides are compared, without spaces: TeX prints the letters of a logo one by one.
func solid(texts []string) string { return strings.Join(keys(atomsOf(texts)), "") }

func lineKey(texts []string) string { return " " + strings.Join(keys(atomsOf(texts)), " ") + " " }

// withoutCommas is a line's key without its commas: print lists the report numbers in a row, the page one under the other.
func withoutCommas(key string) string { return strings.ReplaceAll(key, " , ", " ") }

func printedTexts(words []PrintedWord) []string {
	found := make([]string, len(words))
	for index, word := range words {
		found[index] = word.Text
	}
	return found
}

// onPage reports whether the page has the words of a line, without the number of the first page beside them (papers6/0538).
func onPage(page string, line []PrintedWord) bool {
	has := func(words []PrintedWord) bool {
		return strings.Contains(page, withoutCommas(lineKey(printedTexts(words))))
	}
	first, last := line[0], line[len(line)-1]
	return has(line) || len(line) > 1 && (firstNumber.MatchString(last.Text) && has(line[:len(line)-1]) || firstNumber.MatchString(first.Text) && has(line[1:]))
}

// decorationFindings: printed are all printed words; shown the words of the page.
func decorationFindings(printed []PrintedWord, shown []Word) []finding {
	lines := decorationLines(printed)
	texts := make([]string, len(shown))
	for index, word := range shown {
		texts[index] = word.Text
	}
	page := withoutCommas(lineKey(texts))
	plain := func(line []PrintedWord) string { return digitSpaced.ReplaceAllString(lineKey(printedTexts(line)), "") }
	var found []finding
	for _, line := range lines {
		number := !slices.ContainsFunc(line, func(word PrintedWord) bool { return !folio.MatchString(word.Text) })
		running := slices.ContainsFunc(lines, func(other []PrintedWord) bool {
			return other[0].Page != line[0].Page && plain(other) == plain(line)
		})
		if line[0].Page != 1 || number || running || onPage(page, line) {
			continue
		}
		text := "«" + strings.Join(printedTexts(line), " ") + "» is printed at the head or foot of the first page and is not on the page"
		found = append(found, finding{kind: "lost", text: text, page: 1, printed: spotOfWords(line), shown: &Spot{Right: Width, Bottom: headShown}})
	}
	return found
}
