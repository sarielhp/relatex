package mathdraft

import (
	"errors"
	"slices"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// Failure is one formula whose request failed, with the error text.
type Failure struct {
	Formula string
	Reason  string
}

// Result is what one drafting run produced.
type Result struct {
	Entries []meaningfile.Entry
	Asked   int
	Skipped int
	Dropped map[string]int
	Failed  []Failure
}

// Drafter asks a model about each formula with candidates.
type Drafter struct {
	// Ask sends one prompt to the model and returns its text and answering model name.
	Ask func(prompt string) (text, model string, err error)
	// Today is the drafting date recorded in entries, YYYY-MM-DD.
	Today string
	// Limit caps how many formulas one run asks; zero means no cap.
	Limit int
}

// Run asks about the document's candidate formulas and validates their answers. existing is the
// sidecar's current entries; a formula whose every candidate already has an entry is skipped.
func (d *Drafter) Run(document map[string]any, existing []meaningfile.Entry) (Result, error) {
	if d.Ask == nil {
		return Result{}, errors.New("mathdraft: no model asker configured")
	}
	result := Result{Dropped: map[string]int{}}
	nodes, _ := document["nodes"].(map[string]any)
	order := orderedNodeIDs(document, nodes)
	existing = carriedEntries(mathexport.FormerFormulas(document), existing)
	seen := map[string]bool{}
	for _, id := range order {
		if d.Limit > 0 && result.Asked >= d.Limit {
			break
		}
		root, node, ok := formulaNode(nodes, id)
		if !ok {
			continue
		}
		hash := mathexport.MeaningHash(root)
		if seen[hash] {
			continue
		}
		seen[hash] = true
		if len(mathexport.MeaningCandidates(root)) == 0 {
			continue
		}
		candidates := openCandidates(root, existing, hash)
		if len(candidates) == 0 {
			result.Skipped++
			continue
		}
		d.askOne(&result, hash, root, node, nodes, order, id, candidates)
	}
	return result, nil
}

// carriedEntries are the entries with those made for a formula's former form on the document's, so that no
// decided part is asked about again.
func carriedEntries(formers map[string]mathexport.FormerFormula, entries []meaningfile.Entry) []meaningfile.Entry {
	carried := slices.Clone(entries)
	for index, draft := range mathexport.CarryMeanings(formers, mathexport.MeaningDrafts(entries)) {
		carried[index].Formula, carried[index].Node = draft.Formula, draft.Node
	}
	return carried
}

// formulaNode parses one math node of the document.
func formulaNode(nodes map[string]any, id string) (*mathexport.Node, map[string]any, bool) {
	node, ok := nodes[id].(map[string]any)
	if !ok || node["type"] != "math" {
		return nil, nil, false
	}
	mathml, _ := node["mathml"].(string)
	if mathml == "" {
		return nil, nil, false
	}
	return mathexport.ParsePaper(mathml), node, true
}

// openCandidates are the candidates to ask about: those without an open draft or a meaning of the
// author's, even when another part of the formula has one. A part whose meanings the author all
// rejected is asked about again, and the question names what was rejected.
func openCandidates(root *mathexport.Node, existing []meaningfile.Entry, hash string) []Candidate {
	covered, rejected := map[string]bool{}, map[string][]string{}
	for _, entry := range existing {
		if entry.Formula == hash {
			covered[entry.Node] = covered[entry.Node] || entry.Status != meaningfile.StatusRejected
			rejected[entry.Node] = append(rejected[entry.Node], entry.Ruled()...)
		}
	}
	open := []Candidate{}
	for _, candidate := range mathexport.MeaningCandidates(root) {
		if !covered[candidate.Path] {
			open = append(open, Candidate{Path: candidate.Path, Kind: candidate.Kind,
				Text: nodeText(mathexport.NodeAt(root, candidate.Path)), Rejected: rejected[candidate.Path]})
		}
	}
	return open
}

// askOne sends one formula's prompt and counts what its answer became.
func (d *Drafter) askOne(result *Result, hash string, root *mathexport.Node, node map[string]any,
	nodes map[string]any, order []string, id string, candidates []Candidate,
) {
	question := buildQuestion(hash, root, node, nodes, order, id, candidates)
	result.Asked++
	text, model, err := d.Ask(Prompt(question))
	if err != nil {
		result.Failed = append(result.Failed, Failure{Formula: hash, Reason: err.Error()})
		return
	}
	answer, err := Parse(text)
	if err != nil {
		result.Dropped["invalid-json"]++
		return
	}
	entries, reasons := Check(answer, question, root, model, d.Today)
	for _, reason := range reasons {
		result.Dropped[reason]++
	}
	result.Entries = append(result.Entries, entries...)
}

// buildQuestion assembles the visible question for one formula occurrence.
func buildQuestion(hash string, root *mathexport.Node, node map[string]any, nodes map[string]any,
	order []string, id string, candidates []Candidate,
) Question {
	tex, _ := verifiedTeX(node)
	return Question{
		Formula: hash, TeX: tex, MathML: root.String(),
		Context: contextFor(nodes, order, id), Candidates: candidates,
	}
}
