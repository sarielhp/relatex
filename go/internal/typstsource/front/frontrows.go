package front

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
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
func layoutLineGroups(ctx *core.Ctx) ([][]int, *authorLayout, bool) {
	layout, ok := readAuthorLayout(ctx)
	if !ok || len(layout.lines) < 2 || !layout.contiguous() {
		return nil, nil, false
	}
	// A line holding cell-separated names is a grid's business, not a flowing line's.
	if !linesAllJoined(layout) {
		return nil, nil, false
	}
	nameWord := layout.nameWords()
	groups := [][]int{slices.Clone(layout.lines[0])}
	for lineIndex := 1; lineIndex < len(layout.lines); lineIndex++ {
		below := layout.lines[lineIndex]
		// A split stands only where words that are no name stand between the lines
		// and the authors above it print affiliation lines: those words are the
		// affiliation lines, not a rule or stray furniture.
		if layout.wordsBetweenLines(lineIndex, nameWord) && groupPrintsAffiliation(ctx, groups[len(groups)-1]) {
			groups = append(groups, slices.Clone(below))
		} else {
			groups[len(groups)-1] = append(groups[len(groups)-1], below...)
		}
	}
	if len(groups) >= 2 {
		return groups, layout, true
	}
	// No affiliation-separated split: where no author prints affiliation lines, the
	// layout's printed lines are pure name lines (papers5/1245), so each recorded line
	// stands as its own line. A wrapping name paragraph whose authors print affiliation
	// lines keeps its shared list below.
	if groupPrintsAffiliation(ctx, groups[0]) {
		return nil, nil, false
	}
	lineGroups := lastWordGroups(layout)
	if len(lineGroups) < 2 {
		return nil, nil, false
	}
	return lineGroups, layout, true
}

// lastWordGroups: the authors grouped by the printed line their name ends on, in order,
// so a name wrapping across a line break stays whole in the line where it finishes.
func lastWordGroups(layout *authorLayout) [][]int {
	lineYs := make([]float64, len(layout.lines))
	for index, line := range layout.lines {
		box := layout.boxes[line[0]].first
		lineYs[index] = (box[1] + box[3]) / 2
	}
	groups := make([][]int, len(layout.lines))
	line := 0
	for author, box := range layout.boxes {
		end := box.full
		if !layout.fromRoles && box.end >= 0 && box.end < len(layout.words) {
			end = wordBox(layout.words[box.end])
		}
		endY := (end[1] + end[3]) / 2
		nearest := 0
		for index := range lineYs {
			if absFloat(endY-lineYs[index]) < absFloat(endY-lineYs[nearest]) {
				nearest = index
			}
		}
		if nearest < line {
			nearest = line
		}
		line = nearest
		groups[line] = append(groups[line], author)
	}
	result := [][]int{}
	for _, group := range groups {
		if len(group) > 0 {
			result = append(result, group)
		}
	}
	return result
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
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
	if layout.fromRoles {
		return nil
	}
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
	if layout.fromRoles {
		return roleBoxesBetweenLines(layout.roleBoxes, aboveBox[3], belowBox[1])
	}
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
func groupPrintsAffiliation(ctx *core.Ctx, group []int) bool {
	for _, author := range group {
		if len(affiliationLinesOf(ctx, fm(ctx).authors[author])) > 0 {
			return true
		}
	}
	return false
}

// lineGroupBlock: the authors in their printed line groups: each group's names in one
// flowing line, its affiliation lines once under them, its addresses under those; the
// groups follow in one centred block, line for line as printed.
func lineGroupBlock(ctx *core.Ctx, env core.Env, groups [][]int, layout *authorLayout) string {
	_, labels := affiliationList(ctx)
	lines := []string{}
	extra := false
	for _, group := range groups {
		lines = append(lines, lineGroupNames(ctx, env, group))
		if affiliations := lineGroupAffiliations(ctx, env, group, labels); len(affiliations) > 0 {
			lines = append(lines, affiliations...)
			extra = true
		}
		if emails := lineGroupEmails(ctx, env, group); len(emails) > 0 {
			lines = append(lines, emails...)
			extra = true
		}
	}
	prefix := ""
	if !extra {
		// Pure name lines: the recorded author lines' pitch sets Typst's leading, so the
		// emitted lines sit the recorded distance apart (papers5/1245).
		prefix = authorLineLeading(ctx, layout)
	}
	return "#align(center)[" + prefix + strings.Join(lines, ` \ `) + "]"
}

// authorLinePitch: the recorded distance between the author lines' centres, in points.
func authorLinePitch(layout *authorLayout) float64 {
	if len(layout.lines) < 2 {
		return 0
	}
	gaps := []float64{}
	for index := 1; index < len(layout.lines); index++ {
		above := layout.boxes[layout.lines[index-1][0]].first
		below := layout.boxes[layout.lines[index][0]].first
		if gap := (below[1]+below[3])/2 - (above[1]+above[3])/2; gap > 0 {
			gaps = append(gaps, gap)
		}
	}
	if len(gaps) == 0 {
		return 0
	}
	slices.Sort(gaps)
	return gaps[len(gaps)/2]
}

// authorLineLeading: the `#set par(leading: ...);` setting the recorded author line pitch.
func authorLineLeading(ctx *core.Ctx, layout *authorLayout) string {
	pitch := authorLinePitch(layout)
	if pitch <= 0 {
		return ""
	}
	size := ctx.Page.TextSize
	if size <= 0 {
		size = pagesetup.DefaultTextSizePt
	}
	line := pagesetup.PageSetup{Pitch: pitch, TextSize: size}.ParLine()
	if line == "" {
		return ""
	}
	return line + "; "
}

// lineGroupNames: the group's names in one flowing line.
func lineGroupNames(ctx *core.Ctx, env core.Env, group []int) string {
	names := make([]string, len(group))
	for index, author := range group {
		names[index] = lineGroupName(ctx, env, fm(ctx).authors[author])
	}
	return strings.Join(names, ", ")
}

// lineGroupName: the author's name and its recorded parts, the printed marks boxed at zero
// height so a raised mark does not raise its line's height above the recorded pitch.
func lineGroupName(ctx *core.Ctx, env core.Env, author AuthorInfo) string {
	return strtext.Escape(author.Name) + renderAuthorParts(ctx, env, author.parts, true)
}

// lineGroupAffiliations: the group's affiliation lines, each once, with its label.
func lineGroupAffiliations(ctx *core.Ctx, env core.Env, group []int, labels map[string][]markPart) []string {
	lines := []string{}
	seen := map[string]bool{}
	for _, author := range group {
		for _, affiliation := range affiliationLinesOf(ctx, fm(ctx).authors[author]) {
			if seen[affiliation] {
				continue
			}
			seen[affiliation] = true
			line, _ := affiliationLine(ctx, env, affiliation, labels[affiliation])
			lines = append(lines, line)
		}
	}
	return lines
}

// lineGroupEmails: the group's printed addresses, in author order.
func lineGroupEmails(ctx *core.Ctx, env core.Env, group []int) []string {
	lines := []string{}
	for _, author := range group {
		for _, email := range fm(ctx).authors[author].Emails {
			if line, ok := emailLine(ctx, env, fm(ctx).authors[author], email); ok {
				lines = append(lines, line)
			}
		}
	}
	return lines
}
