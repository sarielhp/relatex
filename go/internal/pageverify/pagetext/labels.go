package pagetext

import (
	"math"
	"regexp"
)

// listLabel is the label of an item: a letter, a number or a small Roman one, with its bracket or point.
var listLabel = regexp.MustCompile(`^[(\[]?(?:\p{L}|\d{1,3}|[ivxlc]+)[.)\]]$`)

// labelsFirst sets the label of an item in front of its text where TeX prints it behind it: the package tasks sets the text of an item
// first, over several lines or with items of its own, and then its letter at the beginning of the first line (books/0006).
func labelsFirst(words []PrintedWord) []PrintedWord {
	for at, label := range words {
		if !listLabel.MatchString(label.Text) {
			continue
		}
		if start := behindText(words, at); start < at {
			copy(words[start+1:at+1], words[start:at])
			words[start] = label
		}
	}
	return words
}

// behindText is the first word of the text that a label is printed behind: the words read just before it that stand to its right, on its
// line or below; the label's own place when there are none on its line.
func behindText(words []PrintedWord, at int) int {
	label, start := words[at], at
	for before := at - 1; before >= 0; before-- {
		word := words[before]
		if word.Page != label.Page || word.Decoration != label.Decoration || word.X <= label.X || word.Y < label.Y-oneBaseline {
			break
		}
		if math.Abs(word.Y-label.Y) <= oneBaseline {
			start = before
		}
	}
	return start
}
