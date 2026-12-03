package reading

import (
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
)

// HeadingShadow counts the printed heading numbers (\@svsec, the number a numbered heading prints; a titlesec label;
// a chapter's or part's number as its class prints it) against the number the reading finds opening the heading's
// first block (headingNumber, the expression a label's heading is tested with; for chapters and parts the chapter
// expression the book split names its files with). Since the heading-number switch the printed number is the one used
// where the probe observed it (the heading semantics' printed_number: the Typst numbering, the Markdown heading, the
// book split's file names, whether a heading prints a number of its own for a label); every disagreement is a
// collector.printed_heading_number diagnostic.
type HeadingShadow struct{ Shadow }

// ShadowHeadingNumbersTyped compares every numbered heading's printed number with headingNumber applied to the leading
// text of the heading's first block, a trailing period aside. A chapter or part (a heading record of type context, counter chapter or
// part) is read with chapter instead, on both sides: a class prints its number after a name ("Chapter 1", KOMA's "Part
// I."), and the number is what is compared. An unnumbered heading is not compared. It reports false for a stream
// without printed-0.1.
func ShadowHeadingNumbersTyped(input *StreamInput, blocks []*Block, chapter func(string) string) (HeadingShadow, bool) {
	if input == nil {
		return HeadingShadow{}, false
	}
	facts, ok := printedFacts(input.Header.Printed01, input.Diagnostics, "heading_number")
	if !ok {
		return HeadingShadow{}, false
	}
	chapters := chapterEntities(input.HeadingContexts)
	first := firstBlocks(blocks)
	var shadow HeadingShadow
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
		leading := ""
		if block := first[entity]; block != nil {
			leading = strings.TrimLeft(leadingText(block), " \t\n\v\f\r")
		}
		if chapters[entity] {
			shadow.countFact("heading "+entity, numberOnly(chapter(leading)), chapterOf(chapter, text))
			continue
		}
		shadow.countFact("heading "+entity, numberOnly(headingNumber.FindString(leading)), numberOnly(text))
	}
	return shadow, true
}

// chapterEntities are the heading contexts of chapters and parts.
func chapterEntities(records []HeadingContextRecord) map[string]bool {
	entities := map[string]bool{}
	for _, record := range records {
		if record.Counter == "chapter" || record.Counter == "part" {
			entities[toS(record.Entity)] = true
		}
	}
	return entities
}

// chapterOf is the printed number chapter reads in text ("Chapter 1" is 1), or all of text when it reads none (a
// number the expression does not know, "Part IV"), a trailing period aside.
func chapterOf(chapter func(string) string, text string) string {
	if number := chapter(text); number != "" {
		return numberOnly(number)
	}
	return numberOnly(text)
}

// numberOnly is a heading number without its spaces and trailing period: a class may print the period inside \@svsec
// (IEEEtran, amsart) or after it (jmlr2e: \@svsec.), and the number is the same.
func numberOnly(text string) string {
	return evidence.HeadingNumberText(text)
}

// Message is the heading number shadow's text.
func (s HeadingShadow) Message() string {
	return "printed heading numbers (used) against the heading number expression (legacy): " + factCounts(s.Shadow)
}
