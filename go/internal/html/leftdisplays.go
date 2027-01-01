package html

import (
	"fmt"
	"strconv"
)

// Classes with fleqn, and those of IOP, set displays at the left, a little in from the margin (decision 252). An equation is then a line that
// begins at the left (leftSetCSS), but the rows of an align or an eqnarray stood in the middle of the page, under equations at the left
// (papers5/1489).

// leftNumber gives the number of such an equation all the room that is left for it: its line is set to the right, and a short number pushed
// the formula 60px in. leftRow is a row of columns; its first column has a reserve before it (alignedSlack, an eighth of its width and
// the space beside a cell). leftGather is a row of a gather, and leftAlone a row
// without a number that is alone in its display; its table has a margin and its cell a padding of their own (aloneSlack).
const (
	leftNumber = `.display_math > [data-kind="math"]:first-child` + leftSet + ` + [data-kind="text"]:last-child { min-width: 5rem; }` + "\n"
	leftRow    = `.display_math[data-aligned-row]:has(mtable[class^="%s"]) { --at: calc(max(var(--before, 0rem), %srem - var(--left) / 8) - var(--shift)); }` + "\n"
	leftGather = `.display_math mtable[class="gather"] > mtr > mtd[columnalign="center"] { text-align: left !important; padding-inline-start: var(--indent, %srem) !important; }` + "\n"
	leftAlone  = `.display_math:not([data-aligned-row]) > [data-kind="math"] > math[display="block"]:has(> mtable[class^="%[1]s"]:not([style*="width:100%%"]), > mrow > mtable[class^="%[1]s"]:not([style*="width:100%%"]), > semantics > mrow > mtable[class^="%[1]s"]:not([style*="width:100%%"])) { width: max-content; margin-inline: %[2]srem auto; }` + "\n"
	leftSlack  = 0.925
	aloneSlack = 1.2
	// tableMargin is the margin of such a table, in rem.
	tableMargin = "0.8"
)

// leftDisplaysCSS sets displays as far in as print does, behind a number at the left. A class that sets them in the middle has no rule here.
func (p *Paper) leftDisplaysCSS() string {
	if p.doc == nil || p.doc.PageGeometry == nil {
		return ""
	}
	css := ""
	if indent := p.doc.PageGeometry.DisplayIndentSP; indent != nil {
		css += fmt.Sprintf(leftRow, "align", p.inText(*indent, leftSlack)) + fmt.Sprintf(leftAlone, "align", p.inText(*indent, aloneSlack)) +
			fmt.Sprintf(leftGather, p.inText(*indent, 0)) + fmt.Sprintf(leftAlone, "gather", "-"+tableMargin)
	}
	if indent := p.doc.PageGeometry.EqnarrayIndentSP; indent != nil {
		css += fmt.Sprintf(leftRow, "eqnarray", p.inText(*indent, leftSlack)) + fmt.Sprintf(leftAlone, "eqnarray", p.inText(*indent, aloneSlack))
	}
	if css == "" {
		return ""
	}
	return leftNumber + css
}

// inText is a length less a reserve, in sizes of the text.
func (p *Paper) inText(length int64, reserve float64) string {
	return strconv.FormatFloat(float64(length)/float64(max(p.base, 1))-reserve, 'f', 3, 64)
}
