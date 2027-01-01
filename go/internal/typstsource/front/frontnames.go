package front

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// Authors who have only a name (split from frontgrid.go): lines of names, parted as the page parts them.

// namesAlone: the authors have only names (their affiliations stand in notes) and LaTeX parted them by no more than
// \and often does: lines of names (papers5/1263), with what stands between two of them. A column of its own for each
// would tear them apart; names set wide apart keep their columns (papers4/1159).
func namesAlone(ctx *core.Ctx) (between []string, ok bool) {
	for _, author := range fm(ctx).authors {
		if len(affiliationLinesOf(ctx, author)) > 0 || slices.ContainsFunc(author.Emails, func(email string) bool { return printsEmail(ctx, author, email) }) {
			return nil, false
		}
	}
	layout, ok := readWordLayout(ctx, authorNames(ctx))
	if !ok {
		return nil, false
	}
	apart := false // some names stand further apart than words, as \and parts them
	for _, line := range layout.lines {
		for at := 1; at < len(line); at++ {
			step := layout.chainStep(line[at-1], line[at])
			if step > andGapPt || layout.space > 0 && step > float64(andGapSpaces*layout.space) {
				return nil, false
			}
			apart = apart || !layout.joined(line[at-1], line[at])
		}
	}
	return layout.betweenNames(), apart
}

// betweenNames: what the page sets after each name but the last: a comma in running text, the space it leaves between
// two names it sets apart, the end of the line; a comma before the last two only where it prints one (papers3/0790).
// Nil where the lines do not hold the authors in order.
func (layout *authorLayout) betweenNames() []string {
	if !layout.contiguous() {
		return nil
	}
	between := []string{}
	for _, line := range layout.lines {
		for at, author := range line {
			comma := ""
			if layout.commaAfter(author) {
				comma = ","
			}
			switch {
			case at == len(line)-1:
				between = append(between, comma+` \ `)
			case layout.joined(author, line[at+1]):
				between = append(between, ", ")
			default:
				between = append(between, comma+"#h("+PtText(layout.chainStep(author, line[at+1]))+", weak: true)")
			}
		}
	}
	return between[:len(between)-1]
}

// commaAfter: the page prints a comma after the name, fused to it or to its marks or by itself, before the next name.
func (layout *authorLayout) commaAfter(author int) bool {
	name := layout.boxes[author]
	last := wordBox(layout.words[name.end])
	end := math.Inf(1)
	for at, other := range layout.boxes {
		if at != author && other.first[0] > last[2] && other.first[1] < last[3] && other.first[3] > last[1] {
			end = min(end, other.first[0])
		}
	}
	for at, word := range layout.words {
		box := wordBox(word)
		centre := (box[1] + box[3]) / 2
		beside := box[0] >= last[2]-1 && box[2] <= end+1 && centre > last[1]-1 && centre < last[3]+1
		if (at == name.end || beside) && strings.HasSuffix(strings.TrimSpace(word.Text), ",") {
			return true
		}
	}
	return false
}

// andGapPt, andGapSpaces: the widest gap between two names, in points and in spaces of their font, that still reads as
// a line of names. \and leaves some 23 to 36 points, which stand wide apart in a small font (papers5/1361).
const (
	andGapPt     = 35
	andGapSpaces = 7.5
)
