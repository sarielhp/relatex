package reading

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
)

// CitationShadow counts what the collector's printed citation numbers and bibliography labels (extension
// printed-0.1) say against the source reading (evidence.PrintedCitationLabel): the citation half of collector
// step 3, docs/reviews/collector-2026-11.md. Links are the numbers a citation prints (citation_link), anchors
// the labels a bibliography item prints (bibliography_anchor). Nothing reads the printed field yet.
type CitationShadow struct {
	Links, Anchors Shadow
}

// ShadowCitationsTyped compares every citation_link and bibliography_anchor diagnostic's printed text with the
// reading of its recorded number. It reports false when printed-0.1 is not enabled.
func ShadowCitationsTyped(enabled bool, diags []*DiagnosticRecord) (CitationShadow, bool) {
	first, second, ok := shadowPair(enabled, diags, (*Shadow).addCitation, [2]string{"citation_link", "link"}, [2]string{"bibliography_anchor", "anchor"})
	return CitationShadow{Links: first, Anchors: second}, ok
}

// addCitation counts one citation record; role names it in an example.
func (s *Shadow) addCitation(record *DiagnosticRecord, role string) {
	if record.Printed == nil || !record.Printed.Observed {
		s.Unobserved++
		return
	}
	text := record.Printed.Text
	number := record.Number
	switch shadowCitation(number, text) {
	case shadowAgree:
		s.Agree++
	case shadowUnread:
		s.Unread++
	default:
		s.Disagree++
		if len(s.Examples) < maxShadowExamples {
			s.Examples = append(s.Examples, fmt.Sprintf("%s %v: source reading %q, printed %q", role,
				record.Key, evidence.PrintedCitationLabel(number), text))
		}
	}
}

// shadowCitation compares the text a citation number or bibliography label printed with the reading of the
// recorded number. A class prints a label inside brackets or parentheses or with a period ([1], 1.), which are
// the label's frame and not its text. A number the reading cannot read (a macro is left in it) is unread.
func shadowCitation(number, printed string) int {
	reading := evidence.PrintedCitationLabel(number)
	if sameNumber(reading, printed) || sameNumber(reading, citationFrameless(printed)) {
		return shadowAgree
	}
	if strings.Contains(reading, `\`) {
		return shadowUnread
	}
	return shadowDisagree
}

// citationFrameless removes the frame a class prints around a label: "[1]", "(1)" and "1.".
func citationFrameless(text string) string {
	text = strings.TrimSpace(text)
	for _, frame := range []string{"[]", "()"} {
		if len(text) >= 2 && strings.HasPrefix(text, frame[:1]) && strings.HasSuffix(text, frame[1:]) {
			return strings.TrimSpace(text[1 : len(text)-1])
		}
	}
	return strings.TrimSuffix(text, ".")
}

// Message is the citation shadow's text: links and anchors, each counted apart.
func (s CitationShadow) Message() string {
	return "printed citation numbers against the source reading, links: " + counts(s.Links) +
		"; bibliography labels: " + counts(s.Anchors)
}
