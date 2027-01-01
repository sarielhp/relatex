package html

import "strings"

// authorBoxes are the boxes of several authors (\and), which stand beside each other as far as the page is wide, as TeX sets them.
var authorBoxes = []string{
	authorBox + `:has(+ .table-scroll)`, authorBox + `:has(+ [data-line-break] + .table-scroll)`,
	`[data-align="center"] > .table-scroll + .table-scroll:has(> table[role="presentation"])`,
	`[data-align="center"] > .table-scroll + [data-line-break] + .table-scroll:has(> table[role="presentation"])`,
}

// authorBoxCSS sets them so. A break the document has between two boxes, which separates their words for a reader, does not begin a line.
// The room a style leaves over the first row of a box (the 24 points of NeurIPS over its first author) stands over the line of all
// boxes in print and does not push one name below the others (papers3/0789).
var authorBoxCSS = ofAuthorBoxes("") + `{ display: inline-block; width: auto; min-width: 0 !important; max-width: 100%; margin-inline: .5em; vertical-align: top; }
` + ofAuthorBoxes(` tr:first-child [data-lead="line"]::before`) + `{ display: none; }
` + ofAuthorBoxes(` tr[data-row="0"]`) + `{ height: auto !important; }
[data-align="center"] > .table-scroll + [data-line-break]:has(+ .table-scroll) > br { display: none; }
`

const authorBox = `[data-align="center"] > .table-scroll:has(> table[role="presentation"])`

func ofAuthorBoxes(part string) string { return strings.Join(authorBoxes, part+", ") + part + " " }
