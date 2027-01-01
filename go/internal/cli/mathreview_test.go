package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/meaningfile"
	"github.com/sarielhp/relatex/internal/ojson"
)

// mathDraftOf is a drafted entry on a test formula's script.
func mathDraftOf(formula mathFormula, concept, args string) meaningfile.Entry {
	return meaningfile.Entry{Formula: mathexport.MeaningHash(mathexport.ParsePaper(formula.mathml)), Node: "0", Concept: concept,
		Args: args, Confidence: "high", Status: meaningfile.StatusDrafted, Evidence: "The matrix", Model: "fake", TeX: formula.tex}
}

// writeMeaningsFile writes entries as the paper's sidecar and returns its path.
func writeMeaningsFile(t *testing.T, paper string, entries ...meaningfile.Entry) string {
	t.Helper()
	path := filepath.Join(paper, authordir.MathMeanings)
	if err := (meaningfile.File{Path: path}).Save(entries); err != nil {
		t.Fatal(err)
	}
	return path
}

// meaningStates reads the sidecar as concept=status strings.
func meaningStates(t *testing.T, path string) []string {
	t.Helper()
	entries, err := meaningfile.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	states := make([]string, len(entries))
	for index, entry := range entries {
		states[index] = entry.TeX + " " + entry.Concept + "=" + entry.Status
	}
	slices.Sort(states)
	return states
}

func TestMathReviewWritesThePageAndNamesTheMeanings(t *testing.T) {
	paper, product := mathDraftEnv(t, fmt.Sprintf(`{"output": %q}`, t.TempDir()), transposeX, transposeY)
	x, y := mathDraftOf(transposeX, "power", "0 1"), mathDraftOf(transposeY, "transpose", "0")
	writeMeaningsFile(t, paper, x, y)
	report := commandResult("math", "review", paper, "--output", product)
	list, _ := report.Get("meanings").([]any)
	if len(list) != 2 || list[0].(ojson.Object).Get("name") != y.ID() || list[1].(ojson.Object).Get("name") != x.ID() {
		t.Fatalf("meanings %v", ojson.Plain(report))
	}
	page, err := os.ReadFile(toString(report.Get("page")))
	if err != nil || filepath.Base(toString(report.Get("page"))) != alttext.ReviewName {
		t.Fatalf("page %v: %v", report.Get("page"), err)
	}
	if first, second := strings.Index(string(page), "meaning-"+y.ID()), strings.Index(string(page), "meaning-"+x.ID()); first < 0 || second < first {
		t.Errorf("the always-confirm meaning is not first: %d %d", first, second)
	}
	if text := mathHuman("review")(report); !strings.Contains(text, "1. Y^T (held back until you decide)\n       "+y.ID()+"  the transpose of Y [transpose, high confidence; held back") {
		t.Errorf("text report %q", text)
	}
	same := commandResult("alt", "review", paper, "--output", product)
	again, err := os.ReadFile(toString(same.Get("page")))
	if err != nil || string(again) != string(page) || same.Get("math_meanings").(ojson.Object).Get("drafts") != int64(2) {
		t.Errorf("alt review writes another page: %v %v", err, ojson.Plain(same))
	}
}

func TestMathVerdictCommands(t *testing.T) {
	paper, product := mathDraftEnv(t, `{}`, transposeX, transposeY)
	x, y := mathDraftOf(transposeX, "transpose", "0"), mathDraftOf(transposeY, "transpose", "0")
	path := writeMeaningsFile(t, paper, x, y)
	for _, step := range []struct {
		arguments []string
		want      []string
	}{
		{[]string{"confirm", x.ID(), y.ID(), paper}, []string{"X^T transpose=confirmed", "Y^T transpose=confirmed"}},
		{[]string{"reject", x.ID(), paper}, []string{"X^T transpose=rejected", "Y^T transpose=confirmed"}},
		{[]string{"correct", y.ID(), paper, "--concept", "power"}, []string{"X^T transpose=rejected", "Y^T power=corrected"}},
	} {
		report := commandResult(append(append([]string{"math"}, step.arguments...), "--output", product)...)
		if got := meaningStates(t, path); report.Get("status") != "success" || !slices.Equal(got, step.want) {
			t.Errorf("math %v: %v, want %v (%v)", step.arguments, got, step.want, ojson.Plain(report))
		}
	}
	before := meaningStates(t, path)
	if got := failure(func() {
		commandResult("math", "correct", y.ID(), paper, "--concept", "derivative", "--output", product)
	}); !strings.Contains(got, "does not fit") {
		t.Errorf("a concept that does not fit: %q", got)
	}
	if got := failure(func() { commandResult("math", "reject", y.ID(), "m0", paper, "--output", product) }); !strings.Contains(got, "m0") {
		t.Errorf("an unknown name: %q", got)
	}
	if after := meaningStates(t, path); !slices.Equal(after, before) {
		t.Errorf("a refused command changed the sidecar: %v", after)
	}
	report := commandResult("math", "correct", y.ID(), paper, "--concept", "adjoint", "--output", product)
	if means, _ := report.Get("means").([]any); len(means) != 1 || means[0] != y.ID()+": the adjoint of the operator Y" {
		t.Errorf("a correction must say what the part now means: %v", ojson.Plain(report))
	}
}

// reject --all answers "none of these": every suggestion for the part, and no other part.
func TestMathRejectAllCoversThePart(t *testing.T) {
	paper, product := mathDraftEnv(t, `{}`, transposeX, transposeY)
	a, b, y := mathDraftOf(transposeX, "transpose", "0"), mathDraftOf(transposeX, "power", "0 1"), mathDraftOf(transposeY, "transpose", "0")
	path := writeMeaningsFile(t, paper, a, b, y)
	commandResult("math", "reject", "--all", b.ID(), paper, "--output", product)
	if got := meaningStates(t, path); !slices.Equal(got, []string{"X^T power=rejected", "X^T transpose=rejected", "Y^T transpose=drafted"}) {
		t.Errorf("%v", got)
	}
}

// A redraft leaves a part with the author's meaning alone, byte for byte. A rejection blocks only the
// rejected meaning: the part may get another one.
func TestRedraftAfterEachVerdict(t *testing.T) {
	for _, tc := range []struct {
		verdict []string
		answer  string
		calls   int
		want    []string
	}{
		{[]string{"confirm"}, "power", 0, []string{"Y^T transpose=confirmed"}},
		{[]string{"correct", "--concept", "adjoint"}, "power", 0, []string{"Y^T adjoint=corrected"}},
		{[]string{"reject"}, "transpose", 1, []string{"Y^T transpose=rejected"}},
		{[]string{"reject"}, "adjoint", 1, []string{"Y^T adjoint=drafted", "Y^T transpose=rejected"}},
	} {
		fake := newMathFakeModel(t, func(string) string { return mathJSON("0", tc.answer, []string{"0"}, "high", "The matrix") })
		paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
		recordMathApproval(t, paper)
		draft := mathDraftOf(transposeY, "transpose", "0")
		path := writeMeaningsFile(t, paper, draft)
		commandResult(append([]string{"math", tc.verdict[0], draft.ID(), paper, "--output", product}, tc.verdict[1:]...)...)
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		commandResult("math", "draft", paper, "--output", product)
		after, err := os.ReadFile(path)
		if got := meaningStates(t, path); err != nil || fake.calls != tc.calls || !slices.Equal(got, tc.want) || !strings.HasPrefix(string(before), string(after)) && len(tc.want) == 1 {
			t.Errorf("%v then %s: %d calls, err %v, %v", tc.verdict, tc.answer, fake.calls, err, got)
		}
	}
}

func TestAltImportTakesMathDecisions(t *testing.T) {
	paper, product := mathDraftEnv(t, `{}`, transposeX, transposeY)
	x, y := mathDraftOf(transposeX, "transpose", "0"), mathDraftOf(transposeY, "transpose", "0")
	path := writeMeaningsFile(t, paper, x, y)
	figures := filepath.Join(paper, figdesc.FileName)
	if err := os.WriteFile(figures, []byte("[figs.a]\nalt = \"Drafted.\"\nprovenance = \"model\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(paper, "saved.toml")
	review := "[review]\nsaved = \"2026-12-21\"\n[figs.a]\nalt = \"Drafted.\"\nshown = \"Drafted.\"\n"
	decision := "[meaning.%q]\nverdict = %q\nshown = %q\n"
	stale := x
	stale.Evidence = "older evidence"
	text := review + fmt.Sprintf(decision, y.ID(), "confirm", y.Shown([]meaningfile.Entry{x, y})) + fmt.Sprintf(decision, x.ID(), "reject", stale.Shown([]meaningfile.Entry{stale, y}))
	if err := os.WriteFile(saved, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	report := commandResult("alt", "import", saved, "--strict", "--paper", paper, "--output", product)
	data, err := os.ReadFile(figures)
	if err != nil || strings.Contains(string(data), "reviewed") || report.Get("status") != "failed" ||
		!slices.Equal(meaningStates(t, path), []string{"X^T transpose=drafted", "Y^T transpose=drafted"}) {
		t.Fatalf("a refused math decision must hold back the whole strict import: %v %v", ojson.Plain(report), err)
	}
	report = commandResult("alt", "import", saved, "--paper", paper, "--output", product)
	refused, _ := report.Get("refused").(ojson.Object)
	if len(refused) != 1 || !strings.Contains(toString(refused.Get(x.ID())), "changed after") || len(report.Get("accepted").([]any)) != 1 {
		t.Errorf("import report %v", ojson.Plain(report))
	}
	if got := meaningStates(t, path); !slices.Equal(got, []string{"X^T transpose=drafted", "Y^T transpose=confirmed"}) {
		t.Errorf("after the import: %v", got)
	}
}

// A decision refused because the sidecar changed while the batch was made leaves both files of an import as they are.
func TestABatchNeverUndoesAnEditMadeMeanwhile(t *testing.T) {
	paper, product := mathDraftEnv(t, `{}`, transposeX, transposeY)
	x, y := mathDraftOf(transposeX, "transpose", "0"), mathDraftOf(transposeY, "transpose", "0")
	path := writeMeaningsFile(t, paper, x)
	batch := decideMeanings(newAltPlace(t.TempDir(), []string{paper}, product), []meaningfile.Decision{{ID: x.ID(), Verdict: meaningfile.VerdictReject}})
	x.Status = meaningfile.StatusConfirmed
	if err := meaningfile.Write(path, []meaningfile.Entry{x, y}); err != nil {
		t.Fatal(err)
	}
	figures := filepath.Join(paper, figdesc.FileName)
	err := authordir.WriteFiles(append([]authordir.File{{Path: figures, Pattern: ".t-*", Data: []byte("# new\n")}}, batch.file()...))
	if err == nil || !strings.Contains(err.Error(), "changed by someone else") {
		t.Errorf("the batch was not refused: %v", err)
	}
	if got := meaningStates(t, path); !slices.Equal(got, []string{"X^T transpose=confirmed", "Y^T transpose=drafted"}) {
		t.Errorf("the edit was undone: %v", got)
	}
	if _, err := os.Stat(figures); !os.IsNotExist(err) {
		t.Errorf("the figures were saved alone: %v", err)
	}
}

// saveReview writes the review file of a page that showed these entries, with [meaning] tables after the head.
func saveReview(t *testing.T, paper, head string, page []meaningfile.Entry, decisions ...[2]any) string {
	t.Helper()
	text := "[review]\nsaved = \"2026-12-21\"\n" + head
	for _, decision := range decisions {
		entry := decision[0].(meaningfile.Entry)
		text += fmt.Sprintf("[meaning.%q]\nverdict = %q\nshown = %q\n", entry.ID(), decision[1], entry.Shown(page))
	}
	path := filepath.Join(paper, "saved.toml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// An older page rejects a suggestion whose part got its meaning after the page was written.
func TestImportRefusesAnOlderPageOnADecidedPart(t *testing.T) {
	paper, product := mathDraftEnv(t, `{}`, transposeX)
	a, b := mathDraftOf(transposeX, "transpose", "0"), mathDraftOf(transposeX, "power", "0 1")
	path := writeMeaningsFile(t, paper, a, b)
	commandResult("math", "confirm", a.ID(), paper, "--output", product)
	report := commandResult("alt", "import", saveReview(t, paper, "", []meaningfile.Entry{a, b}, [2]any{b, "reject"}), "--paper", paper, "--output", product)
	refused, _ := report.Get("refused").(ojson.Object)
	if got := meaningStates(t, path); !strings.Contains(toString(refused.Get(b.ID())), "changed after") || !slices.Equal(got, []string{"X^T power=drafted", "X^T transpose=confirmed"}) {
		t.Errorf("%v: %v", got, ojson.Plain(report))
	}
}

// The page stays open after an import: the next file repeats the decisions already taken.
func TestStrictImportTakesAPageAgain(t *testing.T) {
	paper, product := mathDraftEnv(t, `{}`, transposeX, transposeY)
	a, b, y := mathDraftOf(transposeX, "transpose", "0"), mathDraftOf(transposeX, "power", "0 1"), mathDraftOf(transposeY, "transpose", "0")
	path := writeMeaningsFile(t, paper, a, b, y)
	for _, step := range []struct {
		decisions [][2]any
		want      []string
	}{
		{[][2]any{{y, "confirm"}}, []string{"X^T power=drafted", "X^T transpose=drafted", "Y^T transpose=confirmed"}},
		{[][2]any{{y, "confirm"}, {a, "confirm"}, {b, "reject"}}, []string{"X^T power=rejected", "X^T transpose=confirmed", "Y^T transpose=confirmed"}},
	} {
		report := commandResult("alt", "import", saveReview(t, paper, "", []meaningfile.Entry{a, b, y}, step.decisions...), "--strict", "--paper", paper, "--output", product)
		if got := meaningStates(t, path); report.Get("status") != "success" || !slices.Equal(got, step.want) {
			t.Errorf("%v: %v", got, ojson.Plain(report))
		}
	}
}
