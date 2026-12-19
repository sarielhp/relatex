// Package ieeehead holds the Typst writer's IEEE theorem heads (decision 204): a head the collector saw as body text
// because the class sets the head with the body (\item[] followed by "Theorem 1:"), read from the opening paragraph.
package ieeehead

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// BodyTextHeadMatch reads the head of a theorem whose collector-printed head is empty because its class sets the
// head as body text (IEEEtran's \item[] followed by "Theorem 1:", compsoc's "Theorem 1."): the paragraph opens
// with the theorem's own printed name and its observed number, then ":" or "." (a parenthesised note may sit
// between). An opening that does not spell name and number, or ends no head with the punctuation, is no head.
func BodyTextHeadMatch(ctx *core.Ctx, node *paperdoc.Node, opening string) []int {
	title := text.PtrText(node.Semantics.Title)
	if title == "" {
		return nil
	}
	match := paperdoc.TheoremHeadPattern(title).FindStringSubmatchIndex(opening)
	if match == nil || match[4] < 0 {
		return nil
	}
	if closing := strings.TrimRight(opening[:match[1]], " \t\n\v\f\r"); !strings.HasSuffix(closing, ":") && !strings.HasSuffix(closing, ".") {
		return nil
	}
	if !theoremNumberMatches(ctx, node, opening[match[4]:match[5]]) {
		return nil
	}
	return match
}

// A label supplies the complete printed number. Without one, verify the ordinal against the
// register in document order. For a section-relative head, verify the prefix independently
// against the heading and count uses of the register within that section.
func theoremNumberMatches(ctx *core.Ctx, node *paperdoc.Node, printed string) bool {
	if ctx.Doc.Document == nil {
		return false
	}
	for _, name := range ctx.Labels.Of(node.ID) {
		if number := ctx.LabelNumber(name); number != "" {
			return printed == number
		}
	}
	register, ok := markup.SemanticsCounterRegister(node.Semantics)
	if !ok || ctx.Doc.Document.Root == "" || node.Semantics.Numbered == nil || !*node.Semantics.Numbered {
		return false
	}
	prefix, ordinal, sectioned := strings.Cut(printed, ".")
	if !sectioned {
		return printed == theoremOrdinal(ctx, node, register, false)
	}
	if !ctx.Counters.SectionPrefixMatches(prefix) {
		return false
	}
	return ordinal == theoremOrdinal(ctx, node, register, true)
}

func theoremOrdinal(ctx *core.Ctx, node *paperdoc.Node, register string, sectioned bool) string {
	count, ordinal := 0, ""
	ctx.Walk(ctx.Doc.Document.Root, func(inner *paperdoc.Node) {
		if ordinal != "" {
			return
		}
		if level, heading := ctx.Headings.Level(inner.ID); sectioned && heading && level == 1 {
			count = 0
		}
		own := inner.Semantics
		if own == nil || !own.KindIs("theorem") || own.Numbered == nil || !*own.Numbered || inner.Continues != nil {
			return
		}
		if other, has := markup.SemanticsCounterRegister(own); !has || other != register {
			return
		}
		count++
		if inner.ID == node.ID {
			ordinal = strconv.Itoa(count)
		}
	})
	return ordinal
}
