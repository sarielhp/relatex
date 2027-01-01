package pagetext

import "math"

// The places a finding is about, to look at in both.

// spotNear is how far below its first word a run of words is still looked at with it, in bp or pixels.
const spotNear = 60.0

// spotOfWords is the box of the words that stand near the first of them.
func spotOfWords(words []PrintedWord) *Spot {
	first := words[0]
	found := Spot{first.Page, first.X, math.Inf(1), first.Right, math.Inf(-1)}
	for _, word := range words {
		if word.Page != first.Page || math.Abs(word.Y-first.Y) > spotNear {
			continue
		}
		found.Left, found.Right = min(found.Left, word.X), max(found.Right, word.Right+word.Points)
		found.Top, found.Bottom = min(found.Top, word.Y-word.Points), max(found.Bottom, word.Y+word.Points/3)
	}
	return &found
}

func (c *comparison) printedSpot(own run) *Spot {
	words := make([]PrintedWord, len(own))
	for index, at := range own {
		words[index] = c.printed[c.print[at].word]
	}
	return spotOfWords(words)
}

func (c *comparison) shownSpot(own run) *Spot {
	first := c.shown[c.page[own[0]].word]
	found := Spot{0, first.Left, first.Top, first.Left, first.Top}
	for _, at := range own {
		word := c.shown[c.page[at].word]
		if math.Abs(word.Top-first.Top) > spotNear {
			continue
		}
		found.Left, found.Right = min(found.Left, word.Left), max(found.Right, word.Left+word.Width)
		found.Top, found.Bottom = min(found.Top, word.Top), max(found.Bottom, word.Top+2*word.Size)
	}
	return &found
}

// beforeOnPage is where the page shows what is printed last before an atom it does not show, nil for none.
func (c *comparison) beforeOnPage(at int) *Spot {
	for before := at - 1; before >= 0; before-- {
		if c.pairs[before] >= 0 {
			return c.shownSpot(run{c.pairs[before]})
		}
	}
	return nil
}
