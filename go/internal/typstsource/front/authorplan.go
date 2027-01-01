package front

import (
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// The author block's plan (authorplan.go): what the block rebuilt from the front matter prints, and in what
// arrangement, decided before any of it is written. A note is written once, where it is first rendered, so the plan
// is compared with the recorded author blocks (authorrecord.go) before it is rendered.

// authorPiece: one thing the author block prints.
type authorPiece struct {
	kind   string // "name", "affiliation" or "email"
	author AuthorInfo
	text   string     // the affiliation's or the address's text
	label  []markPart // the affiliation's label
}

// authorLine: one line of an author entry: its pieces, joined by commas, after a printed label ("Email: "). between:
// what stands after each piece but the last in place of the comma, nil for commas.
type authorLine struct {
	lead    string
	pieces  []authorPiece
	between []string
}

// authorEntry: lines standing together, centred: one author's block, or a part of the shared list.
type authorEntry struct {
	setup string // Typst rules before the lines
	lines []authorLine
}

// authorPlan: the author block's entries, one under the other, or in a grid of columns, or in the printed rows of a
// grid (indexes into entries).
type authorPlan struct {
	entries []authorEntry
	columns int
	rows    [][]int
	// fromPage: the arrangement was read off the printed page, not the order of the recorded blocks.
	fromPage bool
	boxed    bool // the marks after a name take no height (line groups keep LaTeX's line pitch)
}

func nameLine(author AuthorInfo) authorLine {
	return authorLine{pieces: []authorPiece{{kind: "name", author: author}}}
}

func affiliationPiece(affiliation string, label []markPart) authorLine {
	return authorLine{pieces: []authorPiece{{kind: "affiliation", text: affiliation, label: label}}}
}

func emailPiece(author AuthorInfo, email string) authorPiece {
	return authorPiece{kind: "email", author: author, text: email}
}

// render: the plan as Typst source.
func (plan authorPlan) render(ctx *core.Ctx, env core.Env) string {
	parts := make([]string, len(plan.entries))
	for index, entry := range plan.entries {
		lines := make([]string, len(entry.lines))
		for at, line := range entry.lines {
			lines[at] = line.render(ctx, env, plan.boxed)
		}
		parts[index] = InTitleBlock(ctx, entry.setup+strings.Join(lines, ` \ `))
	}
	return arrangeEntries(parts, plan.columns, plan.rows)
}

func (line authorLine) render(ctx *core.Ctx, env core.Env, boxed bool) string {
	output := strings.Builder{}
	output.WriteString(line.lead)
	for at, piece := range line.pieces {
		switch {
		case at > 0 && line.between != nil:
			output.WriteString(line.between[at-1])
		case at > 0:
			output.WriteString(", ")
		}
		output.WriteString(piece.render(ctx, env, boxed))
	}
	return output.String()
}

// arrangeEntries: rendered entries in the rows of a grid, in a grid of columns, or one under the other.
func arrangeEntries(parts []string, columns int, rows [][]int) string {
	switch {
	case rows != nil:
		return authorGridRows(parts, rows)
	case columns >= 2:
		return authorGrid(parts, columns)
	}
	return strings.Join(parts, "\n\n")
}

func (piece authorPiece) render(ctx *core.Ctx, env core.Env, boxed bool) string {
	switch piece.kind {
	case "affiliation":
		return affiliationLine(ctx, env, piece.text, piece.label)
	case "email":
		return emailLine(ctx, env, piece.text)
	}
	return strtext.Escape(piece.author.Name) + renderAuthorParts(ctx, env, piece.author.parts, boxed)
}
