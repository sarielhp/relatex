package mathexport

import (
	"strings"

	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// ReadMeaningSidecar reads the math-meanings sidecar at path and converts its entries to
// MeaningDraft values. It does not validate concepts; ApplyMeaningsHashed does. A missing file
// yields nil and no error.
func ReadMeaningSidecar(path string) ([]MeaningDraft, error) {
	entries, err := meaningfile.Read(path)
	if err != nil {
		return nil, err
	}
	return MeaningDrafts(entries), nil
}

// MeaningDrafts are the sidecar entries as the export takes them, in order.
func MeaningDrafts(entries []meaningfile.Entry) []MeaningDraft {
	if entries == nil {
		return nil
	}
	drafts := make([]MeaningDraft, 0, len(entries))
	for _, entry := range entries {
		var args []string
		if entry.Args != "" {
			args = strings.Fields(entry.Args)
		}
		drafts = append(drafts, MeaningDraft{
			Formula:    entry.Formula,
			Concept:    mathintent.Concept(entry.Concept),
			Node:       entry.Node,
			Args:       args,
			Confidence: entry.Confidence,
			Evidence:   entry.Evidence,
			Status:     entry.Status,
			Model:      entry.Model,
			Prompt:     entry.Prompt,
			Drafted:    entry.Drafted,
			TeX:        entry.TeX,
		})
	}
	holdOpenChoices(drafts, entries)
	return drafts
}

// Meanings is a document's exported meaning drafts grouped by their formula hash.
type Meanings map[string][]MeaningDraft

// MeaningsOf reads the document's math_meanings extra tolerantly; a missing or malformed entry is
// left out, and a missing key yields nil.
func MeaningsOf(document map[string]any) Meanings {
	raw, ok := document["math_meanings"].([]any)
	if !ok {
		return nil
	}
	var result Meanings
	for _, value := range raw {
		item, isMap := value.(map[string]any)
		if !isMap {
			continue
		}
		draft, valid := meaningDraftFromCarrier(item)
		if !valid {
			continue
		}
		if result == nil {
			result = Meanings{}
		}
		result[draft.Formula] = append(result[draft.Formula], draft)
	}
	return result
}

// meaningDraftFromCarrier decodes one stored math_meanings object.
func meaningDraftFromCarrier(item map[string]any) (MeaningDraft, bool) {
	formula, _ := item["formula"].(string)
	concept, _ := item["concept"].(string)
	node, _ := item["node"].(string)
	status, _ := item["status"].(string)
	confidence, _ := item["confidence"].(string)
	if formula == "" || concept == "" || status == "" {
		return MeaningDraft{}, false
	}
	args, ok := stringList(item["args"])
	if !ok {
		return MeaningDraft{}, false
	}
	return MeaningDraft{Formula: formula, Concept: mathintent.Concept(concept), Node: node, Args: args,
		Confidence: confidence, Status: status}, true
}

// stringList reads a JSON string array; a missing array is empty.
func stringList(value any) ([]string, bool) {
	switch list := value.(type) {
	case nil:
		return nil, true
	case []string:
		return append([]string{}, list...), true
	case []any:
		out := make([]string, 0, len(list))
		for _, entry := range list {
			text, ok := entry.(string)
			if !ok {
				return nil, false
			}
			out = append(out, text)
		}
		return out, true
	default:
		return nil, false
	}
}

// ProjectPageMeanings is ProjectPage with the formula's exported meaning drafts applied and its colours (SetInks) as CSS:
// show writes a colour, "" for one the page does not show.
func ProjectPageMeanings(root *Node, node map[string]any, macros mathintent.Macros, hash string, meanings Meanings, show func(ink string) string) string {
	projected, _ := projectFormulaMeanings(root, AuthorTeX(node), AnnotationTeX(node), macros, nil, meaningPass{hash: hash, drafts: meanings[hash]})
	softFences(projected)
	labelsRight(projected)
	leaveItalicRoom(projected)
	tuckSubscripts(projected)
	markPairs(projected)
	fullTexts(projected)
	markBraces(projected)
	wrapRules(projected)
	display := displayLine(projected)
	lines := linesOf(projected)
	spreadWords(projected, lines)
	openSmashed(projected)
	fitBlanks(projected)
	growBoxes(projected)
	roomForRows(projected)
	delimiterScripts(projected)
	for _, line := range lines {
		if line.box == display {
			line.atPage()
		}
		line.flow()
	}
	showInks(projected, show)
	breakLines(projected)
	roomBetweenWords(projected)
	heardOnPage(projected)
	return projected.String()
}

// ProjectFormulaMeanings is ProjectFormula with the formula's exported meaning drafts applied.
func ProjectFormulaMeanings(root *Node, node map[string]any, macros mathintent.Macros, hash string, meanings Meanings, speech ...mathintent.Speech) string {
	projected, _ := projectFormulaMeanings(root, AuthorTeX(node), AnnotationTeX(node), macros, speech, meaningPass{hash: hash, drafts: meanings[hash]})
	return projected.String()
}

// holdOpenChoices marks the drafts that leave the author a choice (decision 207, amendment 2026-12-21).
// Of several suggestions for one part only the first can be exported before review, and only when no
// other is as sure. A meaning the author wrote and replaced is a choice of theirs, never exported as the
// model's. Once the author gave the part a meaning, no draft for it is exported.
func holdOpenChoices(drafts []MeaningDraft, entries []meaningfile.Entry) {
	parts := map[string][]int{}
	for index, entry := range entries {
		part := entry.Formula + "/" + entry.Node
		parts[part] = append(parts[part], index)
	}
	for _, part := range parts {
		sure, settled := 0, false
		for _, index := range part {
			settled = settled || entries[index].Settled()
			if entries[index].Status == MeaningDrafted && entries[index].Confidence == "high" || entries[index].AuthorsDraft() {
				sure++
			}
		}
		for _, index := range part {
			drafts[index].Superseded = settled && entries[index].Status == MeaningDrafted
			drafts[index].Open = sure > 1 || entries[index].Rank > "1" || entries[index].AuthorsDraft()
		}
	}
}
