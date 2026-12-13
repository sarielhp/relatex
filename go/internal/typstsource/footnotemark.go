package typstsource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Formula note marks (footnotemark.go): a note whose printed mark LaTeX set as a formula
// (the model's note label with its math node: \fnsymbol's $\ast$, a \thanks mark $^\star$,
// papers3/0559) prints that mark as the formula at the note's entry, and its printed text at
// the call. A Typst footnote numbering prints the note's number as text at both places:
// "*" (U+002A) where LaTeX printed ∗ (U+2217), and the entry's formula nowhere.

// formulaNoteMarkAll: every printed mark the note's labels set as a formula, in print order, its
// text and its formula as Typst source (a note carrying two marks, papers3/0669).
func (e *exporter) formulaNoteMarkAll(note *paperdoc.Node) (marks, formulas []string) {
	for _, label := range note.Labels {
		if label.Math == nil || strip(label.Text) == "" {
			continue
		}
		if node, has := e.nodes[*label.Math]; !has || node == nil || node.Type != "math" {
			continue
		}
		rendered := strip(e.inline([]*paperdoc.Span{{Type: "math", Node: label.Math}}, "", 0))
		if rendered == "" {
			continue
		}
		marks = append(marks, strings.TrimSpace(label.Text))
		formulas = append(formulas, rendered)
	}
	return marks, formulas
}

// formulaEntry: what opens the note's entry: its first formula at the entry's top, the rest inline
// before the note's text. A note without its own numbering (the empty numbering) opens with its
// formula: its own kept numbering (directive.override) prints the note's number, the mark beside
// the formula it set.
func formulaEntry(formulas []string, kept bool) string {
	switch {
	case len(formulas) == 0:
		return ""
	case len(formulas) == 1:
		if kept {
			return ""
		}
		return formulas[0]
	}
	return formulas[0] + " \\ " + strings.Join(formulas[1:], " ")
}

// formulaNumbering: the footnote head for a formula-marked note, and whether it keeps the note's
// number. A printed number deriving from a numeral ("1", "2") prints the note's number, which the
// formula stands beside — the series override when it gave one, else the note's own printed number
// as the constant numbering (a later note of the same numeral series gets neither mode nor
// override). Any other printed number ("*" the model printed) prints no number, so the formula
// alone stands at the call and the entry (never the ASCII "*" for LaTeX's ∗, U+2217).
func formulaNumbering(directive seriesDirective, printed string) (head string, kept bool) {
	if _, ok := parseNumber(printed); ok {
		if directive.override != nil {
			return "#footnote(numbering: _ => " + typstString(*directive.override) + ")", true
		}
		return "#footnote(numbering: _ => " + typstString(printed) + ")", true
	}
	return `#footnote(numbering: _ => "")`, false
}

// footnoteHead: what prints before the footnote (the mark at the call, for a formula mark), the
// footnote's head with its numbering, and what opens its entry (the formula mark). A labelled note
// (\ref prints its number, or a second call refers to it) keeps its numbering: an empty one would
// print nothing there. Its constant override ("*") prints instead the one recorded mark's text
// (∗, U+2217, not the ASCII "*") where the override derives from no numeral: the numbering is a
// constant string, so the recorded text stands in it. A labelled note with several marks keeps the
// override (one constant cannot print them all; plans/bugs.md, papers3/0669).
func (e *exporter) footnoteHead(note *paperdoc.Node, directive seriesDirective, labelled bool) (call, head, entry string) {
	marks, formulas := e.formulaNoteMarkAll(note)
	if len(marks) > 0 && !labelled {
		head, kept := formulaNumbering(directive, notePrinted(note))
		return "#super[" + strings.Join(formulas, ",") + "]", head, formulaEntry(formulas, kept)
	}
	if len(marks) == 1 && directive.override != nil {
		if _, ok := parseNumber(*directive.override); !ok {
			return "", "#footnote(numbering: _ => " + typstString(marks[0]) + ")", ""
		}
	}
	if directive.override != nil {
		return "", "#footnote(numbering: _ => " + typstString(*directive.override) + ")", ""
	}
	return "", "#footnote", ""
}
