package front

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// planOwnLines: every author on a line of their own with their affiliations behind the name, as acmart's journal
// formats print them ("PEIYING ZHANG, City University of Hong Kong, China", papers5/1226): one block of such lines, not
// a name with its affiliation below it. False unless each recorded author block is one author's line and nothing else, or
// the page shows the lines.
func planOwnLines(ctx *core.Ctx) (authorPlan, bool) {
	blocks, authors := fm(ctx).authorBlocks, fm(ctx).authors
	if len(authors) < 2 {
		return authorPlan{}, false
	}
	if len(blocks) != len(authors) {
		return planPrintedLines(ctx)
	}
	_, labels := affiliationList(ctx)
	entry := authorEntry{}
	for at, author := range authors {
		affiliations, line := affiliationLinesOf(ctx, author), nameLine(author)
		for _, affiliation := range affiliations {
			line.pieces = append(line.pieces, authorPiece{kind: "affiliation", text: affiliation, label: labels[affiliation]})
		}
		spans := markup.BlockSpans(ctx.Node(blocks[at]))
		if len(affiliations) == 0 || slices.ContainsFunc(spans, breaksLine) ||
			markup.ComparableText(remainingText(spans)) != markup.ComparableText(author.Name+strings.Join(affiliations, "")) {
			return authorPlan{}, false
		}
		entry.lines = append(entry.lines, line)
	}
	return authorPlan{entries: []authorEntry{entry}, fromPage: true}, true
}

// planPrintedLines: authors recorded in one block of whom each stands alone on a printed line with their affiliations and
// addresses behind the name (jmlr2e's \name A \addr B \email c \\, papers6/1388). False when the words of a line are others.
func planPrintedLines(ctx *core.Ctx) (authorPlan, bool) {
	layout, ok := readWordLayout(ctx, authorNames(ctx))
	if !ok || !layout.contiguous() || len(layout.lines) != len(layout.boxes) {
		return authorPlan{}, false
	}
	entry, behind := authorEntry{}, false
	for at, author := range fm(ctx).authors {
		line := ownLine(ctx, author)
		texts := make([]string, len(line.pieces))
		for index, piece := range line.pieces {
			texts[index] = piece.text
		}
		if markup.ComparableText(layout.lineText(at)) != markup.ComparableText(author.Name+strings.Join(texts, "")) {
			return authorPlan{}, false
		}
		behind = behind || len(line.pieces) > 1
		entry.lines = append(entry.lines, line)
	}
	return authorPlan{entries: []authorEntry{entry}, fromPage: true}, behind
}

// ownLine is an author's name with their affiliations and printed addresses behind it.
func ownLine(ctx *core.Ctx, author AuthorInfo) authorLine {
	_, labels := affiliationList(ctx)
	line := nameLine(author)
	for _, affiliation := range affiliationLinesOf(ctx, author) {
		line.pieces = append(line.pieces, authorPiece{kind: "affiliation", text: affiliation, label: labels[affiliation]})
	}
	for _, email := range author.Emails {
		if printsEmail(ctx, author, email) {
			line.pieces = append(line.pieces, emailPiece(author, email))
		}
	}
	return line
}

// lineText is what the page prints on the line of an author's name.
func (layout *authorLayout) lineText(author int) string {
	const sameLine = 4 // points between the middles of words of one line, as for the names
	name := layout.boxes[author].first
	text := strings.Builder{}
	for _, word := range layout.words {
		if box := wordBox(word); absFloat(float64((box[1]+box[3])/2)-float64((name[1]+name[3])/2)) < sameLine {
			text.WriteString(word.Text)
		}
	}
	return text.String()
}
