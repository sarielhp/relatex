package mathexport

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// spreadStyle is the property that spreads the words of a text in a formula as TeX did.
const spreadStyle = "word-spacing:"

// leastSpread and mostSpread bound, in ems, what a space of a justified line is wider than the page's: less is not seen, and more is no
// line of words that TeX stretched.
const leastSpread, mostSpread = 0.03, 0.5

// spreadWords gives the words of a paragraph in a formula (\parbox) the spaces of its justified lines. Every piece of a line stands where TeX
// put it, and the words before a formula ended early by all the line was stretched: a wide gap stood there alone (papers3/0853).
func spreadWords(root *Node, lines []linePieces) {
	for _, box := range append([]*Node{root}, root.Descendants()...) {
		if slices.ContainsFunc(lines, func(line linePieces) bool {
			return line.box == box || box.Parent == line.box
		}) {
			continue // its pieces follow each other
		}
		pieces := box.Elements()
		for index := 0; index+1 < len(pieces); index++ {
			piece, next := pieces[index], pieces[index+1]
			parts := piece.Elements()
			if len(parts) != 1 || parts[0].Name != "mtext" || !placed(piece) || !placed(next) || !piece.Has("lspace") || !next.Has("lspace") ||
				!near(length(piece, "voffset"), length(next, "voffset")) {
				continue
			}
			if spread := spreadOf(parts[0], length(next, "lspace")-length(piece, "lspace")); spread != 0 {
				appendStyle(parts[0], spreadStyle+strconv.FormatFloat(spread, 'f', -1, 64)+"em")
			}
		}
	}
}

// spreadOf is how much wider, in ems, each space of the words is where they fill the distance to the next piece, given in points; 0 for words
// that need nothing.
func spreadOf(words *Node, distance float64) float64 {
	own, size := wordsWidth(words)
	spaces := len(strings.Fields(tokenString(words))) - 1
	if strings.Contains(words.Get("style"), spaceStyle) {
		spaces++
	}
	if spaces < 1 || size == 0 {
		return 0
	}
	if spread := (distance/size - own) / float64(spaces); spread >= leastSpread && spread <= mostSpread {
		return math.Floor(spread*1000) / 1000
	}
	return 0
}
