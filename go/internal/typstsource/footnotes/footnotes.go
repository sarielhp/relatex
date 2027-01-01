// Package footnotes holds the Typst writer's footnote marks (decision 204): what prints at a note's call, its footnote
// head with the numbering, and what opens its entry.
//
// Formula note marks: a note whose printed mark LaTeX set as a formula (the model's note label with its math node:
// \fnsymbol's $\ast$, a \thanks mark $^\star$, papers3/0559) prints that mark as the formula at the note's call and at
// the note's entry. The footnote numbering is empty so Typst prints no text mark beside the formula (a numeral mark,
// amsart's \thanks "1", would otherwise print twice as text and formula); the footnote counter still steps, so later
// notes keep LaTeX's numbering.
package footnotes

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// formulaMarks: every printed mark the note's labels set as a formula, in print order, its text and its formula as
// Typst source (a note carrying two marks, papers3/0669), raised: Typst's super raises text only, and revtex records
// the bare ∗ of its author notes.
func formulaMarks(ctx *core.Ctx, env core.Env, note *paperdoc.Node) (marks, formulas []string) {
	for _, label := range note.Labels {
		if label.Math == nil || text.Strip(label.Text) == "" {
			continue
		}
		if node, has := ctx.Doc.Nodes[*label.Math]; !has || node == nil || node.Type != "math" {
			continue
		}
		rendered := text.Strip(ctx.Inline([]*paperdoc.Span{{Type: "math", Node: label.Math}}, "", 0, env))
		if rendered == "" {
			continue
		}
		marks = append(marks, strings.TrimSpace(label.Text))
		formulas = append(formulas, markup.ScriptFormula(rendered))
	}
	return marks, formulas
}

// formulaEntry: what opens the note's entry: its first formula at the entry's top, the rest inline before the note's
// text. A note carrying several marks prints them all in order (papers3/0669).
func formulaEntry(formulas []string) string {
	switch len(formulas) {
	case 0:
		return ""
	case 1:
		return formulas[0]
	}
	return formulas[0] + " \\ " + strings.Join(formulas[1:], " ")
}

// formulaCall: the mark printed at the note's call, its formulas in order.
func formulaCall(formulas []string) string {
	if len(formulas) == 0 {
		return ""
	}
	return markup.Raised("#super[", formulas)
}

// Call is the mark printed at a note's call outside its entry: the formula mark(s) for a formula-marked note,
// empty when the note has no formula mark (the footnote numbering prints it).
func Call(ctx *core.Ctx, env core.Env, note *paperdoc.Node) string {
	_, formulas := formulaMarks(ctx, env, note)
	return formulaCall(formulas)
}

// Head is what prints before the footnote (the mark at the call, for a formula mark), the footnote's head with its
// numbering, and what opens its entry (the formula mark), and whether the note has a formula mark. A formula-marked
// note prints its formulas at the call and at the entry's start with an empty numbering (never text beside the
// formula); its label is anchored by the caller, since an empty numbering prints no reference number. A note without a
// formula mark keeps its planned numbering: its own (ownNumbering), else Typst's.
func Head(ctx *core.Ctx, env core.Env, note *paperdoc.Node, directive numbering.SeriesDirective) (call, head, entry string, formulaMarked bool) {
	marks, formulas := formulaMarks(ctx, env, note)
	if len(marks) > 0 {
		return formulaCall(formulas), `#footnote(numbering: _ => "")`,
			formulaEntry(formulas), true
	}
	if own := ownNumbering(directive); own != "" {
		return "", "#footnote(" + own + ")", "", false
	}
	return "", "#footnote", "", false
}

// ownNumbering is the numbering a note names itself: the mark it printed, or the pattern of its series when that is no
// number; "" for a note that Typst numbers.
func ownNumbering(directive numbering.SeriesDirective) string {
	switch {
	case directive.Override != nil:
		return "numbering: _ => " + text.TypstString(*directive.Override)
	case directive.Mode != nil:
		return "numbering: " + text.TypstString(directive.Mode.Pattern)
	}
	return ""
}

// Uncalled is how a note opens whose call the page does not print: nothing prints where the writer sets it, and its printed mark opens its
// entry (entry, the formula mark's, when the note has one).
func Uncalled(note *paperdoc.Node, entry string) (call, head, opening string) {
	if mark := core.PrintedMark(note); entry == "" && mark != "" {
		entry = "#super[" + text.Escape(mark) + "] "
	}
	return "", `#footnote(numbering: _ => "")`, entry
}

// Again is a later call of a note with the label. The reference takes the note's own mark: Typst numbers a reference
// by the reference's numbering, not the note's ("1" beside a note marked ∗).
func Again(ctx *core.Ctx, note *paperdoc.Node, label string) string {
	directive, _ := ctx.NoteNumbers.Directive(note.ID)
	if update := directive.Update; update != nil && update.Valid && update.Number.Sign() < 0 {
		directive.Override = new(core.PrintedMark(note)) // a note 0 names its number itself
	}
	if own := ownNumbering(directive); own != "" {
		return "#footnote(" + own + ", <" + label + ">)"
	}
	return "#footnote(<" + label + ">)"
}
