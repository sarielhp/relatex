package html

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// openBoxCSS draws the open box at the end of a proof in the fonts of the formulas, where it is as large as amsthm draws it, 0.6 by 0.675 em;
// a text font has none, and the browser took a smaller one from any font (papers2/0250).
const openBoxCSS = `[data-name="qed_open_square"], .proof [data-name="qed_open_square"] { font-family: ` + mathexport.MathFontFamily + `; font-size: 1em; }
`

// proofQEDCSS keeps a display's trailing QED paragraph (and optional equation tag) at the right
// end of the formula's line inside the proof panel without changing DOM nesting or sibling order.
// The display reserves a right gutter and clips horizontal scroll inside its math wrapper so long
// formulas never scroll behind the mark.
// The wrapper reaches into the room above and below the formula, where the display itself cuts off: a bracket of a fixed size is taller in
// the browser's font than LaTeX's box of it, and lost its tips (books/0005).
const proofQEDCSS = `.display_math[data-qed-line] { box-sizing: border-box; margin-bottom: 0; padding-inline-end: 2rem; min-height: 2.65rem; }
.display_math[data-qed-line="tag"] { padding-inline-end: 4.75rem; }
@media (min-width: 30rem) {
  .display_math[data-qed-line="mark"]:not([data-aligned-row]) { padding-inline-start: 2rem; }
  .display_math[data-qed-line="tag"]:not([data-aligned-row]) { padding-inline-start: 4.75rem; }
}
.display_math[data-qed-line="mark"]:not(:has(> [data-kind="text"]:first-child)) > [data-kind="math"], .display_math[data-qed-line="tag"] > [data-kind="math"] { display: block; width: auto; min-width: 0; overflow-x: auto; overflow-y: hidden; padding-block: .75rem; margin-block: -.75rem; }
.display_math[data-qed-line="mark"]:has(> [data-kind="text"]:first-child) { display: flex; align-items: center; padding-inline-start: .25rem; }
.display_math[data-qed-line="mark"]:has(> [data-kind="text"]:first-child) > [data-kind="text"] { flex: none; min-width: 2.5rem; }
.display_math[data-qed-line="mark"]:has(> [data-kind="text"]:first-child) > [data-kind="math"] { flex: 1; width: auto; min-width: min-content; text-align: center; }
.display_math[data-qed-line="below"] { display: flex; align-items: center; margin-bottom: 0; padding: .75rem .25rem .15rem; min-height: 0; }
@media (min-width: 30rem) {
  .display_math[data-qed-line="below"] { padding-inline-start: 2.75rem; }
}
.display_math[data-qed-line="below"] > [data-kind="math"] { flex: 1; width: auto; min-width: min-content; text-align: center; }
.display_math[data-qed-line="below"] > [data-kind="text"] { flex: none; min-width: 2.5rem; text-align: right; }
.display_math[data-qed-line][data-aligned-row] { --beside: 1.75rem; --at: calc(max(var(--before, 0rem), min(calc(50% + var(--beside) / 2 - var(--row) / 2), calc(100% - var(--row)))) - var(--shift)); }
.display_math[data-qed-line="tag"][data-aligned-row] { --beside: 4.5rem; }
p[data-qed-mark] { position: relative; display: flex; align-items: center; justify-content: flex-end; width: fit-content; height: 1.9rem; margin: -2.65rem 0 0 auto; white-space: nowrap; }
p[data-qed-mark="tag"] { column-gap: .4rem; }
p[data-qed-mark="below"] { height: auto; margin: 0 0 0 auto; padding-inline-end: .25rem; line-height: 1.1; }
p[data-qed-mark]:not(:last-child) { margin-bottom: 1.75rem; }
p[data-qed-mark="below"]:not(:last-child) { margin-bottom: 1rem; }
p[data-qed-alone] { text-align: right; }
p[data-qed-mark] [data-name="qed_open_square"], p[data-qed-mark] [data-name="qed"] { float: none; margin-left: 0; }
`

var qedEquationTag = regexp.MustCompile(`\A[\[(][^\]()]{1,24}[\])]\z`)

// qedTrailingKindFor returns "below" instead of "mark" when the display already carries a trailing
// equation tag at the right margin, so the QED box sits directly beneath the number without
// overlapping it.
func qedTrailingKindFor(display, node *paperdoc.Node) string {
	kind := qedTrailingKind(node)
	if kind == "mark" && displayHasTrailingTag(display) {
		return "below"
	}
	return kind
}

// displayHasTrailingTag reports whether a display_math block ends with a short equation tag text.
func displayHasTrailingTag(node *paperdoc.Node) bool {
	if node == nil || node.Type != "display_math" {
		return false
	}
	for _, span := range slices.Backward(node.Content) {
		if span == nil {
			continue
		}
		if span.Type == "text" && span.Text != nil {
			trimmed := strings.TrimSpace(*span.Text)
			if trimmed == "" {
				continue
			}
			return qedEquationTag.MatchString(trimmed)
		}
		return false
	}
	return false
}

// qedTrailingKind reports whether node is a trailing QED paragraph after a display inside a proof:
// "mark" for a lone QED symbol, "tag" when it also carries a short equation tag such as (1), or "".
func qedTrailingKind(node *paperdoc.Node) string {
	if node == nil || node.Type != "paragraph" || (node.Align != nil && *node.Align != "right") {
		return ""
	}
	hasMark, hasTag := false, false
	for _, span := range node.Content {
		if span == nil {
			continue
		}
		if isQEDSymbol(span) {
			if hasMark {
				return ""
			}
			hasMark = true
			continue
		}
		if span.Type != "text" || span.Text == nil {
			return ""
		}
		trimmed := strings.TrimSpace(*span.Text)
		if trimmed == "" {
			continue
		}
		if !hasMark || hasTag || !qedEquationTag.MatchString(trimmed) {
			return ""
		}
		hasTag = true
	}
	if !hasMark {
		return ""
	}
	if hasTag {
		return "tag"
	}
	return "mark"
}

// isQEDSymbol is whether a span of a proof is its end mark. amsart sets the mark as a letter of a symbol font, \textsquare, which is text
// in the document (papers3/0853).
func isQEDSymbol(span *paperdoc.Span) bool {
	if span.Type == "text" {
		return span.Text != nil && strings.TrimSpace(*span.Text) == "□"
	}
	if span.Type != "symbol" || span.Name == nil {
		return false
	}
	return *span.Name == "qed" || *span.Name == "qed_open_square"
}

// qedFilledNode reports whether a proof or theorem node recorded a single filled rule as its QED mark.
func qedFilledNode(node *paperdoc.Node) bool {
	if node == nil || node.Semantics == nil || node.Semantics.Extra == nil {
		return false
	}
	filled, _ := node.Semantics.Extra["qed_filled"].(bool)
	return filled
}

// markQEDPair marks a display_math block and its immediately following QED paragraph as a pair,
// keeping both elements as direct siblings with their original ids, attributes and DOM content.
func markQEDPair(displayHTML, qedHTML, kind string) (string, string) {
	return addOpeningAttr(displayHTML, "<div ", `data-qed-line="`+kind+`"`),
		addOpeningAttr(qedHTML, "<p ", `data-qed-mark="`+kind+`"`)
}

func addOpeningAttr(markup, prefix, attr string) string {
	openEnd := strings.IndexByte(markup, '>')
	if !strings.HasPrefix(markup, prefix) || openEnd < 0 {
		return markup
	}
	return markup[:openEnd] + " " + attr + markup[openEnd:]
}
