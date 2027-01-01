package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/mathwidth"
	"github.com/sarielhp/relatex/internal/pagetree"
)

// TeX breaks a long formula in a sentence at the end of the line, a browser never: the whole page scrolled sideways for it
// (papers2/0518, a formula of two lines). Such a formula scrolls in a box of its own, as a display does.

// wideFormula is the width from which a formula in a sentence has its own box, in thousandths of an em: the text is 48rem wide.
const wideFormula = 46000

// wideFormulaCSS lets the box reach over the right margin nearly to the edge of the window, with room for the mark behind the
// formula, which stays on its line. A display and a table scroll themselves.
// The room above and below holds what reaches out of the line of a formula with fractions: with less it scrolls up and down too (books/0004).
const wideFormulaCSS = "[data-wide] { display: inline-block; max-width: min(100vw - 4rem, 50vw + 21rem); overflow-x: auto; vertical-align: middle; padding-block: .5rem; }\n" +
	".table-scroll [data-wide], .display_math [data-wide], [aria-hidden=\"true\"] [data-wide] { display: inline; max-width: none; overflow: visible; }\n"

// shortFormula is the length of a formula's markup that no wide one is under: a parse for every letter would cost too much.
const shortFormula = 1500

// wideMark is the attribute of a formula in a sentence that is wider than the text.
func wideMark(formula string) string {
	if len(formula) < shortFormula {
		return ""
	}
	for _, element := range mathwidth.Elements(pagetree.Parse(formula)) {
		if element.Name == "math" && !strings.Contains(formula[:strings.Index(formula, ">")+1], "display='block'") &&
			mathwidth.Reach(element) > wideFormula {
			return " data-wide"
		}
	}
	return ""
}

// wideDisplayCSS lets a display or a table that is wider than the text use the free margin beside it before it scrolls: a long line of a
// formula with its last sign hidden, and an empty margin next to it (papers6/0740). What is as wide as the text or narrower keeps the
// width of the text, and so its place. Boxes, cells and frames keep their contents. A formula and its number use the margin too before the number
// goes below the formula, where they are together a little wider than the text (papers5/1273: 9 of 800 pixels).
const wideDisplayCSS = ".display_math:not(td *, th *, [data-frame] *, .framed *, .panel *, pre *), .table-scroll:not(td *, th *, [data-frame] *, .framed *, .panel *, pre *) { box-sizing: border-box; width: fit-content; min-width: 100%; max-width: calc(100% + max(0px, 50vw - 26.5rem)); }\n" +
	".display_math:not([data-qed-line], [data-aligned-row], td *, th *, [data-frame] *, .framed *, .panel *, pre *):has(> [data-kind=\"math\"]:first-child + [data-kind=\"text\"]:last-child, > [data-kind=\"text\"]:first-child + [data-kind=\"math\"]:last-child) { width: max-content; }\n"
