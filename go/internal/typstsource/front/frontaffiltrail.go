package front

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Trailing affiliation marks (frontaffiltrail.go): a mark the model printed right after an
// affiliation's text, at the end of its line (revtex sets the \email or \thanks mark after the
// last affiliation: "…, Germany∗", papers/0133), either as a formula or as the call of a note.
// The affiliation lines are rebuilt from the front matter, which keeps only the text, so the mark
// printed nowhere, or the note was called after an author's name.

// affiliationLine: one affiliation line: its label before it, its trailing mark and note after it, as the model
// printed them.
func affiliationLine(ctx *core.Ctx, env core.Env, affiliation string, label []markPart) string {
	line := affiliationText(ctx, env, affiliation)
	if len(label) > 0 {
		line = renderMarks(ctx, env, label) + " " + line
	}
	if trailing := trailingAffiliationMarks(ctx)[affiliation]; len(trailing) > 0 {
		line += renderMarks(ctx, env, trailing)
	}
	if note := fm(ctx).trailingNotes[affiliation]; note != nil {
		line += ctx.Renderer().Footnote(ctx, note, env)
	}
	return line
}

// affiliationPlain: the same line as plain text, for measuring a cell.
func affiliationPlain(ctx *core.Ctx, affiliation string, label []markPart) string {
	plain := affiliation
	if len(label) > 0 {
		plain = marksPlain(label) + " " + plain
	}
	return plain + marksPlain(trailingAffiliationMarks(ctx)[affiliation])
}

// trailingAffiliationMarks: for each printed affiliation, the run of math marks the author
// blocks print directly after its text with nothing but blanks after them on that line. Computed
// once per export: affiliationLine asks it for every affiliation line.
func trailingAffiliationMarks(ctx *core.Ctx) map[string][]markPart {
	if fm(ctx).trailingMarks != nil {
		return fm(ctx).trailingMarks
	}
	order, _ := affiliationList(ctx)
	trailing := map[string][]markPart{}
	fm(ctx).trailingNotes = map[string]*paperdoc.Node{}
	for _, id := range fm(ctx).authorBlocks {
		trailingMarksIn(ctx, rowSpans(ctx.Node(id).Content), order, trailing)
	}
	fm(ctx).trailingMarks = trailing
	return trailing
}

// trailingMarksIn: one block's trailing marks. A line's text is read up to a run of math marks;
// the run trails the affiliation that text ends with when only blank text follows it before the
// line break or the block's end (a run followed by text labels what follows instead).
func trailingMarksIn(ctx *core.Ctx, spans []*paperdoc.Span, order []string, trailing map[string][]markPart) {
	var line strings.Builder
	for index := 0; index < len(spans); index++ {
		span := spans[index]
		if span.LineBreak {
			line.Reset()
			continue
		}
		switch span.Type {
		case "text", "symbol":
			line.WriteString(strtext.PtrText(span.Text))
			continue
		case "math":
			index = trailingMarkAt(ctx, spans, index, line.String(), order, trailing) - 1
			line.Reset()
			continue
		case "note_reference":
			trailingNoteAt(ctx, spans, index, line.String(), order)
		}
		line.Reset()
	}
}

// trailingMarkAt: the mark run at index trails the affiliation the line's text ends with when
// only blank text follows it; returns the index after the run (the run's end when it is no mark).
func trailingMarkAt(ctx *core.Ctx, spans []*paperdoc.Span, index int, line string, order []string, trailing map[string][]markPart) int {
	run, next := mathMarkRun(ctx, spans, index)
	if len(run) == 0 || !lineEndsAt(spans, next) {
		return next
	}
	if affiliation := affiliationEnding(markup.ComparableText(line), order, trailing); affiliation != "" {
		trailing[affiliation] = run
	}
	return next
}

// trailingNoteAt: the note call at index trails the affiliation the line's text ends with when
// only blank text follows it.
func trailingNoteAt(ctx *core.Ctx, spans []*paperdoc.Span, index int, line string, order []string) {
	if !lineEndsAt(spans, index+1) {
		return
	}
	if affiliation := affiliationEnding(markup.ComparableText(line), order, fm(ctx).trailingNotes); affiliation != "" {
		fm(ctx).trailingNotes[affiliation] = ctx.Node(markup.ReqStr(spans[index].Target, "target"))
	}
}

// trailsAffiliation: the note's call is printed after an affiliation line (trailingNoteAt).
func trailsAffiliation(ctx *core.Ctx, note *paperdoc.Node) bool {
	trailingAffiliationMarks(ctx)
	for _, trailing := range fm(ctx).trailingNotes {
		if trailing.ID == note.ID {
			return true
		}
	}
	return false
}

// mathMarkRun: the math spans from index on that are each only mark tokens (digits or mark
// symbols), at least one of them a mark symbol (a digit-only formula, "Cambridge $2$", "$100$",
// is no mark), and the index after them (nil when one of them is not a mark).
func mathMarkRun(ctx *core.Ctx, spans []*paperdoc.Span, index int) ([]markPart, int) {
	run := []markPart{}
	symbol := false
	for ; index < len(spans) && spans[index].Type == "math"; index++ {
		text := strtext.Strip(ctx.MathText(spans[index]))
		if isRoleMark(ctx, spans[index]) {
			symbol = true
			run = append(run, markPart{text: text, span: spans[index]})
			continue
		}
		tokens, ok := markTokens(text, false)
		if !ok || len(tokens) == 0 {
			return nil, index + 1
		}
		symbol = symbol || hasMarkSymbol(tokens)
		run = append(run, markPart{text: text, span: spans[index]})
	}
	if !symbol {
		return nil, index
	}
	return run, index
}

// hasMarkSymbol: one of the tokens is a mark symbol (a digit-only run is no mark).
func hasMarkSymbol(tokens []string) bool {
	for _, token := range tokens {
		if strings.ContainsAny(token, markSymbols) {
			return true
		}
	}
	return false
}

// lineEndsAt: only blank text stands from index to the next line break or the end.
func lineEndsAt(spans []*paperdoc.Span, index int) bool {
	for _, span := range spans[index:] {
		if span.LineBreak {
			return true
		}
		if (span.Type != "text" && span.Type != "symbol") || strtext.Strip(strtext.PtrText(span.Text)) != "" {
			return false
		}
	}
	return true
}

// affiliationEnding: the affiliation (not yet given a trailing mark) the line's text ends with.
func affiliationEnding[T any](line string, order []string, trailing map[string]T) string {
	for _, affiliation := range order {
		flat := markup.ComparableText(affiliation)
		if _, has := trailing[affiliation]; flat == "" || has {
			continue
		}
		if strings.HasSuffix(line, flat) {
			return affiliation
		}
	}
	return ""
}
