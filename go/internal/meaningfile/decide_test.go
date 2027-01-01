package meaningfile

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// save makes entries the entries of the sidecar at path.
func save(path string, entries []Entry) error {
	file, err := Open(path)
	if err != nil {
		return err
	}
	return file.Save(entries)
}

// statuses lists entries as concept=status, in order.
func statuses(entries []Entry) []string {
	result := make([]string, len(entries))
	for index, entry := range entries {
		result[index] = entry.Concept + "=" + entry.Status
	}
	return result
}

func TestDecideRecordsEachVerdictAndLeavesTheInputAlone(t *testing.T) {
	draft := sampleEntry(hashA, "0.1", "transpose")
	draft.Args = "0"
	other := sampleEntry(hashA, "0.1", "power")
	elsewhere := sampleEntry(hashA, "0.2", "norm")
	entries := []Entry{other, draft, elsewhere}
	for _, tc := range []struct {
		name     string
		decision Decision
		want     []string
	}{
		{"confirm leaves the part's other draft a draft", Decision{Verdict: VerdictConfirm}, []string{"power=drafted", "transpose=confirmed", "norm=drafted"}},
		{"reject leaves the other draft open", Decision{Verdict: VerdictReject}, []string{"power=drafted", "transpose=rejected", "norm=drafted"}},
		{"correct replaces the draft", Decision{Verdict: VerdictCorrect, Concept: "adjoint", Args: "0"}, []string{"power=drafted", "adjoint=corrected", "norm=drafted"}},
		{"correct to the other draft's concept decides that one", Decision{Verdict: VerdictCorrect, Concept: "power", Args: other.Args}, []string{"power=confirmed", "transpose=drafted", "norm=drafted"}},
	} {
		tc.decision.ID, tc.decision.Shown = draft.ID(), draft.Shown(entries)
		got, changed, err := Decide(entries, tc.decision)
		if err != nil || !changed || !slices.Equal(statuses(got), tc.want) {
			t.Errorf("%s: %v changed %v err %v, want %v", tc.name, statuses(got), changed, err, tc.want)
		}
	}
	if !slices.Equal(statuses(entries), []string{"power=drafted", "transpose=drafted", "norm=drafted"}) {
		t.Errorf("the input changed: %v", statuses(entries))
	}
}

func TestDecisionsCanBeChangedUnderTheSameName(t *testing.T) {
	draft := sampleEntry(hashA, "0.1", "transpose")
	id := draft.ID()
	entries := []Entry{draft}
	for _, step := range []struct {
		decision Decision
		want     string
		drafted  string
	}{
		{Decision{Verdict: VerdictReject}, "transpose=rejected", ""},
		{Decision{Verdict: VerdictCorrect, Concept: "adjoint", Args: "0"}, "adjoint=corrected", "transpose"},
		{Decision{Verdict: VerdictReject}, "adjoint=rejected", "transpose"},
		{Decision{Verdict: VerdictConfirm}, "adjoint=corrected", "transpose"},
		{Decision{Verdict: VerdictCorrect, Concept: "transpose", Args: "0"}, "transpose=confirmed", ""},
	} {
		step.decision.ID = id
		next, changed, err := Decide(entries, step.decision)
		if err != nil || !changed || len(next) != 1 || statuses(next)[0] != step.want || next[0].DraftedConcept != step.drafted {
			t.Fatalf("%+v: %+v changed %v err %v", step.decision, next, changed, err)
		}
		entries = next
	}
	if _, changed, err := Decide(entries, Decision{ID: id, Verdict: VerdictConfirm}); err != nil || changed {
		t.Errorf("confirming again: changed %v err %v", changed, err)
	}
}

// Only an explicit rejection is stored as one: the author can go from one suggestion to another and back,
// and a rejected meaning leaves the others to decide.
func TestChangingTheMeaningRejectsNothing(t *testing.T) {
	a, b, c := sampleEntry(hashA, "0.1", "transpose"), sampleEntry(hashA, "0.1", "power"), sampleEntry(hashA, "0.1", "closure")
	entries := []Entry{a, b, c}
	for _, step := range []struct {
		decision Decision
		want     []string
	}{
		{Decision{ID: a.ID(), Verdict: VerdictCorrect, Concept: "adjoint", Args: "0"}, []string{"adjoint=corrected", "power=drafted", "closure=drafted"}},
		{Decision{ID: b.ID(), Verdict: VerdictConfirm}, []string{"adjoint=drafted", "power=confirmed", "closure=drafted"}},
		{Decision{ID: a.ID(), Verdict: VerdictConfirm}, []string{"adjoint=corrected", "power=drafted", "closure=drafted"}},
		{Decision{ID: a.ID(), Verdict: VerdictReject}, []string{"adjoint=rejected", "power=drafted", "closure=drafted"}},
		{Decision{ID: c.ID(), Verdict: VerdictConfirm}, []string{"adjoint=rejected", "power=drafted", "closure=confirmed"}},
	} {
		next, changed, err := Decide(entries, step.decision)
		if err != nil || !changed || !slices.Equal(statuses(next), step.want) {
			t.Fatalf("%+v: %v changed %v err %v, want %v", step.decision, statuses(next), changed, err, step.want)
		}
		entries = next
	}
}

func TestDecideRefuses(t *testing.T) {
	draft := sampleEntry(hashA, "0.1", "transpose")
	seen := draft
	seen.Evidence = "what the page showed before"
	for name, decision := range map[string]Decision{
		"named":            {ID: "m0", Verdict: VerdictConfirm},
		"changed after":    {ID: draft.ID(), Verdict: VerdictConfirm, Shown: seen.Shown([]Entry{seen})},
		"must be":          {ID: draft.ID(), Verdict: "maybe"},
		"needs the right":  {ID: draft.ID(), Verdict: VerdictCorrect},
		"already the prop": {ID: draft.ID(), Verdict: VerdictCorrect, Concept: "transpose", Args: draft.Args},
	} {
		if _, _, err := Decide([]Entry{draft}, decision); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A redraft never adds a meaning to a part that has one of the author's. A rejection blocks only the
// rejected meaning.
func TestRedraftLeavesDecisionsAlone(t *testing.T) {
	for status, want := range map[string][]string{
		StatusConfirmed: {"transpose=confirmed", "norm=drafted"},
		StatusCorrected: {"transpose=corrected", "norm=drafted"},
		StatusDrafted:   {"adjoint=drafted", "power=drafted", "transpose=drafted", "norm=drafted"}, // the author's, see below
		StatusRejected:  {"adjoint=drafted", "transpose=rejected", "norm=drafted"},
	} {
		path := sidecarPath(t)
		decided := sampleEntry(hashA, "0.1", "transpose")
		decided.Status, decided.DraftedConcept = status, "power"
		if err := save(path, []Entry{decided}); err != nil {
			t.Fatal(err)
		}
		drafts := []Entry{sampleEntry(hashA, "0.1", "transpose"), sampleEntry(hashA, "0.1", "power"),
			sampleEntry(hashA, "0.1", "adjoint"), sampleEntry(hashA, "0.2", "norm")}
		if err := Write(path, drafts); err != nil {
			t.Fatal(err)
		}
		got, err := Read(path)
		if err != nil || !slices.Equal(statuses(got), want) {
			t.Errorf("%s after a redraft: %v err %v, want %v", status, statuses(got), err, want)
		}
		if !slices.Contains(got, decided) {
			t.Errorf("%s: the redraft replaced the author's meaning: %+v", status, got)
		}
	}
}

func TestReadDecisions(t *testing.T) {
	path := sidecarPath(t)
	write := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("[review]\nsaved = \"2026-12-21\"\n[figs.a]\nalt = \"A.\"\n[meaning.\"m1\"]\nverdict = \"correct\"\nconcept = \"norm\"\nshown = \"x\"\n")
	got, err := ReadDecisions(path)
	if err != nil || !slices.Equal(got, []Decision{{ID: "m1", Verdict: "correct", Concept: "norm", Shown: "x"}}) {
		t.Errorf("decisions %+v err %v", got, err)
	}
	write("[review]\n[meaning.m1]\nstatus = \"confirmed\"\n")
	if _, err := ReadDecisions(path); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Errorf("unknown key: %v", err)
	}
}

// Only the decided entry's settings change: comments, the author's order and CRLF line ends stay.
func TestDecisionsKeepTheAuthorsFile(t *testing.T) {
	path := sidecarPath(t)
	first, second := sampleEntry(hashB, "0", "norm"), sampleEntry(hashA, "0.1", "transpose")
	table := func(entry Entry, note string) string { return strings.Join(entry.lines(), "\n") + "\n" + note }
	noted := func(table string) string { // comments behind the header, a changed setting and one that comes and goes
		table = strings.Replace(table, "]\n", "] # which T?\n", 1)
		return regexp.MustCompile(`(?m)^(status = .*)$`).ReplaceAllString(table, "$1  # ask \"Bo\"")
	}
	text := "# mine\n\n# about the norm\n" + table(first, "# ask Ada\n\n") + "# about T\n" + noted(table(second, "# the end\n"))
	text = strings.ReplaceAll(text, "\n", "\r\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	expect := func(want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("err %v\n got %q\nwant %q", err, got, want)
		}
	}
	decide := func(decision Decision) {
		t.Helper()
		entries, err := Read(path)
		if err != nil {
			t.Fatal(err)
		}
		if entries, _, err = Decide(entries, decision); err == nil {
			err = save(path, entries)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	decide(Decision{ID: second.ID(), Verdict: VerdictConfirm})
	at := strings.LastIndex(text, `status = "drafted"`)
	expect(text[:at] + `status = "confirmed"` + text[at+len(`status = "drafted"`):])
	decide(Decision{ID: second.ID(), Verdict: VerdictCorrect, Concept: "adjoint", Args: second.Args})
	corrected := second
	corrected.Status, corrected.Concept, corrected.DraftedConcept = StatusCorrected, "adjoint", "transpose"
	expect(strings.ReplaceAll("# mine\n\n# about the norm\n"+table(first, "# ask Ada\n\n")+"# about T\n"+noted(table(corrected, "# the end\n")), "\n", "\r\n"))
	decide(Decision{ID: second.ID(), Verdict: VerdictCorrect, Concept: "transpose", Args: second.Args})
	decide(Decision{ID: first.ID(), Verdict: VerdictReject})
	added := sampleEntry(hashA, "0.0", "norm")
	if err := Write(path, []Entry{added}); err != nil {
		t.Fatal(err)
	}
	entries, err := Read(path)
	data, _ := os.ReadFile(path)
	if want := []string{"norm=drafted", "norm=rejected", "transpose=confirmed"}; err != nil || !slices.Equal(sorted(statuses(entries)), want) {
		t.Errorf("entries %v err %v", statuses(entries), err)
	}
	for _, note := range []string{"# mine", "# about the norm", "# ask Ada", "# about T", "] # which T?", `"  # ask "Bo"`, "# the end"} {
		if strings.Count(string(data), note+"\r\n") != 1 {
			t.Errorf("%s is not kept once in %q", note, data)
		}
	}
}

func sorted(texts []string) []string {
	slices.Sort(texts)
	return texts
}

// A page answers for a whole part, so its answer is refused when any entry of the part changed, and it
// still counts as reached after its own decisions.
func TestDecisionsAreCheckedAgainstTheWholePart(t *testing.T) {
	a, b, elsewhere := sampleEntry(hashA, "0.1", "transpose"), sampleEntry(hashA, "0.1", "power"), sampleEntry(hashA, "0.2", "norm")
	page := []Entry{a, b, elsewhere}
	reject := Decision{ID: b.ID(), Verdict: VerdictReject, Shown: b.Shown(page)}
	confirmed, _, err := Decide(page, Decision{ID: a.ID(), Verdict: VerdictConfirm})
	if err != nil {
		t.Fatal(err)
	}
	if _, changed, lateErr := Decide(confirmed, reject); lateErr == nil || changed || !strings.Contains(lateErr.Error(), "changed after") {
		t.Errorf("rejecting the other suggestion of a part confirmed later: changed %v err %v", changed, lateErr)
	}
	more := append(slices.Clone(page), sampleEntry(hashA, "0.1", "adjoint"))
	if _, _, unshownErr := Decide(more, reject); unshownErr == nil {
		t.Error("a suggestion the page did not show was not noticed")
	}
	other := slices.Clone(page)
	other[2].Status = StatusConfirmed
	rejected, changed, err := Decide(other, reject)
	if err != nil || !changed {
		t.Errorf("another part's decision matters: changed %v err %v", changed, err)
	}
	if _, changed, err := Decide(rejected, reject); err != nil || changed {
		t.Errorf("the same page again: changed %v err %v", changed, err)
	}
}

// An edit made after the read is never undone: the save is refused and the file stays.
func TestSaveRefusesAFileChangedSinceTheRead(t *testing.T) {
	path := sidecarPath(t)
	draft, theirs := sampleEntry(hashA, "0.1", "transpose"), sampleEntry(hashB, "0", "norm")
	if err := save(path, []Entry{draft}); err != nil {
		t.Fatal(err)
	}
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	decided, _, err := Decide(file.Entries, Decision{ID: draft.ID(), Verdict: VerdictConfirm})
	if err != nil {
		t.Fatal(err)
	}
	rejected := draft
	rejected.Status = StatusRejected
	if err := save(path, []Entry{rejected, theirs}); err != nil {
		t.Fatal(err)
	}
	if err := file.Save(decided); err == nil || !strings.Contains(err.Error(), "changed by someone else") {
		t.Errorf("the save was not refused: %v", err)
	}
	if got, err := Read(path); err != nil || !slices.Equal(got, []Entry{rejected, theirs}) {
		t.Errorf("the edit made in the meantime is gone: %v %v", statuses(got), err)
	}
}
