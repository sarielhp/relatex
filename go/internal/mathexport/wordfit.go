package mathexport

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/mathwidth"
)

// noWider is the style of a box that is no wider than what the browser draws in it.
const noWider = "max-width:max-content"

// widerLetters is how much wider than the page's the letters of a paper may be; where TeX's distance is larger, its author set the words in a
// box of a width of its own (\makebox[2cm]{on}).
const widerLetters = 1.35

// narrowFace is how narrow the letters of a paper's text face may be beside Latin Modern's, in which the words are measured here: the box of words
// in a face of their own (decision 227) ends with them from there on (papers2/0469, words in Times).
const narrowFace = 0.7

// smallCapitals is the size of small capitals beside that of the capitals.
const smallCapitals = 0.8

// closeWords takes from the words of a line what the printed letters are wider than those of the page: it stood after them as a space
// (papers6/0369, "enemies" before a brace). A frame, and a column that ends where the next one begins, keep TeX's width.
func (line linePieces) closeWords() {
	if line.ends || len(line.edges) > 0 || line.box.smallPrint {
		return
	}
	found := false
	for index, piece := range line.pieces {
		if parts := piece.Elements(); len(parts) != 1 || parts[0].Name != "mtext" || !printedWider(parts[0], line.distances[index]) {
			continue
		}
		appendStyle(piece, noWider)
		found = true
	}
	if found {
		appendStyle(line.box, noWider)
	}
}

// scriptSizes are the sizes of the text, of a script and of a script of a script on the page. TeX's fonts for the small sizes have wider letters
// than the page's, so that the sign after a text in a script stood off (papers/0144).
var scriptSizes = [...]float64{12, 8.4, 6}

// printedWider is whether TeX's distance, in points, is somewhat more than the words and the space after them take on the page.
func printedWider(words *Node, distance float64) bool {
	own, size := wordsWidth(words)
	if tokenString(words) == "_" {
		return distance < size // the rule of \_ is twice as long in the paper's letters: a gap stood behind it (papers6/0933)
	}
	least := own
	if hasFace(words) {
		least = narrowFace * own
	}
	return distance > least*size && distance < widerLetters*own*size
}

// wordsWidth is the width of the words and the space after them on the page, in ems, and the size of their letters there in points.
func wordsWidth(words *Node) (own, size float64) {
	size = scriptSizes[min(scriptDepth(words), len(scriptSizes)-1)]
	own = float64(mathwidth.Text(tokenString(words))) / 1000
	if slices.Contains(strings.Fields(words.Get("class")), mathml.SmallCapsClass) {
		own = smallCapitals * float64(mathwidth.Text(strings.ToUpper(tokenString(words)))) / 1000
	}
	if _, space, ok := strings.Cut(words.Get("style"), spaceStyle); ok {
		number, _, _ := strings.Cut(space, "em")
		room, _ := strconv.ParseFloat(number, 64)
		own += room
	}
	return own, size
}

func hasFace(words *Node) bool {
	return slices.ContainsFunc(strings.Fields(words.Get("class")), func(class string) bool {
		return class == mathml.SerifWordsClass || class == mathml.SansWordsClass || class == mathml.MonoWordsClass
	})
}
