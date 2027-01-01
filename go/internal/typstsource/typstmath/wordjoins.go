package typstmath

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// printedSpace is the attribute with the space TeX printed behind a piece of a text in a formula, in ems of the text.
const printedSpace = "data-relatex-space"

// leastWordSpace is the least space that parts two words, a fifth of an em.
const leastWordSpace = 2.0

// spaceBeforeWords puts the space printed behind a piece of a text into its words when the next piece is words too, for the two become one
// string: \text{by \eqref{x}} was "by(3.24)" (books/0001). Before a formula the blank between the two is that space.
func spaceBeforeWords(node, next *xmltree.Node, written string) string {
	end := strings.LastIndexByte(written, '"')
	if end < 1 || !wordsToken.MatchString(written) || written[end-1] == ' ' || Length(node.Attrs[printedSpace]) < leastWordSpace ||
		!positionedChunk(next) || unwrapSingle(next).Name != "mtext" || strings.HasPrefix(next.Content(), " ") {
		return written
	}
	return written[:end] + " " + written[end:]
}

// wordsToken is a string, in the functions of its face or in none, or some of them one against the other.
var wordsToken = regexp.MustCompile(`\A(?:(?:(?:italic|mono|sans|bold)\()*"(?:[^"\\]|\\.)*"\)*)+\z`)

// joinWords sets the pieces of one text in two faces one against the other, where Typst prints a space between two tokens: the first has the
// printed space at its end where there is one ("one "italic("two ")"three", bold("R")"ead"). Two boxes side by side stay two tokens, for
// the space at the edge of a box is not written.
// Empty tokens go.
func joinWords(tokens []string, placed []bool, bare map[int]bool) (joined []string, chunks []bool) {
	before := -1
	for index, token := range tokens {
		if token == "" {
			continue
		}
		last := len(joined) - 1
		if last >= 0 && (placed[before] && placed[index] || bare[before] && bare[index]) && wordsToken.MatchString(token) &&
			wordsToken.MatchString(joined[last]) && !(wordToken.MatchString(token) && wordToken.MatchString(joined[last])) {
			joined[last] += token
		} else {
			joined, chunks = append(joined, token), append(chunks, placed[index])
		}
		before = index
	}
	return joined, chunks
}
