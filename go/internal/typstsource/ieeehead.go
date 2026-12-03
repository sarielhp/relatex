package typstsource

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// bodyTextHeadMatch reads the head of a theorem whose collector-printed head is empty because its class sets the
// head as body text (IEEEtran's \item[] followed by "Theorem 1:", compsoc's "Theorem 1."): the paragraph opens
// with the theorem's own printed name and its observed number, then ":" or "." (a parenthesised note may sit
// between). An opening that does not spell name and number, or ends no head with the punctuation, is no head.
func (e *exporter) bodyTextHeadMatch(node *paperdoc.Node, text string) []int {
	title := ptrText(node.Semantics.Title)
	if title == "" {
		return nil
	}
	match := paperdoc.TheoremHeadPattern(title).FindStringSubmatchIndex(text)
	if match == nil || match[4] < 0 {
		return nil
	}
	if closing := strings.TrimRight(text[:match[1]], " \t\n\v\f\r"); !strings.HasSuffix(closing, ":") && !strings.HasSuffix(closing, ".") {
		return nil
	}
	if !e.theoremNumberMatches(node, text[match[4]:match[5]]) {
		return nil
	}
	return match
}

// A label supplies the complete printed number. Without one, verify the ordinal against the
// register in document order. For a section-relative head, verify the prefix independently
// against the heading and count uses of the register within that section.
func (e *exporter) theoremNumberMatches(node *paperdoc.Node, printed string) bool {
	if e.document == nil {
		return false
	}
	for _, name := range e.labelsByTarget[node.ID] {
		if number := e.labelNumber(name); number != "" {
			return printed == number
		}
	}
	register, ok := semanticsCounterRegister(node.Semantics)
	if !ok || e.document.Root == "" || node.Semantics.Numbered == nil || !*node.Semantics.Numbered {
		return false
	}
	prefix, ordinal, sectioned := strings.Cut(printed, ".")
	if !sectioned {
		return printed == e.theoremOrdinal(node, register, false)
	}
	if e.topSection == nil || (prefix != ptrText(e.currentSection) && prefix != e.topSection.value.String()) {
		return false
	}
	return ordinal == e.theoremOrdinal(node, register, true)
}

func (e *exporter) theoremOrdinal(node *paperdoc.Node, register string, sectioned bool) string {
	count, ordinal := 0, ""
	e.walk(e.document.Root, func(inner *paperdoc.Node) {
		if ordinal != "" {
			return
		}
		if heading := e.headingInfo[inner.ID]; sectioned && heading != nil && heading.level == 1 {
			count = 0
		}
		own := inner.Semantics
		if own == nil || !own.KindIs("theorem") || own.Numbered == nil || !*own.Numbered || inner.Continues != nil {
			return
		}
		if other, has := semanticsCounterRegister(own); !has || other != register {
			return
		}
		count++
		if inner.ID == node.ID {
			ordinal = strconv.Itoa(count)
		}
	})
	return ordinal
}
