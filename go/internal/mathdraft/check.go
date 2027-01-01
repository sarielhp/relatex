package mathdraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// Answer is one model answer parsed from its JSON object: up to maxSuggestions meanings for one part,
// best first.
type Answer struct {
	Node        string       `json:"node"`
	Suggestions []Suggestion `json:"suggestions"`
}

// Suggestion is one meaning the model proposes for the part.
type Suggestion struct {
	Concept    string   `json:"concept"`
	Args       []string `json:"args"`
	Confidence string   `json:"confidence"`
	Evidence   string   `json:"evidence"`
}

// maxSuggestions is how many meanings one answer may give a part.
const maxSuggestions = 3

// Parse reads one strict JSON answer, allowing a leading <think> block and one ```json fence
// to be stripped; unknown fields and extra text around the object are refused.
func Parse(text string) (Answer, error) {
	cleaned, err := stripAnswerWrapper(text)
	if err != nil {
		return Answer{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(cleaned))
	decoder.DisallowUnknownFields()
	var answer Answer
	if err := decoder.Decode(&answer); err != nil {
		return Answer{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Answer{}, errors.New("extra text after the JSON object")
	}
	return answer, nil
}

// stripAnswerWrapper removes a leading <think>...</think> block and a surrounding code fence.
func stripAnswerWrapper(text string) (string, error) {
	cleaned := strings.TrimSpace(text)
	if strings.HasPrefix(cleaned, "<think>") {
		end := strings.Index(cleaned, "</think>")
		if end < 0 {
			return "", errors.New("unclosed <think> block")
		}
		cleaned = strings.TrimSpace(cleaned[end+len("</think>"):])
	}
	if !strings.HasPrefix(cleaned, "```") {
		return cleaned, nil
	}
	line, rest, found := strings.Cut(cleaned, "\n")
	if !found || (line != "```" && line != "```json") {
		return "", errors.New("invalid code fence")
	}
	rest = strings.TrimSpace(rest)
	if !strings.HasSuffix(rest, "```") {
		return "", errors.New("unclosed code fence")
	}
	return strings.TrimSpace(strings.TrimSuffix(rest, "```")), nil
}

// Check validates answer against q and its formula root. It returns the drafted entries, each with the
// model's rank, and a counted reason for every suggestion not kept: no-draft for plain or unknown,
// otherwise a drop. Medium and low suggestions are kept only beside a high one, as the author's
// alternatives.
func Check(answer Answer, q Question, root *mathexport.Node, model, today string) ([]meaningfile.Entry, []string) {
	if reason := answerReason(answer, q); reason != "" {
		return nil, []string{reason}
	}
	entries, reasons, sure := []meaningfile.Entry{}, []string{}, false
	for index, suggestion := range answer.Suggestions {
		if reason := suggestionReason(suggestion, answer.Node, q, root); reason != "" {
			reasons = append(reasons, reason)
			continue
		}
		sure = sure || suggestion.Confidence == "high"
		entries = append(entries, entryFromAnswer(answer.Node, suggestion, index+1, q, model, today))
	}
	if sure {
		return entries, reasons
	}
	for _, entry := range entries {
		reasons = append(reasons, entry.Confidence+"-confidence")
	}
	return nil, reasons
}

// answerReason refuses an answer as a whole: about no candidate, with no or too many suggestions, or
// with one that contradicts another.
func answerReason(answer Answer, q Question) string {
	count := len(answer.Suggestions)
	if count == 0 || count > maxSuggestions {
		return "suggestion-count"
	}
	seen := map[string]bool{}
	for _, suggestion := range answer.Suggestions {
		none := suggestion.Concept == "plain" || suggestion.Concept == "unknown"
		switch {
		case none && count == 1:
			return "no-draft"
		case none:
			return "no-draft-beside-others"
		case seen[suggestion.Concept]:
			return "repeated-concept"
		}
		seen[suggestion.Concept] = true
	}
	if candidateAt(q, answer.Node) == nil {
		return "node-not-candidate"
	}
	return ""
}

// suggestionReason is why one suggestion cannot be drafted, "" when it can.
func suggestionReason(suggestion Suggestion, path string, q Question, root *mathexport.Node) string {
	spec, ok := mathintent.Lookup(mathintent.Concept(suggestion.Concept))
	node := mathexport.NodeAt(root, path)
	switch {
	case !ok:
		return "unknown-concept"
	case slices.Contains(candidateAt(q, path).Rejected, suggestion.Concept):
		return "rejected-concept"
	case !slices.Contains([]string{"high", "medium", "low"}, suggestion.Confidence):
		return "confidence-invalid"
	case node == nil:
		return "node-unresolved"
	case !argsResolve(node, suggestion.Args):
		return "arg-unresolved"
	case !arityFits(spec, len(suggestion.Args)):
		return "arity"
	case !evidenceMatches(suggestion.Evidence, q):
		return "evidence"
	case !appliable(root, q.Formula, path, suggestion.Concept, suggestion.Args):
		return "unappliable"
	}
	return ""
}

// candidateAt is the question's candidate at path, or nil.
func candidateAt(q Question, path string) *Candidate {
	for index := range q.Candidates {
		if q.Candidates[index].Path == path {
			return &q.Candidates[index]
		}
	}
	return nil
}

// argsResolve reports whether every argument path resolves below node.
func argsResolve(node *mathexport.Node, args []string) bool {
	for _, path := range args {
		if path == "" || mathexport.NodeAt(node, path) == nil {
			return false
		}
	}
	return true
}

// arityFits reports whether count is within the concept's argument range.
func arityFits(spec mathintent.Spec, count int) bool {
	if count < spec.Min {
		return false
	}
	return spec.Max < 0 || count <= spec.Max
}

// evidenceMatches reports whether a whitespace-normalized quote of at least 8 non-space runes
// occurs in the TeX or shown context actually sent.
func evidenceMatches(evidence string, q Question) bool {
	quote := squeezeSpace(evidence)
	if utf8.RuneCountInString(strings.ReplaceAll(quote, " ", "")) < 8 {
		return false
	}
	return strings.Contains(squeezeSpace(q.TeX), quote) || strings.Contains(squeezeSpace(q.Context), quote)
}

// squeezeSpace collapses each whitespace run to one space and trims the ends.
func squeezeSpace(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// appliable checks that the concept builds valid intent and that the export gate applies it.
func appliable(root *mathexport.Node, hash, path, concept string, args []string) bool {
	placeholders := make([]string, len(args))
	for index := range placeholders {
		placeholders[index] = fmt.Sprintf("m%d", index+1)
	}
	intent, err := mathintent.Build(mathintent.Concept(concept), placeholders)
	if err != nil || mathintent.Validate(intent) != nil {
		return false
	}
	report := mathexport.ApplyMeaningsHashed(root.Clone(), hash, []mathexport.MeaningDraft{{
		Formula: hash, Concept: mathintent.Concept(concept), Node: path, Args: args,
		Confidence: "high", Status: meaningfile.StatusConfirmed,
	}})
	return report.Applied == 1
}

// entryFromAnswer builds the sidecar entry for a kept suggestion.
func entryFromAnswer(path string, suggestion Suggestion, rank int, q Question, model, today string) meaningfile.Entry {
	return meaningfile.Entry{
		Formula: q.Formula, Node: path, Concept: suggestion.Concept, Args: strings.Join(suggestion.Args, " "),
		Confidence: suggestion.Confidence, Status: meaningfile.StatusDrafted, Evidence: suggestion.Evidence,
		Model: model, Prompt: PromptVersion, Drafted: today, TeX: q.TeX, Rank: strconv.Itoa(rank),
	}
}
