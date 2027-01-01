package papersource

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A numbered diagram (a tikzcd or xymatrix in an equation) is a paragraph of one picture, and its number a paragraph of its own. TeX
// prints them in one row, so they stand beside each other on the page too, and not the number above its diagram (papers3/0853).

// printedNumber is the whole text of a number of a display.
var printedNumber = regexp.MustCompile(`^\(\p{L}{0,3}\.?\d[\p{L}\d.\-–′'*]{0,10}\)$`)

// besideNumbers marks the second of a picture and its number, wherever the number's line is printed at the height of the picture and
// outside it.
func besideNumbers(document *paperdoc.Document, places map[*paperdoc.Node][]printedRun, lines map[string][]*wordsOfLine, tops map[string]linePlace) {
	for _, parent := range document.Nodes {
		if parent == nil {
			continue
		}
		for index := 1; index < len(parent.Children); index++ {
			first, second := document.Nodes[parent.Children[index-1]], document.Nodes[parent.Children[index]]
			if first == nil || second == nil || first.Beside {
				continue
			}
			number, picture := first, second
			if isPrintedNumber(second) {
				number, picture = second, first
			}
			if isPrintedNumber(number) && len(lines[number.ID]) == 1 && numberInRow(places[picture], lines[number.ID][0].own, tops[number.ID]) {
				second.Beside = true
			}
		}
	}
}

// numberInRow is whether a line of words stands beside every print of a paragraph's one picture.
func numberInRow(runs []printedRun, words reading.Extent, place linePlace) bool {
	return len(runs) > 0 && !slices.ContainsFunc(runs, func(run printedRun) bool {
		boxes := run.absBoxes()
		if len(boxes) != 1 || run.pageNum != place.page {
			return true
		}
		box := boxes[0]
		level := place.base >= bigPoints(box[1]) && place.base <= bigPoints(box[3])
		return !level || (words.Right > bigPoints(box[0]) && words.Left < bigPoints(box[2]))
	})
}

func isPrintedNumber(node *paperdoc.Node) bool {
	if node.Type != "paragraph" || len(node.Children) > 0 {
		return false
	}
	var text strings.Builder
	for _, span := range node.Content {
		if span.Type != "text" || span.Text == nil {
			return false
		}
		text.WriteString(*span.Text)
	}
	return printedNumber.MatchString(strings.TrimSpace(text.String()))
}
