package html

import (
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

const defaultTextFont = "Georgia, serif"

// numberedFormula is a display of one formula and its number behind it, numberBefore one with the number before it (leqno), and roomyFormula
// the formula of either, if it is no alignment and has no links below it. One that the class sets at the left (fleqn,
// papers2/0438) is no such formula.
const (
	numberedFormula = `.display_math:not([data-qed-line]):not([data-noted]):has(> [data-kind="math"]:first-child + [data-kind="text"]:last-child)`
	numberBefore    = `.display_math:not([data-qed-line]):not([data-noted]):has(> [data-kind="text"]:first-child + [data-kind="math"]:last-child)`
	leftLine        = `mpadded[style*="` + mathexport.LeftLine + `"]`
	leftSet         = `:has(> math > ` + leftLine + `, > math > semantics > ` + leftLine + `)`
	roomyFormula    = `:not([data-aligned-row]) > [data-kind="math"]:has(> math[display="block"]:only-child):not(` + leftSet + `)`
)

// formulaRoomCSS keeps a quad between a formula that nearly fills its line and its number, as TeX does; a formula that leaves less room has
// its number on a line of its own (papers2/0441). The formula stands in the middle as long as there is more room than that.
const formulaRoomCSS = numberedFormula + roomyFormula + roomBehind + "\n" + numberBefore + roomyFormula + roomBefore + "\n" +
	numberedFormula + roomyFormula + ` > math, ` + numberBefore + roomyFormula + ` > math { grid-column: 2; }` + "\n"

// leftSetCSS: the classes with fleqn write a formula as a line of text that begins at the left. The box of that line is as wide as the column
// of the print, on the page as wide as the page's.
const leftSetCSS = `.display_math > [data-kind="math"]` + leftSet + ` > math ` + leftLine + ` { width: 100% !important; }` + "\n"

// linkedLabelCSS: the pieces of a label with a link in it are boxes of their own beside the formula, and a space at the edge of one was not
// shown: "ineq(55.4)" (books/0004).
const linkedLabelCSS = `.display_math > [data-kind="text"]:has(+ a[data-kind="reference"]), ` +
	`.display_math > a[data-kind="reference"] + [data-kind="text"] { white-space: break-spaces; }` + "\n"

const (
	roomBehind = ` { display: inline-grid; grid-template-columns: minmax(0, 1fr) auto minmax(1em, 1fr); }`
	roomBefore = ` { display: inline-grid; grid-template-columns: minmax(1em, 1fr) auto minmax(0, 1fr); }`
)

// mergedTagMath selects the letters and signs beside the words of an equation label.
const mergedTagMath = `:is(mtd[intent=":equation-label"], mtd[data-intent=":equation-label"]) > mtext ~ ` +
	`:is(mi, mo, mfrac, msub, msup, msubsup, mover, munder, munderover, msqrt, mroot, mtable)`

// equationNumberCSS sets MathML equation-label cells in the document's body text font, size and
// weight while preserving author mtext/colour overrides and math inside .tag-formula. The formula of a tag that also has words stands in the
// cell without a wrapper of its own (\tag{for $r=1/2$}; books/0004): its letters and signs stand beside the words.
func (p *Paper) equationNumberCSS() string {
	return formulaRoomCSS + leftSetCSS + linkedLabelCSS + labelApartCSS + p.labelLineStyle() + `mtd[intent=":equation-label"], mtd[data-intent=":equation-label"] { font-family: ` + p.bodyTextFont() + `; font-size: 1rem; font-weight: 400; font-style: normal; font-kerning: normal; }` + "\n" +
		`mtd[intent=":equation-label"] .tag-formula, mtd[data-intent=":equation-label"] .tag-formula, ` + mergedTagMath + ` { font-family: ` + mathexport.MathFontFamily + `; }` + "\n" + p.leftNumberCSS()
}

// leftNumberCSS sets the numbers of alignments at the left where the class prints them there (amsart, leqno; papers6/0625). A number stays
// the last cell of its row, which is read after the formula, and is moved over the line: its table leaves the first 5rem free. A share of the
// line is one of the table in the cell, so the place of the table is counted in the width of the display (cqw).
func (p *Paper) leftNumberCSS() string {
	if p.doc == nil || p.doc.PageGeometry == nil || p.doc.PageGeometry.TagsLeft == nil || !*p.doc.PageGeometry.TagsLeft {
		return ""
	}
	const (
		label    = `mtd[intent=":equation-label"]:last-child`
		numbered = `.display_math:has(mtable[style*="width:100%"] > mtr > ` + label + `)`
		// The number of a split or an aligned stands at the middle of its lines and is recorded after them.
		after = numberedFormula
		table = `.display_math mtable[style*="width:100%"]:has(> mtr > ` + label + `)`
	)
	// The row that ends a proof is narrower by the room of its sign (proofQEDCSS, --beside), and stands under the others all the same.
	middle := `[data-aligned-row]` + numbered + ` { --at: calc(max(5rem, min(calc(50cqw - var(--row) / 2), calc(100cqw - var(--row))))); }` + "\n" +
		`[data-aligned-row][data-qed-line]` + numbered + ` { --at: calc(max(5rem, min(calc(50cqw + var(--beside) / 2 - var(--row) / 2), calc(100cqw - var(--row))))); }` + "\n"
	if p.doc.PageGeometry.DisplayIndentSP != nil {
		// The rows begin at the left too, behind their number (leftDisplaysCSS).
		middle = `.display_math mtable[class="gather"] > mtr:has(> ` + label + `) > mtd[columnalign="center"] { --indent: 0rem; }` + "\n"
	}
	return numbered + ` { container-type: inline-size; --before: 5rem; --at: 5rem; }` + "\n" + middle +
		table + ` { margin-inline-start: var(--at) !important; width: calc(100cqw - var(--at)) !important; }` + "\n" +
		table + ` > mtr > ` + label + ` { position: relative; inset-inline-start: calc(-100% - var(--at)); transform: translateX(100%); }` + "\n" +
		after + ` { display: flex; flex-direction: row-reverse; justify-content: space-between; align-items: center; }` + "\n" +
		after + ` > [data-kind="text"] { flex: none; }` + "\n" +
		after + roomyFormula + roomBefore + "\n"
}

// bodyTextFont returns the CSS font-family of the document's upright normal-size text runs.
func (p *Paper) bodyTextFont() string {
	if p.doc == nil {
		return defaultTextFont
	}
	resolved, tiers := map[*paperdoc.Style]string{}, [3]map[string]int{{}, {}, {}}
	for _, node := range p.doc.Nodes {
		if node != nil {
			p.tallyNodeTextFonts(node.Content, resolved, &tiers)
		}
	}
	for _, counts := range tiers {
		if family := dominantFont(counts); family != "" {
			return family
		}
	}
	return defaultTextFont
}

func (p *Paper) tallyNodeTextFonts(content []*paperdoc.Span, resolved map[*paperdoc.Style]string, tiers *[3]map[string]int) {
	for _, span := range content {
		if span == nil || span.Type != "text" || span.LineBreak || span.Script != nil || span.Style == nil || span.Text == nil {
			continue
		}
		count := utf8.RuneCountInString(strings.TrimSpace(*span.Text))
		if count == 0 {
			continue
		}
		family, cached := resolved[span.Style]
		if !cached {
			family = p.resolvedFontFamily(span.Style)
			resolved[span.Style] = family
		}
		if family != "" {
			tiers[textFontTier(span.Style, p.base)][family] += count
		}
	}
}

func textFontTier(s *paperdoc.Style, base int64) int {
	if base > 0 && s.SizeSP != nil && *s.SizeSP == base {
		if s.Series != nil && *s.Series == "m" && s.Shape != nil && *s.Shape == "n" {
			return 0
		}
		return 1
	}
	return 2
}

func (p *Paper) resolvedFontFamily(style *paperdoc.Style) string {
	raw := style.Map()
	decoded, ok := stylemodel.DecodeStyle(raw)
	if !ok {
		return ""
	}
	if fontmodel.ForStyle(map[string]any{"fonts": p.doc.Extra["fonts"]}, raw) != nil {
		return htmlkit.FontFamilyStyle(p.doc, style)
	}
	if decoded.Generic == "" || decoded.Generic == "unknown" {
		return ""
	}
	return decoded.Generic
}

func dominantFont(counts map[string]int) string {
	best, bestCount := "", 0
	for family, count := range counts {
		if count > bestCount || (count == bestCount && family < best) {
			best, bestCount = family, count
		}
	}
	return best
}
