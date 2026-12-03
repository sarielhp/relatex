package reading

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/fold"
)

// maxShadowExamples bounds the disagreements a shadow report names.
const maxShadowExamples = 5

// Shadow counts what the collector's printed label numbers (extension printed-0.1) say against the
// legacy reading (legacyLabelNumber). Since collector step 3 the printed number is the one used where it is observed,
// so the counts say what the cut-over changed: Agree, nothing; Disagree, a number the printed one overrides; Unread,
// a number the legacy reading gave up on that the printed one now supplies; Unobserved, a number still read by the
// legacy reading. Disagree is also the collector's own check: it was 0 over all stored runs at the cut-over.
type Shadow struct {
	Agree, Disagree, Unread, Unobserved int
	// Examples names the first disagreements: label, source reading, printed text.
	Examples []string
	// Short and Long count the step-7 disagreements whose derived text is a strict prefix of the printed one (the
	// derivation stops early) or extends it (it reads on past the printed text).
	Short, Long int
	// unreadNamed, disagreeNamed, shortNamed and longNamed count the examples of each kind a step-7 shadow names
	// (countFact).
	unreadNamed, disagreeNamed, shortNamed, longNamed int
	// Disagreements are every step-7 disagreement (countFact), for the facts the product reads from the printed value
	// (page and heading numbers): each is a diagnostic, never resolved silently.
	Disagreements []Disagreement
}

// Disagreement is one fact whose printed value and derivation differ: what names it.
type Disagreement struct {
	What, Derived, Printed string
}

// ShadowLabelNumbersTyped compares every label record's printed number with legacyLabelNumber's. It
// reports false when printed-0.1 is not enabled.
func ShadowLabelNumbersTyped(enabled bool, labels []*LabelRecord) (Shadow, bool) {
	var shadow Shadow
	if !enabled {
		return shadow, false
	}
	for _, record := range labels {
		shadow.add(record)
	}
	return shadow, true
}

// add counts one label.
func (s *Shadow) add(label *LabelRecord) {
	if label.Printed == nil || !label.Printed.Observed {
		s.Unobserved++
		return
	}
	text := label.Printed.Text
	switch shadowLabelNumber(label, text) {
	case shadowAgree:
		s.Agree++
	case shadowUnread:
		s.Unread++
	default:
		s.Disagree++
		if len(s.Examples) < maxShadowExamples {
			s.Examples = append(s.Examples, fmt.Sprintf("%s: legacy reading %q, printed %q (used)",
				toS(label.Name), legacyLabelNumber(label), text))
		}
	}
}

// Message is the shadow diagnostic's text.
func (s *Shadow) Message() string {
	message := fmt.Sprintf("printed label numbers against the legacy reading: %d agree, %d override it (disagree), %d legacy (unobserved), "+
		"%d supplied where the legacy reading gave up (unread)", s.Agree, s.Disagree, s.Unobserved, s.Unread)
	if len(s.Examples) > 0 {
		message += " (" + strings.Join(s.Examples, "; ") + ")"
	}
	return message
}

const (
	shadowAgree = iota
	shadowUnread
	shadowDisagree
)

// shadowLabelNumber compares the text the collector saw a label's number print with legacyLabelNumber's
// reading of the recorded number. Spaces and the folds of a printed tag (a math prime, hyphens) are
// not differences. A reading that is the recorded source itself (the source readers gave up on a macro
// or a symbol) is unread, not a disagreement.
func shadowLabelNumber(label *LabelRecord, printed string) int {
	reading := legacyLabelNumber(label)
	if sameNumber(reading, printed) {
		return shadowAgree
	}
	if reading == label.Number && strings.ContainsAny(reading, "\\${}") {
		return shadowUnread
	}
	return shadowDisagree
}

// sameNumber is equality without spaces, after the tag and asterisk folds (\textasteriskcentered reads U+2217,
// the page prints `*`).
func sameNumber(a, b string) bool {
	return squeeze(fold.PlainTag(fold.Asterisk(a))) == squeeze(fold.PlainTag(fold.Asterisk(b)))
}

func squeeze(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
}

// shadowPair counts the diagnostics of two codes of a stream that carries the printed facts (extension
// printed-0.1), each code with its role ({code, role}) into its own Shadow; it reports false when
// printed-0.1 is not enabled.
func shadowPair(enabled bool, diags []*DiagnosticRecord, add func(*Shadow, *DiagnosticRecord, string), first, second [2]string) (Shadow, Shadow, bool) {
	var shadows [2]Shadow
	if !enabled {
		return shadows[0], shadows[1], false
	}
	for _, record := range diags {
		for index, pair := range [2][2]string{first, second} {
			if record.Code == pair[0] {
				add(&shadows[index], record, pair[1])
			}
		}
	}
	return shadows[0], shadows[1], true
}
