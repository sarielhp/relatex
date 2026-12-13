package typstsource

import (
	"slices"
	"strings"
)

// Elsarticle-style line groups (split from frontgrid.go): authors the page prints line by line
// with their affiliation lines between.

// layoutLineGroups: author groups the layout prints line by line with other text between
// the lines (papers6/1119: elsarticle sets one author's name, their affiliation lines,
// then the next affiliation's authors on one line): printed lines joined within a line
// (running text), split where words that are no name stand between the lines and the
// authors above the split print affiliation lines. A name paragraph wrapping has no words
// between its lines and stays one group, so the shared list stands. False when the layout
// is unread, the lines are not the authors in order, a line holds cell-separated names,
// or no split stands.
func (e *exporter) layoutLineGroups() ([][]int, bool) {
	layout, ok := e.readAuthorLayout()
	if !ok || len(layout.lines) < 2 || !layout.contiguous() {
		return nil, false
	}
	// A line holding cell-separated names is a grid's business, not a flowing line's.
	if !linesAllJoined(layout) {
		return nil, false
	}
	nameWord := layout.nameWords()
	groups := [][]int{slices.Clone(layout.lines[0])}
	for lineIndex := 1; lineIndex < len(layout.lines); lineIndex++ {
		below := layout.lines[lineIndex]
		// A split stands only where words that are no name stand between the lines
		// and the authors above it print affiliation lines: those words are the
		// affiliation lines, not a rule or stray furniture.
		if layout.wordsBetweenLines(lineIndex, nameWord) && e.groupPrintsAffiliation(groups[len(groups)-1]) {
			groups = append(groups, slices.Clone(below))
		} else {
			groups[len(groups)-1] = append(groups[len(groups)-1], below...)
		}
	}
	if len(groups) < 2 {
		return nil, false
	}
	return groups, true
}

// linesAllJoined: every pair of names next to each other on a line is set in running text.
func linesAllJoined(layout *authorLayout) bool {
	for _, line := range layout.lines {
		for at := 1; at < len(line); at++ {
			if !layout.joined(line[at-1], line[at]) {
				return false
			}
		}
	}
	return true
}

// nameWords: which layout words are parts of an author's name.
func (layout *authorLayout) nameWords() []bool {
	nameWord := make([]bool, len(layout.words))
	for _, box := range layout.boxes {
		for at := box.start; at <= box.end; at++ {
			nameWord[at] = true
		}
	}
	return nameWord
}

// wordsBetweenLines: a word that is no part of a name stands on its own line between
// the lines above and at lineIndex: its centre between the two name lines' boxes (a comma or a
// mark on a
// name line has its box inside that line's box, below its centre, and is no line of
// its own; papers2/0388's wrapping name paragraph must not split).
func (layout *authorLayout) wordsBetweenLines(lineIndex int, nameWord []bool) bool {
	aboveBox := layout.boxes[layout.lines[lineIndex-1][0]].first
	belowBox := layout.boxes[layout.lines[lineIndex][0]].first
	for at, word := range layout.words {
		if nameWord[at] {
			continue
		}
		box := wordBox(word)
		if box[2]-box[0] <= 0 {
			continue
		}
		if centre := (box[1] + box[3]) / 2; centre > aboveBox[3] && centre < belowBox[1] {
			return true
		}
	}
	return false
}

// groupPrintsAffiliation: some author of the group prints affiliation lines.
func (e *exporter) groupPrintsAffiliation(group []int) bool {
	for _, author := range group {
		if len(e.affiliationLinesOf(e.authors[author])) > 0 {
			return true
		}
	}
	return false
}

// lineGroupBlock: the authors in their printed line groups: each group's names in one
// flowing line, its affiliation lines once under them, its addresses under those; the
// groups follow in one centred block, line for line as printed.
func (e *exporter) lineGroupBlock(groups [][]int) string {
	_, labels := e.affiliationList()
	lines := []string{}
	for _, group := range groups {
		lines = append(lines, e.lineGroupNames(group))
		lines = append(lines, e.lineGroupAffiliations(group, labels)...)
		lines = append(lines, e.lineGroupEmails(group)...)
	}
	return "#align(center)[" + strings.Join(lines, ` \ `) + "]"
}

// lineGroupNames: the group's names in one flowing line.
func (e *exporter) lineGroupNames(group []int) string {
	names := make([]string, len(group))
	for index, author := range group {
		names[index] = e.authorName(e.authors[author])
	}
	return strings.Join(names, ", ")
}

// lineGroupAffiliations: the group's affiliation lines, each once, with its label.
func (e *exporter) lineGroupAffiliations(group []int, labels map[string][]markPart) []string {
	lines := []string{}
	seen := map[string]bool{}
	for _, author := range group {
		for _, affiliation := range e.affiliationLinesOf(e.authors[author]) {
			if seen[affiliation] {
				continue
			}
			seen[affiliation] = true
			line, _ := e.affiliationLine(affiliation, labels[affiliation])
			lines = append(lines, line)
		}
	}
	return lines
}

// lineGroupEmails: the group's printed addresses, in author order.
func (e *exporter) lineGroupEmails(group []int) []string {
	lines := []string{}
	for _, author := range group {
		for _, email := range e.authors[author].emails {
			if line, ok := e.emailLine(e.authors[author], email); ok {
				lines = append(lines, line)
			}
		}
	}
	return lines
}
