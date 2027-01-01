package mathdraft

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

const transposeMathML = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>Y</mi><mi>T</mi></msup></math>`

// transposeQuestion builds the question and root for the standard transpose formula.
func transposeQuestion() (Question, *mathexport.Node) {
	root := mathexport.ParsePaper(transposeMathML)
	hash := mathexport.MeaningHash(root)
	q := Question{
		Formula: hash, TeX: "Y^T", MathML: root.String(),
		Context:    "The matrix [[ $Y^T$ ]] is symmetric.",
		Candidates: []Candidate{{Path: "0", Kind: "postfix-mark", Text: "YT"}},
	}
	return q, root
}

// answer builds one JSON answer string with the given concept and args.
func answerJSON(concept string, args ...string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = `"` + arg + `"`
	}
	return `{"node":"0","suggestions":[{"concept":"` + concept + `","args":[` + strings.Join(quoted, ",") +
		`],"confidence":"high","evidence":"The matrix"}]}`
}

// TestPromptListsDataVocabularyAndContext checks the fixed prompt content.
func TestPromptListsDataVocabularyAndContext(t *testing.T) {
	q, _ := transposeQuestion()
	prompt := Prompt(q)
	for _, spec := range append(mathintent.Vocabulary(), mathintent.Extended()...) {
		if !strings.Contains(prompt, "\n"+string(spec.Name)+"  ") {
			t.Errorf("prompt lacks vocabulary concept %s", spec.Name)
		}
	}
	for _, want := range []string{"0  postfix-mark  YT", "[[ $Y^T$ ]]", "\nplain  ", "\nunknown  ", "2+", "0-1"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	q.TeX = ""
	q.MathML = transposeMathML
	if text := Prompt(q); !strings.Contains(text, "TeX unavailable") || !strings.Contains(text, transposeMathML) {
		t.Errorf("unavailable TeX prompt: %s", text)
	}
}

// TestContextReaderMarksFormulaAndFallsBackToPrecedingParagraph checks the paragraph reader.
func TestContextReaderMarksFormulaAndFallsBackToPrecedingParagraph(t *testing.T) {
	nodes := map[string]any{
		"p1": map[string]any{"type": "paragraph", "content": []any{
			map[string]any{"type": "text", "text": "By "},
			map[string]any{"type": "math", "node": "m1"},
			map[string]any{"type": "text", "text": " and "},
			map[string]any{"type": "math", "node": "m2"},
			map[string]any{"type": "text", "text": "."},
		}},
		"m1": map[string]any{"type": "math", "tex": map[string]any{"status": "verified", "text": `\|x\|`}},
		"m2": map[string]any{"type": "math", "tex": map[string]any{"status": "unavailable"}},
		"p2": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Before display."}}},
		"d1": map[string]any{"type": "math", "tex": map[string]any{"status": "verified", "text": "x=1"}},
	}
	order := []string{"p1", "m1", "m2", "p2", "d1"}
	context := contextFor(nodes, order, "m1")
	for _, want := range []string{"[[ $\\|x\\|$ ]]", "[formula]", " and "} {
		if !strings.Contains(context, want) {
			t.Errorf("context %q lacks %q", context, want)
		}
	}
	if got := contextFor(nodes, order, "d1"); got != "Before display." {
		t.Errorf("display math context = %q", got)
	}
	long := strings.Repeat("a", 3000)
	if got := clipAround(long + "[[mark]]" + long); len([]rune(got)) != contextLimit || !strings.Contains(got, "[[mark]]") {
		t.Errorf("clip length %d, marks %v", len([]rune(got)), strings.Contains(got, "[[mark]]"))
	}
}

// TestParseStrictJSON checks fences, think blocks and refusal of extra text or fields.
func TestParseStrictJSON(t *testing.T) {
	valid := answerJSON("norm", "0")
	if _, err := Parse("```json\n" + valid + "\n```"); err != nil {
		t.Errorf("fenced json refused: %v", err)
	}
	if _, err := Parse("<think>working</think>\n" + valid); err != nil {
		t.Errorf("think block refused: %v", err)
	}
	for _, bad := range []string{"Here: " + valid, valid + " thanks", `{"node":"0","extra":1}`,
		`{"node":"0","concept":"norm","args":["0"],"confidence":"high","evidence":"The matrix"}`, "[" + valid + "]", "```json\n" + valid} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// checkOne checks an answer with one suggestion: its entry, or the reason it was not kept.
func checkOne(answer Answer, q Question, root *mathexport.Node) (meaningfile.Entry, string) {
	entries, reasons := Check(answer, q, root, "model-x", "2026-12-21")
	if len(entries) == 1 {
		return entries[0], strings.Join(reasons, " ")
	}
	return meaningfile.Entry{}, strings.Join(reasons, " ")
}

// TestCheckSeveralSuggestions checks the ranks of a part's suggestions and the rules on the whole answer.
func TestCheckSeveralSuggestions(t *testing.T) {
	q, root := transposeQuestion()
	q.Candidates[0].Rejected = []string{"power"}
	of := func(concept, confidence string, args ...string) Suggestion {
		return Suggestion{Concept: concept, Args: args, Confidence: confidence, Evidence: "The matrix"}
	}
	first, second := of("transpose", "high", "0"), of("adjoint", "medium", "0")
	unquoted := first
	unquoted.Evidence = "never shown"
	for _, tc := range []struct {
		name        string
		suggestions []Suggestion
		want        []string // concept rank confidence
		reasons     []string
	}{
		{"best first", []Suggestion{first, second, of("closure", "low", "0")}, []string{"transpose 1 high", "adjoint 2 medium", "closure 3 low"}, nil},
		{"a dropped first leaves the rank empty", []Suggestion{unquoted, of("adjoint", "high", "0")}, []string{"adjoint 2 high"}, []string{"evidence"}},
		{"a rejected one is dropped", []Suggestion{first, of("power", "high", "0", "1")}, []string{"transpose 1 high"}, []string{"rejected-concept"}},
		{"nothing sure", []Suggestion{second, of("closure", "low", "0")}, nil, []string{"medium-confidence", "low-confidence"}},
		{"none", nil, nil, []string{"suggestion-count"}},
		{"too many", []Suggestion{first, second, of("closure", "low", "0"), of("norm", "low", "0")}, nil, []string{"suggestion-count"}},
		{"twice the same", []Suggestion{first, first}, nil, []string{"repeated-concept"}},
		{"plain beside another", []Suggestion{first, of("plain", "low")}, nil, []string{"no-draft-beside-others"}},
	} {
		entries, reasons := Check(Answer{Node: "0", Suggestions: tc.suggestions}, q, root, "model-x", "2026-12-21")
		var got []string
		for _, entry := range entries {
			got = append(got, entry.Concept+" "+entry.Rank+" "+entry.Confidence)
		}
		if !slices.Equal(got, tc.want) || !slices.Equal(reasons, tc.reasons) {
			t.Errorf("%s: %v %v, want %v %v", tc.name, got, reasons, tc.want, tc.reasons)
		}
	}
}

// TestCheckTable runs every validation rule on one answer.
func TestCheckTable(t *testing.T) {
	q, root := transposeQuestion()
	cases := []struct {
		name    string
		answer  Answer
		reason  string
		wantArg string
	}{
		{"good high", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "high", Evidence: "The matrix"}}}, "", "0"},
		{"extended high", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "hermitian-transpose", Args: []string{"0"}, Confidence: "high", Evidence: "The matrix"}}}, "", "0"},
		{"medium", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "medium", Evidence: "The matrix"}}}, "medium-confidence", ""},
		{"low", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "low", Evidence: "The matrix"}}}, "low-confidence", ""},
		{"invalid confidence", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "sure", Evidence: "The matrix"}}}, "confidence-invalid", ""},
		{"unknown concept", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "bogus", Args: []string{"0"}, Confidence: "high", Evidence: "The matrix"}}}, "unknown-concept", ""},
		{"wrong arity", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: nil, Confidence: "high", Evidence: "The matrix"}}}, "arity", ""},
		{"node not candidate", Answer{Node: "0.0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "high", Evidence: "The matrix"}}}, "node-not-candidate", ""},
		{"arg not resolving", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"9"}, Confidence: "high", Evidence: "The matrix"}}}, "arg-unresolved", ""},
		{"evidence absent", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "high", Evidence: "never shown"}}}, "evidence", ""},
		{"evidence short", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "high", Evidence: "a"}}}, "evidence", ""},
		{"evidence punctuation", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "transpose", Args: []string{"0"}, Confidence: "high", Evidence: "$"}}}, "evidence", ""},
		{"plain", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "plain", Confidence: "high", Evidence: "The matrix"}}}, "no-draft", ""},
		{"unknown", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "unknown", Confidence: "high", Evidence: "The matrix"}}}, "no-draft", ""},
	}
	for _, tc := range cases {
		entry, reason := checkOne(tc.answer, q, root)
		if reason != tc.reason {
			t.Errorf("%s: reason %q, want %q", tc.name, reason, tc.reason)
			continue
		}
		if tc.reason != "" {
			continue
		}
		if entry.Formula != q.Formula || entry.Node != "0" || entry.Args != tc.wantArg || entry.Confidence != "high" ||
			entry.Status != meaningfile.StatusDrafted || entry.Model != "model-x" || entry.Prompt != PromptVersion ||
			entry.Drafted != "2026-12-21" || entry.TeX != "Y^T" || entry.Evidence != "The matrix" {
			t.Errorf("%s: entry %+v", tc.name, entry)
		}
	}
}

// TestCheckExtendedPassesExportGate checks that an Extended concept with resolvable arguments
// passes the export gate, while an unresolvable target or wrong arity is dropped.
func TestCheckExtendedPassesExportGate(t *testing.T) {
	q, root := transposeQuestion()
	answer := Answer{Node: "0", Suggestions: []Suggestion{{Concept: "closure", Args: []string{"0"}, Confidence: "high", Evidence: "The matrix"}}}
	entry, reason := checkOne(answer, q, root)
	if reason != "" || entry.Concept != "closure" || entry.Args != "0" {
		t.Fatalf("extended draft: reason %q entry %+v", reason, entry)
	}
	q.Candidates = append(q.Candidates, Candidate{Path: "9", Kind: "postfix-mark", Text: "XT"})
	dropped := []struct {
		name   string
		answer Answer
		reason string
	}{
		{"unresolvable node", Answer{Node: "9", Suggestions: []Suggestion{{Concept: "closure", Args: []string{"0"}, Confidence: "high", Evidence: "The matrix"}}}, "node-unresolved"},
		{"unresolvable arg", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "closure", Args: []string{"9"}, Confidence: "high", Evidence: "The matrix"}}}, "arg-unresolved"},
		{"arity", Answer{Node: "0", Suggestions: []Suggestion{{Concept: "closure", Confidence: "high", Evidence: "The matrix"}}}, "arity"},
	}
	for _, tc := range dropped {
		if _, got := checkOne(tc.answer, q, root); got != tc.reason {
			t.Errorf("%s: reason %q, want %q", tc.name, got, tc.reason)
		}
	}
}

// formulaDocument builds a document with the given math nodes and paragraphs around them.
func formulaDocument(mathNodes map[string]string) map[string]any {
	nodes := map[string]any{}
	blocks := []any{}
	ids := make([]string, 0, len(mathNodes))
	for id := range mathNodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		mathml := mathNodes[id]
		p := "p_" + id
		blocks = append(blocks, p)
		nodes[p] = map[string]any{"type": "paragraph", "content": []any{
			map[string]any{"type": "text", "text": "The matrix "},
			map[string]any{"type": "math", "node": id},
			map[string]any{"type": "text", "text": " is symmetric."},
		}}
		nodes[id] = map[string]any{"id": id, "type": "math", "mathml": mathml,
			"tex": map[string]any{"status": "verified", "text": "Y^T"}}
	}
	return map[string]any{"block_order": blocks, "nodes": nodes}
}

// TestEvidenceNeedsSubstantialQuoteFromSentText checks short quotes are refused and a long quote
// from the context is accepted.
func TestEvidenceNeedsSubstantialQuoteFromSentText(t *testing.T) {
	q, _ := transposeQuestion()
	for _, short := range []string{"", "a", "$", "a b c", "Y^T"} {
		if evidenceMatches(short, q) {
			t.Errorf("evidenceMatches(%q) accepted a short quote", short)
		}
	}
	if !evidenceMatches("The matrix [[ $Y^T$ ]]", q) {
		t.Error("evidenceMatches refused an 8+ rune phrase from the context")
	}
}

// TestDrafterAsksOncePerFormulaAndValidates checks dedup, no-candidate skip and the fake Ask.
func TestDrafterAsksOncePerFormulaAndValidates(t *testing.T) {
	document := formulaDocument(map[string]string{"m1": transposeMathML, "m2": transposeMathML,
		"mx": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`})
	calls := 0
	drafter := &Drafter{Today: "2026-12-21", Ask: func(prompt string) (string, string, error) {
		calls++
		if !strings.Contains(prompt, "CANDIDATES:") || !strings.Contains(prompt, "[[ $Y^T$ ]]") {
			t.Errorf("unexpected prompt: %s", prompt)
		}
		return answerJSON("transpose", "0"), "fake-model", nil
	}}
	result, err := drafter.Run(document, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 1 || result.Asked != 1 || len(result.Entries) != 1 {
		t.Fatalf("calls %d asked %d entries %d", calls, result.Asked, len(result.Entries))
	}
	if result.Entries[0].Model != "fake-model" || result.Entries[0].Args != "0" {
		t.Errorf("entry %+v", result.Entries[0])
	}
}

// TestDrafterSkipsDecidedFormulaAndCountsReasons checks existing entries, failures and invalid JSON.
func TestDrafterSkipsDecidedFormulaAndCountsReasons(t *testing.T) {
	document := formulaDocument(map[string]string{"m1": transposeMathML})
	root := mathexport.ParsePaper(transposeMathML)
	hash := mathexport.MeaningHash(root)
	existing := []meaningfile.Entry{{Formula: hash, Node: "0", Concept: "transpose", Args: "0",
		Confidence: "high", Status: meaningfile.StatusConfirmed, Evidence: "The matrix"}}
	calls := 0
	drafter := &Drafter{Today: "2026-12-21", Ask: func(string) (string, string, error) {
		calls++
		return answerJSON("transpose", "0"), "fake-model", nil
	}}
	result, err := drafter.Run(document, existing)
	if err != nil || calls != 0 || result.Skipped != 1 {
		t.Fatalf("skipped run: calls %d result %+v err %v", calls, result, err)
	}

	drafter.Ask = func(string) (string, string, error) {
		return "", "", &fakeError{}
	}
	result, _ = drafter.Run(document, nil)
	if len(result.Failed) != 1 || result.Failed[0].Reason != "boom" {
		t.Errorf("failed result %+v", result)
	}

	drafter.Ask = func(string) (string, string, error) {
		return "not json", "m", nil
	}
	result, _ = drafter.Run(document, nil)
	if result.Dropped["invalid-json"] != 1 || len(result.Entries) != 0 {
		t.Errorf("invalid json result %+v", result)
	}

	drafter.Ask = func(string) (string, string, error) {
		return strings.Replace(answerJSON("transpose", "0"), "high", "medium", 1), "m", nil
	}
	result, _ = drafter.Run(document, nil)
	if result.Dropped["medium-confidence"] != 1 {
		t.Errorf("medium result %+v", result)
	}
}

// fakeError is a deterministic Ask failure.
type fakeError struct{}

// Error returns the test failure text.
func (*fakeError) Error() string { return "boom" }
