package frontpage

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// AbstractBlocks paragraphs make an abstract; AbstractRunBlocks bounds a run of blocks, for the
// displayed formulas that interrupt its paragraphs (a block of their own each).
const (
	AbstractBlocks    = 6
	AbstractRunBlocks = 2*AbstractBlocks + 1
)

var upperStart = rx(`\A\p{Lu}`)

// valuesAt returns the block IDs at indices in order.
func valuesAt(order []string, indices []int) []string {
	result := make([]string, len(indices))
	for position, index := range indices {
		result[position] = order[index]
	}
	return result
}

// AbstractRunsTyped returns candidate abstract block-index runs for order and nodes.
func AbstractRunsTyped(order []string, doc DocumentView) ([][]int, error) {
	types := make([]string, len(order))
	for index, id := range order {
		item, err := lookupNode(doc, id)
		if err != nil {
			return nil, err
		}
		types[index] = item.Type
	}
	runs := [][]int{}
	for size := 1; size <= AbstractRunBlocks; size++ {
		for first := range order {
			if first+size-1 < len(order) {
				run := make([]int, size)
				for offset := range run {
					run[offset] = first + offset
				}
				runs = append(runs, run)
			}
		}
	}
	for first := range order {
		if types[first] == "paragraph" {
			runs = append(runs, interruptedRuns(types, first)...)
		}
	}
	return runs, nil
}

func interruptedRuns(types []string, first int) [][]int {
	runs := [][]int{}
	indices := []int{first}
	index := skipHeadings(types, first+1)
	for index < len(types) && types[index] == "paragraph" && index > indices[len(indices)-1]+1 && len(indices) < AbstractBlocks {
		indices = append(indices, index)
		runs = append(runs, slices.Clone(indices))
		index = skipHeadings(types, index+1)
	}
	return runs
}

func skipHeadings(types []string, index int) int {
	for index < len(types) && types[index] == "heading" {
		index++
	}
	return index
}

func isRunTyped(doc DocumentView, blocks []string) (bool, error) {
	order := doc.BlockOrder
	if len(blocks) == 0 || len(blocks) > AbstractRunBlocks || !slices.Contains(order, blocks[0]) {
		return false, nil
	}
	runs, err := AbstractRunsTyped(order, doc)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(runs, func(indices []int) bool {
		return slices.Equal(valuesAt(order, indices), blocks)
	}), nil
}

// NormalizeAbstract drops a run-in heading and normalizes whitespace and Unicode NFC.
func NormalizeAbstract(text string) string {
	text = withoutAbstractHeading(text)
	return nfc(stripSpace(squeezeSpace(text, " ")))
}

func withoutAbstractHeading(text string) string {
	rest := strings.TrimLeft(text, " \t\n\v\f\r")
	if strings.HasPrefix(rest, "Abstract") {
		after := rest[len("Abstract"):]
		for _, mark := range []string{".", ":", "—", "–"} {
			if strings.HasPrefix(after, mark) {
				if trimmed := strings.TrimLeft(after[len(mark):], " \t\n\v\f\r"); trimmed != "" {
					return trimmed
				}
				return text
			}
		}
	}
	for _, word := range []string{"Abstract", "ABSTRACT"} {
		if !strings.HasPrefix(rest, word) {
			continue
		}
		after := strings.TrimLeft(rest[len(word):], " \t\n\v\f\r")
		if after == "" || upperStart.MatchString(after) {
			return after
		}
	}
	return text
}

// AbstractSummaryTyped returns the normalized abstract text from its typed blocks, a formula as in a title (n^2, 1/2).
func AbstractSummaryTyped(doc DocumentView, blocks []string) (string, error) {
	joined, err := blocksJoinedTyped(doc, blocks, func(mathml string) (string, error) {
		text, err := MathPlainTyped(mathml)
		if err != nil {
			return "", stagefail.Failure{Message: err.Error()}
		}
		return text, nil
	})
	if err != nil {
		return "", err
	}
	if labelledBefore(doc, blocks) {
		return nfc(stripSpace(squeezeSpace(joined, " "))), nil
	}
	return NormalizeAbstract(joined), nil
}

// labelledBefore: the class prints the word Abstract in a block of its own, so that an "Abstract" which opens the text is the author's
// ("Abstract Syntax Trees …").
func labelledBefore(doc DocumentView, blocks []string) bool {
	if len(blocks) == 0 {
		return false
	}
	for at := slices.Index(doc.BlockOrder, blocks[0]) - 1; at >= 0; at-- {
		item, err := lookupNode(doc, doc.BlockOrder[at])
		if err != nil {
			return false
		}
		if !isRuleBlock(item) {
			item.Type = "paragraph" // a heading too
			return isAbstractLabelBlock(item)
		}
	}
	return false
}

// earlierSummary is the abstract as versions before 0.3.129 wrote it, its formulas without the marks of scripts and fractions.
func earlierSummary(doc DocumentView, blocks []string) (string, error) {
	joined, err := blocksJoinedTyped(doc, blocks, func(mathml string) (string, error) {
		text, err := extlinks.MathTextOf(mathml)
		if err != nil {
			return "", stagefail.Failure{Message: err.Error()}
		}
		return text, nil
	})
	if err != nil {
		return "", err
	}
	return NormalizeAbstract(joined), nil
}

// BlocksTextTyped returns the squeezed text of blocks (with MathPlain for formulas).
func BlocksTextTyped(doc DocumentView, blocks []string) (string, error) {
	joined, err := blocksJoinedTyped(doc, blocks, MathPlainTyped, "rule") // a title page may print a rule under the title
	if err != nil {
		return "", err
	}
	return nfc(stripSpace(squeezeSpace(joined, " "))), nil
}

// blocksJoinedTyped is the text of blocks of words, formulas and note marks; a part of any other type is refused, unless it is one of
// wordless, which print no text.
func blocksJoinedTyped(doc DocumentView, blocks []string, mathText func(string) (string, error), wordless ...string) (string, error) {
	parts := make([]string, len(blocks))
	for index, id := range blocks {
		item, err := lookupNode(doc, id)
		if err != nil {
			return "", err
		}
		var builder strings.Builder
		for _, span := range item.Content {
			switch span.Type {
			case "text", "reference":
				builder.WriteString(span.Text)
			case "math":
				formula, err := lookupNode(doc, span.Node)
				if err != nil {
					return "", err
				}
				rendered, err := mathText(formula.MathML)
				if err != nil {
					return "", err
				}
				builder.WriteString(nfkc(rendered))
			case "note_reference":
			default:
				if !slices.Contains(wordless, span.Type) {
					return "", failError("Unsupported rich abstract content")
				}
			}
		}
		parts[index] = builder.String()
	}
	return strings.Join(parts, " "), nil
}

func validateAbstractBlocksTyped(fm Frontmatter, doc DocumentView) error {
	ok, err := isRunTyped(doc, fm.AbstractBlocks)
	if err != nil {
		return err
	}
	if !ok {
		return failError("Invalid structured AMS abstract association")
	}
	summary, err := AbstractSummaryTyped(doc, fm.AbstractBlocks)
	if err != nil {
		return err
	}
	if fm.Abstract == summary {
		return nil
	}
	if summary, err = earlierSummary(doc, fm.AbstractBlocks); err != nil {
		return err
	}
	if fm.Abstract != summary {
		return failError("Structured AMS abstract differs from source or retained summary")
	}
	return nil
}

// isRuleBlock reports whether a block holds only horizontal rules (e.g. cas abstract borders).
func isRuleBlock(item DocNode) bool {
	if len(item.Content) == 0 {
		return false
	}
	for _, span := range item.Content {
		if span.Type != "rule" {
			return false
		}
	}
	return true
}

// isAbstractLabelBlock reports whether a paragraph prints only a bare abstract heading ("Abstract", "ABSTRACT").
func isAbstractLabelBlock(item DocNode) bool {
	if item.Type != "paragraph" {
		return false
	}
	var builder strings.Builder
	for _, span := range item.Content {
		if span.Type != "text" {
			return false
		}
		builder.WriteString(span.Text)
	}
	trimmed := strings.TrimSpace(builder.String())
	return trimmed == "Abstract" || trimmed == "ABSTRACT"
}

// ObservedAbstractTyped returns the document blocks marked as abstract when they form one abstract run.
func ObservedAbstractTyped(doc DocumentView, marked map[string]bool) ([]string, error) {
	blocks := []string{}
	for _, id := range doc.BlockOrder {
		item, err := lookupNode(doc, id)
		if err != nil {
			return nil, err
		}
		if !marked[item.InspectionKey] || isRuleBlock(item) {
			continue
		}
		if len(blocks) == 0 && item.Type == "heading" {
			continue
		}
		blocks = append(blocks, id)
	}
	for len(blocks) > 0 {
		last, err := lookupNode(doc, blocks[len(blocks)-1])
		if err != nil {
			return nil, err
		}
		if last.Type == "paragraph" || last.Type == "display_math" {
			break
		}
		blocks = blocks[:len(blocks)-1]
	}
	if len(blocks) > 1 {
		first, err := lookupNode(doc, blocks[0])
		if err != nil {
			return nil, err
		}
		if isAbstractLabelBlock(first) {
			blocks = blocks[1:]
		}
	}
	ok, err := isRunTyped(doc, blocks)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return blocks, nil
}
