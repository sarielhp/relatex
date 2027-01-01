package blocks

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// numberedRows are the rows of a display numbered at the right, for ltd-aligned-tags: each formula behind the lead that
// puts it where LaTeX sets it, in the middle of the line, and its number in a last column at the right edge. The
// columns of a Typst alignment are set right and left in turn, so the number's column is an even one, in every row the
// same. The tags are written ones (writtenTags). The rows of a gather have one middle each: a lead of their own, behind an empty column.
func numberedRows(plain, tags []string, counts []int, gathered bool) []string {
	columns := slices.Max(counts)
	columns += columns % 2
	rows := make([]string, len(plain))
	for i, row := range plain {
		cells := max(counts[i], 1)
		if gathered {
			row = "& #h(lead.at(" + strconv.Itoa(i) + ", default: 0pt)) " + row
			cells = columns
		} else {
			row = "#h(lead) " + row
		}
		if tags[i] != "" {
			row += strings.Repeat(" &", columns-cells) + " & #h(pad) " + tags[i]
		}
		rows[i] = row
	}
	return rows
}

// gatheredRows reports whether the displays of a group are gathers, every row one line of one cell.
func gatheredRows(ctx *core.Ctx, group []*paperdoc.Node, plain []string, counts []int) bool {
	for i, row := range plain {
		if counts[i] > 1 || len(cellLines(row)) > 1 {
			return false
		}
	}
	return !slices.ContainsFunc(group, func(display *paperdoc.Node) bool {
		math := ctx.Node(markup.ReqStr(display.Content[ctx.DisplayFormula(display.Content)].Node, "node"))
		return !strings.Contains(markup.ReqStr(math.MathML, "mathml"), `<mtable class="gather`)
	})
}

// tagsOptions are the named arguments of ltd-aligned-tags: rows with a middle each, or the distance from the left at
// which the document sets its displays.
func tagsOptions(ctx *core.Ctx, gathered bool) string {
	if ctx.Page.TagsLeft {
		return ", indent: 0pt" // centreRows puts half the room before the formula
	}
	options := ""
	if gathered {
		options += ", gathered: true"
	}
	return options + displayIndent(ctx)
}

// displayIndent is the named argument with the distance from the left at which the document sets its displays, "" where they stand in the middle.
func displayIndent(ctx *core.Ctx) string {
	document := ctx.Doc.Document
	if document == nil || document.PageGeometry == nil || document.PageGeometry.DisplayIndentSP == nil {
		return ""
	}
	return ", indent: " + strconv.FormatFloat(float64(*document.PageGeometry.DisplayIndentSP)/65781.76, 'f', 2, 64) + "pt"
}
