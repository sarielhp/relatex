package pagetext

import (
	"math"
	"slices"
)

// Result is one difference between the words of the two sides: its kind, what it says and the printed page it is
// on, 0 when it is of no page.
type Result struct {
	Kind, Text string
	Page       int
	// Words is how many words it is of, 0 when it is of no run of words.
	Words int
	// Printed and Shown are the places to look at, nil where none is known.
	Printed, Shown *Spot
}

// Print is what the print holds beside its words: the boxes of its graphics, the slanted lines drawn outside them
// and its links.
type Print struct {
	Words    []PrintedWord
	Drawings Drawings
	Slanted  []SlantedLine
	Links    []PrintedLink
	// Lines are the printed lines, by which the places of the blocks are compared.
	Lines []PrintedLine
}

// Compare is the findings of the words, pictures, slanted lines and links of a page against the print.
func Compare(printed Print, page Page) []Result {
	page.Words = slices.DeleteFunc(slices.Clone(page.Words), func(word Word) bool { return slices.Contains(word.In, "described") })
	body := Body(printed.Words)
	words := newComparison(body, withoutNotices(printed.Words, page.Words))
	words.margin = marginWords(printed.Words, body)
	found := words.findings()
	found = append(found, words.standings(printed.Lines, page)...)
	found = append(found, decorationFindings(printed.Words, page.Words)...)
	found = append(found, edgeFindings(page.Beyond)...)
	found = append(found, pictureFindings(withoutFootPictures(printed.Drawings, page.FootPictures), page.Pictures, printed.Words)...)
	found = append(found, diagonalFindings(printed.Slanted, page.Diagonals)...)
	found = append(found, linkFindings(printed.Links, page.Links)...)
	results := make([]Result, len(found))
	for index, own := range found {
		results[index] = Result{own.kind, own.text, own.page, words.counts[own.text], own.printed, own.shown}
	}
	return results
}

// Body are the words that are no page furniture.
func Body(words []PrintedWord) []PrintedWord {
	var body []PrintedWord
	for _, word := range words {
		if !word.Decoration {
			body = append(body, word)
		}
	}
	return body
}

// marginWords are the words of the page furniture on a line of the text.
func marginWords(words, body []PrintedWord) []PrintedWord {
	type line struct {
		page int
		down int
	}
	lines := map[line]bool{}
	for _, word := range body {
		lines[line{word.Page, int(math.Round(word.Y))}] = true
	}
	var found []PrintedWord
	for _, word := range words {
		if word.Decoration && lines[line{word.Page, int(math.Round(word.Y))}] {
			found = append(found, word)
		}
	}
	return found
}
