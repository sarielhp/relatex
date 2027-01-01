package front

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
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
		// A split stands only where affiliation lines of the authors above it stand between the lines,
		// not a rule or stray furniture.
		if layout.affiliationBetweenLines(ctx, lineIndex, nameWord, groups[len(groups)-1]) {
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
		lineYs[index] = float64((box[1] + box[3]) / 2)
	}
	groups := make([][]int, len(layout.lines))
	line := 0
	for author, box := range layout.boxes {
		end := box.full
		if !layout.fromRoles && box.end >= 0 && box.end < len(layout.words) {
			end = wordBox(layout.words[box.end])
		}
		endY := float64((end[1] + end[3]) / 2)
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

// affiliationBetweenLines: words of an affiliation of the group's authors stand between the lines above and at
// lineIndex: their centre between the two name lines' boxes (a comma or a mark on a name line has its box inside
// that line's box, below its centre, and is no line of its own; papers2/0388's wrapping name paragraph must not
// split, nor papers6/1231's, whose raised marks reach over its second line).
func (layout *authorLayout) affiliationBetweenLines(ctx *core.Ctx, lineIndex int, nameWord []bool, group []int) bool {
	aboveBox := layout.boxes[layout.lines[lineIndex-1][0]].first
	belowBox := layout.boxes[layout.lines[lineIndex][0]].first
	if layout.fromRoles {
		return groupPrintsAffiliation(ctx, group) && roleBoxesBetweenLines(layout.roleBoxes, aboveBox[3], belowBox[1])
	}
	known := map[string]bool{}
	for _, author := range group {
		for _, affiliation := range affiliationLinesOf(ctx, fm(ctx).authors[author]) {
			for word := range strings.FieldsSeq(affiliation) {
				known[markup.ComparableText(word)] = true
			}
		}
	}
	for at, word := range layout.words {
		if text := markup.ComparableText(word.Text); nameWord[at] || !known[text] || len([]rune(text)) < 3 {
			continue
		}
		box := wordBox(word)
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

// planLineGroups: the authors in their printed line groups: each group's names in one
// flowing line, its affiliation lines once under them, its addresses under those; the
// groups follow in one centred entry, line for line as printed.
func planLineGroups(ctx *core.Ctx, groups [][]int, layout *authorLayout) authorPlan {
	_, labels := affiliationList(ctx)
	entry := authorEntry{}
	extra := false
	for _, group := range groups {
		names := authorLine{}
		for _, author := range group {
			names.pieces = append(names.pieces, authorPiece{kind: "name", author: fm(ctx).authors[author]})
		}
		below := append(lineGroupAffiliations(ctx, group, labels), lineGroupEmails(ctx, group)...)
		entry.lines = append(append(entry.lines, names), below...)
		extra = extra || len(below) > 0
	}
	if !extra {
		// Pure name lines: the recorded author lines' pitch sets Typst's leading, so the
		// emitted lines sit the recorded distance apart (papers5/1245).
		entry.setup = authorLineLeading(ctx, layout)
	}
	return authorPlan{entries: []authorEntry{entry}, fromPage: true, boxed: true}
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
		if gap := float64((below[1]+below[3])/2) - float64((above[1]+above[3])/2); gap > 0 {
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

// lineGroupAffiliations: the group's affiliation lines, each once, with its label.
func lineGroupAffiliations(ctx *core.Ctx, group []int, labels map[string][]markPart) []authorLine {
	lines := []authorLine{}
	seen := map[string]bool{}
	for _, author := range group {
		for _, affiliation := range affiliationLinesOf(ctx, fm(ctx).authors[author]) {
			if seen[affiliation] {
				continue
			}
			seen[affiliation] = true
			lines = append(lines, affiliationPiece(affiliation, labels[affiliation]))
		}
	}
	return lines
}

// lineGroupEmails: the group's printed addresses, in author order.
func lineGroupEmails(ctx *core.Ctx, group []int) []authorLine {
	lines := []authorLine{}
	for _, author := range group {
		for _, email := range fm(ctx).authors[author].Emails {
			if printsEmail(ctx, fm(ctx).authors[author], email) {
				lines = append(lines, authorLine{pieces: []authorPiece{emailPiece(fm(ctx).authors[author], email)}})
			}
		}
	}
	return lines
}
