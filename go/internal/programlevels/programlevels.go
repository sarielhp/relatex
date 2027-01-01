// Package programlevels finds the levels of an algorithm's lines for a listener. The indentation says which lines belong to
// a loop, and it is only seen. The web page and the tagged PDF both take the levels from here.
package programlevels

import (
	"regexp"
	"slices"
	"strings"
)

// StepEm is the least step between two levels: blanks and signs move the lines of one level by less, nesting by more.
const StepEm = .5

var (
	// programLabel is the start of a line that says what the algorithm takes and gives. Such lines before the first
	// statement may stand left of all statements; they are no level.
	programLabel = regexp.MustCompile(`(?i)^(require|ensure|inputs?|outputs?|data|result)\s*:`)
	// programCount is a line number.
	programCount = regexp.MustCompile(`^[(\[]?[0-9]+[)\]]?[.:]?\s*`)
	// programEnd is the start of a line that ends a block.
	programEnd = regexp.MustCompile(`(?i)^(\}|(end\s*(if|for|foreach|while|loop|repeat|case|switch|procedure|function)?|until|fi|od|done|esac)\b)`)
	// programOpen is a word that opens a block. Without one, lines set further in are no blocks.
	programOpen = regexp.MustCompile(`(?i)\b(do|then|else|repeat|loop|begin|procedure|function|foreach|forall|while|for|if)\b`)
)

// Line is a line of an algorithm: its words, a sign for each formula, and its indentation in ems.
type Line struct {
	Text   string
	Indent float64
}

// Words is the text of a line behind its number.
func Words(text string) string {
	return programCount.ReplaceAllString(strings.TrimSpace(text), "")
}

// Of are the levels of the lines, 1 for the first statement and 0 for the labels before it.
func Of(lines []Line) []int {
	levels, edges := make([]int, len(lines)), []float64{}
	for at, line := range lines {
		if len(edges) == 0 && programLabel.MatchString(line.Text) {
			continue
		}
		for len(edges) > 1 && line.Indent < edges[len(edges)-1]-StepEm {
			edges = edges[:len(edges)-1]
		}
		switch {
		case len(edges) == 0 || line.Indent > edges[len(edges)-1]+StepEm:
			edges = append(edges, line.Indent)
		case line.Indent < edges[len(edges)-1]-StepEm: // left of the first statement
			edges[0] = line.Indent
		}
		levels[at] = len(edges)
	}
	return levels
}

// Needed reports an algorithm with nested blocks that prints no word where one ends: many print "end if", and need no more.
func Needed(lines []Line, levels []int) bool {
	return slices.Max(append(levels, 0)) > 1 &&
		slices.ContainsFunc(lines, func(line Line) bool { return programOpen.MatchString(line.Text) }) &&
		!slices.ContainsFunc(lines, func(line Line) bool { return programEnd.MatchString(line.Text) })
}
