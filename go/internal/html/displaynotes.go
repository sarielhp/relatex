package html

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathwidth"
	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A footnote called in a displayed formula has its mark right behind the formula in print (papers2/0235). The page's formula takes the
// line, so that the mark fell to the next one, at the left margin. A formula with its natural width and the mark stand in the middle
// together, on one baseline; a number stays at its margin. A row of an equation is a table as wide as the line: the mark goes back over
// it, to where the columns end.

// isNoteCall is whether a span of a display is the mark of a note: its call, or the mark set again without a link (\footnotemark[1]).
func isNoteCall(span *paperdoc.Span) bool {
	return span.Type == "note_reference" || span.Type == "text" && span.Script != nil && *span.Script == "super"
}

// withoutNoteCalls is the content of a display without the marks of the notes that its formula calls.
func withoutNoteCalls(content []*paperdoc.Span) []*paperdoc.Span {
	if len(content) < 2 || !slices.ContainsFunc(content, isNoteCall) {
		return content
	}
	return slices.DeleteFunc(slices.Clone(content), isNoteCall)
}

// notedMark is the mark of a display whose formula calls notes: a formula, perhaps with its number beside it, and the calls behind it.
// The rows of a table that takes the line, without common columns of its equation, end half of their width behind the middle.
func (p *Paper) notedMark(content []*paperdoc.Span, columns bool) string {
	first := slices.IndexFunc(content, isNoteCall)
	if first < 1 || content[first-1].Type != "math" || content[first-1].Node == nil || len(withoutNoteCalls(content)) > 2 {
		return ""
	}
	formula := p.node(*content[first-1].Node).MathML
	if columns || formula == nil || !strings.Contains(*formula, `intent=":equation-label"`) {
		return " data-noted"
	}
	return ` data-noted style="--half:` + strconv.FormatFloat(float64(widestRow(pagetree.Parse(*formula)))/2000, 'f', -1, 64) + `em"`
}

// widestRow is the width of the widest row of the first table of a formula, its numbers aside, in thousandths of the text size.
func widestRow(formula *pagetree.Node) int {
	table := formula
	for table.Name != "mtable" {
		inner := mathwidth.Elements(table)
		if len(inner) == 0 {
			return 0
		}
		table = inner[0]
	}
	widest := 0
	for _, row := range mathwidth.Elements(table) {
		width := 0
		for _, cell := range mathwidth.Elements(row) {
			if intent, _ := cell.Attr("intent"); intent != ":equation-label" {
				width += mathwidth.Cell(cell)
			}
		}
		widest = max(widest, width)
	}
	return widest
}

const (
	notedFormula = `.display_math[data-noted]:not([data-aligned-row]):not([style])`
	notedRow     = `.display_math[data-noted][data-aligned-row]`
	notedTable   = `.display_math[data-noted][style]`
)

// callsOf are the calls in a display of the kind, with what the selector says of them besides. (An EPUB's style sheet may not hold :is.)
func callsOf(display, besides string) string {
	return display + ` > a[data-kind="note_reference"]` + besides + `, ` + display + ` > [data-script="super"]` + besides
}

// displayNotesCSS places the calls. A table that takes the line is followed by the calls on the same baseline, set back over it.
var displayNotesCSS = `.display_math[data-noted] { display: flex; align-items: baseline; text-align: start; }
.display_math[data-noted] > [data-kind] { flex: none; min-width: 0; }
.display_math[data-noted] > [data-kind="math"] { display: block; width: auto; }
` + callsOf(`.display_math[data-noted]`, "") + ` { position: relative; top: -.5em; }
` + notedFormula + ` > [data-kind="math"] { margin-inline-start: auto; }
` + notedFormula + ` > [data-kind="math"] > math { display: inline math; }
` + callsOf(notedFormula, `:last-child`) + `, ` + callsOf(notedFormula, `:has(+ [data-kind="text"]:not([data-script]))`) + ` { margin-inline-end: auto; }
` + notedTable + ` { --ends: calc(50% + var(--half) - .75em); }
` + notedRow + ` { --beside: 0rem; --ends: calc(var(--at) + var(--row) - .35em); }
` + notedTable + ` > [data-kind="math"] { --table: 100%; flex: 0 0 var(--table); margin-inline-end: calc(var(--ends) - 100%); }
` + notedTable + ` > [data-kind="text"]:first-child + [data-kind="math"] { --table: calc(100% - 5rem); }
`
