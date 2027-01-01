package mathdraft

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// reviewFormula is one distinct formula of the document, with the ids of its occurrences.
type reviewFormula struct {
	root     *mathexport.Node
	position int
	ids      []string
	// former places the parts of a formula an entry names in its former form.
	former *mathexport.FormerFormula
	kinds  map[string]string
}

// Formulas are a document's distinct formulas by hash, for reviewing meanings against them.
type Formulas struct {
	byHash map[string]*reviewFormula
	nodes  map[string]any
	order  []string
}

// ReadFormulas collects the document's formulas in reading order.
func ReadFormulas(document map[string]any) *Formulas {
	nodes, _ := document["nodes"].(map[string]any)
	result := &Formulas{byHash: map[string]*reviewFormula{}, nodes: nodes, order: orderedNodeIDs(document, nodes)}
	for position, id := range result.order {
		root, _, ok := formulaNode(nodes, id)
		if !ok {
			continue
		}
		result.addFormer(document, position, id)
		hash := mathexport.MeaningHash(root)
		if known := result.byHash[hash]; known != nil {
			known.ids = append(known.ids, id)
			continue
		}
		result.byHash[hash] = newReviewFormula(root, position, id)
	}
	return result
}

func newReviewFormula(root *mathexport.Node, position int, id string) *reviewFormula {
	kinds := map[string]string{}
	for _, candidate := range mathexport.MeaningCandidates(root) {
		kinds[candidate.Path] = candidate.Kind
	}
	return &reviewFormula{root: root, position: position, ids: []string{id}, kinds: kinds}
}

// addFormer lists a formula also in the form an entry of an earlier export names it by.
func (f *Formulas) addFormer(document map[string]any, position int, id string) {
	former, hash, ok := mathexport.FormerOf(document, id)
	if !ok {
		return
	}
	if known := f.byHash[hash]; known != nil {
		known.ids = append(known.ids, id)
		return
	}
	f.byHash[hash] = newReviewFormula(former.Was, position, id)
	f.byHash[hash].former = &former
}

// formula is the document's formula an entry is for; nil when it has none, or only a former form of one whose
// part cannot be found in it.
func (f *Formulas) formula(entry meaningfile.Entry) *reviewFormula {
	formula := f.byHash[entry.Formula]
	if formula == nil || formula.former == nil {
		return formula
	}
	if _, ok := formula.former.Place(entry.Node); !ok {
		return nil
	}
	return formula
}

// Review lists the parts the entries are for in review order: the open ones first, those the export
// holds back ahead of the rest, then by candidate pattern and reading order; then the parts that cannot
// be decided, and the decided ones last. A part's suggestions are in the model's order.
func (f *Formulas) Review(entries []meaningfile.Entry) []meaningfile.ReviewPart {
	groups := map[string][]int{}
	names := []string{}
	for index, entry := range entries {
		name := entry.Formula + "/" + entry.Node
		if groups[name] == nil {
			names = append(names, name)
		}
		groups[name] = append(groups[name], index)
	}
	drafts := mathexport.MeaningDrafts(entries)
	parts := make([]meaningfile.ReviewPart, len(names))
	for index, name := range names {
		part := f.reviewPart(entries[groups[name][0]])
		for _, position := range groups[name] {
			suggestion := f.suggestion(entries[position], drafts[position])
			suggestion.Shown = entries[position].Shown(entries)
			part.Suggestions = append(part.Suggestions, suggestion)
		}
		slices.SortStableFunc(part.Suggestions, func(a, b meaningfile.ReviewSuggestion) int { return cmp.Compare(a.Entry.Rank, b.Entry.Rank) })
		f.settle(&part)
		parts[index] = part
	}
	slices.SortStableFunc(parts, func(a, b meaningfile.ReviewPart) int {
		return cmp.Or(
			cmp.Compare(stateRank(a), stateRank(b)),
			cmp.Compare(kindRank(a.Kind), kindRank(b.Kind)),
			cmp.Compare(f.position(a), f.position(b)))
	})
	return parts
}

// stateRank orders the review's groups.
func stateRank(part meaningfile.ReviewPart) int {
	switch {
	case part.State == meaningfile.ReviewDraft && !part.Exported:
		return 0
	case part.State == meaningfile.ReviewDraft:
		return 1
	case part.State == meaningfile.ReviewStale:
		return 2
	}
	return 3
}

// kindOrder ranks the candidate patterns by how much a wrong meaning changes the formula: a mark or
// script read as a power or not comes before a bar, a bar before an operator that keeps its operands.
var kindOrder = []string{"postfix-mark", "script", "bar", "turnstile", "blackboard-operator", "scripted-operator"}

// kindRank is a pattern's place in kindOrder; an unknown one is last.
func kindRank(kind string) int {
	if index := slices.Index(kindOrder, kind); index >= 0 {
		return index
	}
	return len(kindOrder)
}

// position is where a part's formula first occurs in the document.
func (f *Formulas) position(part meaningfile.ReviewPart) int {
	if formula := f.byHash[part.Suggestions[0].Entry.Formula]; formula != nil {
		return formula.position
	}
	return 0
}

// node is the part an entry is for, and its formula; nil when the document has no such part.
func (f *Formulas) node(entry meaningfile.Entry) (*reviewFormula, *mathexport.Node) {
	formula := f.formula(entry)
	if formula == nil {
		return nil, nil
	}
	return formula, mathexport.NodeAt(formula.root, entry.Node)
}

// reviewPart describes the part an entry is for, without its suggestions.
func (f *Formulas) reviewPart(entry meaningfile.Entry) meaningfile.ReviewPart {
	part := meaningfile.ReviewPart{State: meaningfile.ReviewStale, FormulaText: entry.TeX, PartText: entry.TeX,
		Label: "the last conversion has no such formula"}
	formula, node := f.node(entry)
	if formula == nil {
		return part
	}
	part.Uses, part.Anchor, part.Kind = len(formula.ids), formula.ids[0], formula.kinds[entry.Node]
	part.FormulaText = mathexport.AltText(formula.root)
	part.Formula = mathexport.Project(formula.root)
	if node == nil {
		part.PartText = part.FormulaText
		part.Label = "the formula has no such part"
		return part
	}
	part.PartText, part.Spoken = mathexport.AltText(node), mathexport.Spoken(node)
	part.Formula, part.Part = markedFormula(formula.root, entry.Node), partMathML(node)
	part.Place = placeAmongEqual(formula.root, node)
	return part
}

// settle gives a part its state from its suggestions, and the corrections it offers.
func (f *Formulas) settle(part *meaningfile.ReviewPart) {
	if part.Part == "" {
		return
	}
	part.Choices = f.choices(*part)
	rejected, open, settled := 0, false, false
	for _, suggestion := range part.Suggestions {
		entry := suggestion.Entry
		if entry.Settled() && suggestion.Fits {
			part.State, part.Label = meaningfile.ReviewDone, "decided by you"
			return
		}
		if entry.Status == meaningfile.StatusRejected {
			rejected++
			continue
		}
		settled = settled || entry.Settled()
		open = open || suggestion.Fits
		part.Exported = part.Exported || suggestion.Fits && suggestion.Label == labelExported
	}
	switch {
	case rejected == len(part.Suggestions):
		part.State, part.Label = meaningfile.ReviewDone, "every suggestion rejected by you"
	case settled:
		part.Label = "the meaning you gave does not fit this part. Choose another meaning or none"
	case !open:
		part.Label = "no suggestion fits this part. Choose another meaning or none"
	case part.Exported:
		part.State, part.Label = meaningfile.ReviewDraft, "a draft is in the export, not reviewed"
	default:
		part.State, part.Label = meaningfile.ReviewDraft, "held back until you decide"
	}
}

// labelExported is the label of a draft the export uses.
const labelExported = "in the export, not reviewed"

// suggestion describes one entry against its part.
func (f *Formulas) suggestion(entry meaningfile.Entry, draft mathexport.MeaningDraft) meaningfile.ReviewSuggestion {
	result := meaningfile.ReviewSuggestion{Entry: entry, Meaning: f.Meaning(entry)}
	formula, node := f.node(entry)
	if node != nil {
		result.Before, result.After = f.evidenceSentence(formula, entry.Evidence)
		result.Fits = appliable(formula.root, entry.Formula, entry.Node, entry.Concept, strings.Fields(entry.Args))
	}
	fate := mathexport.MeaningFate(draft)
	switch {
	case entry.Decided():
		result.Label = entry.Status + " by you"
	case entry.AuthorsDraft() && !draft.Superseded:
		result.Label = "your earlier meaning, not in the export until you confirm it"
	case entry.AuthorsDraft():
		result.Label = "your earlier meaning, not used: you gave the part another one"
	case draft.Superseded:
		result.Label = "not used: you gave the part another meaning"
	case !result.Fits:
		result.Label = "does not fit this part"
	case fate == mathexport.MeaningApplied:
		result.Label = labelExported
	case fate == mathexport.MeaningHeld:
		result.Label = "held back until you confirm it"
	default:
		result.Label = "not in the export"
	}
	return result
}

// Meaning says in plain words what an entry means, or only its concept when the document has no such part.
func (f *Formulas) Meaning(entry meaningfile.Entry) string {
	_, node := f.node(entry)
	if node == nil {
		return entry.Concept
	}
	return meaningText(node, entry.Concept, strings.Fields(entry.Args))
}

// evidenceSentence is the text before and after the quote in the sentence it was taken from, looked for
// at each occurrence of the formula.
func (f *Formulas) evidenceSentence(formula *reviewFormula, quote string) (string, string) {
	quote = squeezeSpace(quote)
	if quote == "" {
		return "", ""
	}
	for _, id := range formula.ids {
		before, after, found := strings.Cut(squeezeSpace(contextFor(f.nodes, f.order, id)), quote)
		if found {
			return sentenceEnd(before), sentenceStart(after)
		}
	}
	return "", ""
}

// sentenceEnds are the marks a sentence ends with, before a space.
var sentenceEnds = []string{". ", "? ", "! "}

// sentenceEnd is the last, unfinished sentence of text.
func sentenceEnd(text string) string {
	start := 0
	for _, end := range sentenceEnds {
		if index := strings.LastIndex(text, end); index >= 0 {
			start = max(start, index+len(end))
		}
	}
	return unmarked(text[start:])
}

// sentenceStart is text up to the end of its first sentence.
func sentenceStart(text string) string {
	stop := len(text)
	for _, end := range sentenceEnds {
		if index := strings.Index(text, end); index >= 0 {
			stop = min(stop, index+1)
		}
	}
	return unmarked(text[:stop])
}

// unmarked takes away the marks the drafter's context puts around the formula.
func unmarked(text string) string {
	return strings.NewReplacer("[[ ", "", " ]]", "", "[[", "", "]]", "").Replace(text)
}

// placeAmongEqual tells which of the formula's equal parts node is, "" when it is the only one.
func placeAmongEqual(root, node *mathexport.Node) string {
	text, place, count := node.String(), 0, 0
	for _, other := range root.Descendants() {
		if other.Name != node.Name || other.String() != text {
			continue
		}
		count++
		if other == node {
			place = count
		}
	}
	if count < 2 || place == 0 {
		return ""
	}
	return fmt.Sprintf("occurrence %d of %d in its formula", place, count)
}

// markedFormula is the formula's MathML with the node at path marked. The path holds only before the
// projection, so the mark goes on first.
func markedFormula(root *mathexport.Node, path string) string {
	marked := root.Clone()
	mathexport.NodeAt(marked, path).SetAttribute("class", meaningfile.CoveredClass)
	return mathexport.Project(marked)
}

// partMathML is node alone as a formula.
func partMathML(node *mathexport.Node) string {
	if node.Name == "math" {
		return mathexport.Project(node)
	}
	return `<math xmlns="http://www.w3.org/1998/Math/MathML">` + mathexport.Project(node) + "</math>"
}

// meaningText says in plain words what node means under concept. It also names a subscript the reading
// would leave out: the intent names whole nodes, and in X_i^T no node holds X_i alone.
func meaningText(node *mathexport.Node, concept string, args []string) string {
	texts := make([]string, len(args))
	for index, path := range args {
		texts[index] = mathexport.AltText(mathexport.NodeAt(node, path))
	}
	text := mathintent.Describe(mathintent.Concept(concept), mathexport.AltText(node), texts)
	elements := node.Elements()
	if node.Name == "msubsup" && len(elements) == 3 && slices.Contains(args, "0") && !slices.Contains(args, "1") && concept != string(mathintent.NamedSpace) {
		text += " (the subscript " + mathexport.AltText(elements[1]) + " is not read)"
	}
	return text
}
