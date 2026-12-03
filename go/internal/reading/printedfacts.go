package reading

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/notes"
)

// Collector step 7 (docs/reviews/collector-2026-11.md, "Step 7 T2 facts as built"): the smaller printed facts. The
// collector writes one printed_fact diagnostic per fact at the end of the stream (extension printed-0.1), {role,
// entity, printed}; each role is compared in shadow with the current derivation. Since the step 7 switches
// ("Step 7 switch: ..." in the review) the product reads page and heading numbers and theorem and caption heads
// from the printed facts where they were observed (evidence.ObservedFacts); the derivations here are the measure.

// maxUnreadExamples bounds the facts a shadow report names that the current derivation reads nothing for.
const maxUnreadExamples = 3

// printedFacts are a stream's printed_fact diagnostics of role, in order; false for a stream without printed-0.1.
func printedFacts(enabled bool, diags []*DiagnosticRecord, role string) ([]*DiagnosticRecord, bool) {
	if !enabled {
		return nil, false
	}
	facts := []*DiagnosticRecord{}
	for _, record := range diags {
		if record.Code == "printed_fact" && record.Role == role {
			facts = append(facts, record)
		}
	}
	return facts, true
}

// firstBlocks are the first reading block of each entity, in reading order, by entity.
func firstBlocks(blocks []*Block) map[string]*Block {
	first := map[string]*Block{}
	for _, block := range blocks {
		key := toS(block.Entity)
		if _, seen := first[key]; !seen {
			first[key] = block
		}
	}
	return first
}

// countFact counts one observed fact: agree when the derivation reads the printed text (spaces and the tag folds
// aside), unread when it reads nothing and the probe saw a text, disagree otherwise. what names it in an example.
func (s *Shadow) countFact(what, derived, printed string) {
	switch {
	case sameNumber(derived, printed):
		s.Agree++
	case derived == "":
		s.Unread++
		if s.unreadNamed < maxUnreadExamples {
			s.unreadNamed++
			s.Examples = append(s.Examples, fmt.Sprintf("unread %s: printed %q", what, printed))
		}
	default:
		s.Disagree++
		s.countDisagreement(what, derived, printed)
	}
}

// countDisagreement sorts a disagreement by kind and names the first of each prefix kind and the first others.
func (s *Shadow) countDisagreement(what, derived, printed string) {
	s.Disagreements = append(s.Disagreements, Disagreement{What: what, Derived: derived, Printed: printed})
	named, limit := &s.disagreeNamed, maxShadowExamples
	switch {
	case strings.HasPrefix(printed, derived):
		s.Short++
		named, limit = &s.shortNamed, 1
	case strings.HasPrefix(derived, printed):
		s.Long++
		named, limit = &s.longNamed, 1
	}
	if *named < limit {
		*named++
		s.Examples = append(s.Examples, fmt.Sprintf("disagree %s: derived %q, printed %q", what, derived, printed))
	}
}

// factCounts is a step-7 shadow's text: the counts, then the named facts.
func factCounts(s Shadow) string {
	return s.named(fmt.Sprintf("%d agree, %d disagree (%d derived short of the printed text, %d past it), %d unread "+
		"(the derivation reads none), %d unobserved", s.Agree, s.Disagree, s.Short, s.Long, s.Unread, s.Unobserved))
}

// CaptionShadow counts the printed caption heads (the name and number a caption prints before its separator,
// \fnum@TYPE) against the head the document builder reads from the caption's first block. Since the caption-head
// switch the printed head is the one used where the probe observed it (the caption semantics' printed_head: the Typst
// figure head, the HTML image label, whether a caption is its float's own); every disagreement is a
// collector.printed_caption_head diagnostic.
type CaptionShadow struct {
	Shadow
	// SubLabels are the unread heads that are a sub-label ("(a)": the expression reads a subcaption as no caption of
	// the float's own, on purpose); NoBlock the unread heads of captions with no block of their own (a caption set in a
	// table cell). Both are counted in Unread and not named.
	SubLabels, NoBlock int
}

// subLabel is a subcaption's printed label: a few characters in parentheses.
var subLabel = regexp.MustCompile(`\A\(\S{1,4}\)\z`)

// ShadowCaptionHeadsTyped compares every numbered caption's printed head with head applied to the leading text of the
// caption's first block. A caption that prints no head (\caption*) is observed as empty. It reports false when
// printed-0.1 is not enabled.
func ShadowCaptionHeadsTyped(enabled bool, diags []*DiagnosticRecord, blocks []*Block, head func(string) string) (CaptionShadow, bool) {
	facts, ok := printedFacts(enabled, diags, "caption_head")
	if !ok {
		return CaptionShadow{}, false
	}
	first := firstBlocks(blocks)
	var shadow CaptionShadow
	for _, fact := range facts {
		if fact.Printed != nil && fact.Printed.Unobserved == "unnumbered" {
			continue
		}
		if fact.Printed == nil || !fact.Printed.Observed {
			shadow.Unobserved++
			continue
		}
		text := fact.Printed.Text
		entity := toS(fact.Entity)
		block := first[entity]
		derived := ""
		if block != nil {
			derived = head(leadingText(block))
		}
		if shadow.unreadKind(derived, text, block == nil) {
			continue
		}
		shadow.countFact("caption "+entity, derived, text)
	}
	return shadow, true
}

// unreadKind counts an unread head of a known kind (a sub-label, a caption without a block) and says so.
func (s *CaptionShadow) unreadKind(derived, printed string, noBlock bool) bool {
	if derived != "" || sameNumber(derived, printed) {
		return false
	}
	switch {
	case subLabel.MatchString(printed):
		s.SubLabels++
	case noBlock:
		s.NoBlock++
	default:
		return false
	}
	s.Unread++
	return true
}

// Message is the caption head shadow's text.
func (s *CaptionShadow) Message() string {
	return fmt.Sprintf("printed caption heads (used) against the caption expression (legacy; unread: %d sub-labels, %d captions without a block "+
		"of their own): ", s.SubLabels, s.NoBlock) + factCounts(s.Shadow)
}

// TheoremShadow counts the printed theorem heads (name, number, note and punctuation, the box the head macro set)
// against the head the Typst writer reads from the theorem's first paragraph. Since the theorem-head switch the
// printed head is the one used where the probe observed it (the theorem semantics' printed_head: the Typst head, the
// HTML group name); every disagreement is a collector.printed_theorem_head diagnostic.
type TheoremShadow struct{ Shadow }

// ShadowTheoremHeadsTyped compares every theorem's printed head with head applied to the leading text of the theorem's
// first block (a block of the theorem's context or of a context inside it) and the theorem's recorded name
// (the title of the theorem record of type context; paperdoc.TheoremHead). It reports false for a stream without printed-0.1.
func ShadowTheoremHeadsTyped(input *StreamInput, blocks []*Block, head func(text, title string) string) (TheoremShadow, bool) {
	if input == nil {
		return TheoremShadow{}, false
	}
	facts, ok := printedFacts(input.Header.Printed01, input.Diagnostics, "theorem_head")
	if !ok {
		return TheoremShadow{}, false
	}
	titles, parents := map[string]string{}, map[string]string{}
	for _, record := range input.Contexts {
		parents[toS(record.Entity)] = toS(record.Parent)
	}
	for _, record := range input.TheoremContexts {
		titles[toS(record.Entity)] = record.Title
	}
	first := firstOwnBlocks(blocks, titles, parents)
	formulas := map[any]string{}
	for _, record := range input.Maths {
		formulas[record.Formula] = record.MathML
	}
	var shadow TheoremShadow
	for _, fact := range facts {
		if fact.Printed == nil || !fact.Printed.Observed {
			shadow.Unobserved++
			continue
		}
		text := fact.Printed.Text
		entity := toS(fact.Entity)
		derived := ""
		if block := first[entity]; block != nil {
			derived = head(theoremHeadText(block, formulas), titles[entity])
		}
		shadow.countFact("theorem "+entity, derived, text)
	}
	return shadow, true
}

// theoremHeadText reads the opening print text across inline math and references.
func theoremHeadText(block *Block, formulas map[any]string) string {
	var text strings.Builder
	for _, span := range block.Content {
		switch span.Type {
		case "text", "reference":
			text.WriteString(span.Text)
		case "math":
			text.WriteString(notes.MathMLText(formulas[span.Formula]))
		default:
			return text.String()
		}
	}
	return text.String()
}

// firstOwnBlocks is the first block of each owner: a block belongs to the nearest of its entity and the entity's
// ancestors that is an owner. The walk is bounded by the number of contexts, so a cycle cannot hold it.
func firstOwnBlocks(blocks []*Block, owners, parents map[string]string) map[string]*Block {
	first := map[string]*Block{}
	for _, block := range blocks {
		entity := toS(block.Entity)
		for depth := 0; entity != "" && entity != "0" && depth <= len(parents); depth++ {
			if _, owner := owners[entity]; owner {
				if _, seen := first[entity]; !seen {
					first[entity] = block
				}
				break
			}
			entity = parents[entity]
		}
	}
	return first
}

// Message is the theorem head shadow's text.
func (s TheoremShadow) Message() string {
	return "printed theorem heads (used) against the theorem head expression (legacy): " + factCounts(s.Shadow)
}
