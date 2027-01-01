package mathdraft

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// mathOf wraps MathML children as a formula.
func mathOf(inner string) string {
	return `<math xmlns="http://www.w3.org/1998/Math/MathML">` + inner + `</math>`
}

// scriptOf is a base with a superscript.
func scriptOf(base, script string) string {
	return mathOf(`<msup><mi>` + base + `</mi><mi>` + script + `</mi></msup>`)
}

// reviewEntry is a high-confidence draft on the first child of a formula.
func reviewEntry(mathml, concept, args string) meaningfile.Entry {
	return meaningfile.Entry{Formula: mathexport.MeaningHash(mathexport.ParsePaper(mathml)), Node: "0", Concept: concept,
		Args: args, Confidence: "high", Status: meaningfile.StatusDrafted, Evidence: "The matrix"}
}

// The parts held back from the export come first, then the candidate patterns by rank, then
// reading order; entries that cannot be used and decided ones follow.
func TestReviewOrder(t *testing.T) {
	model := mathOf(`<mi mathvariant="normal">𝔼</mi><mi>X</mi>`)
	document := formulaDocument(map[string]string{"m1": scriptOf("A", "k"), "m2": model, "m3": scriptOf("B", "k"),
		"m4": scriptOf("C", "T"), "m5": scriptOf("D", "♯"), "m6": scriptOf("E", "k")})
	confirmed := reviewEntry(scriptOf("E", "k"), "power", "0 1")
	confirmed.Status = meaningfile.StatusConfirmed
	want := []meaningfile.Entry{
		reviewEntry(scriptOf("C", "T"), "transpose", "0"),
		reviewEntry(scriptOf("D", "♯"), "name", ""),
		reviewEntry(scriptOf("A", "k"), "named-space", "0"),
		reviewEntry(scriptOf("B", "k"), "power", "0 1"),
		reviewEntry(model, "name", ""),
		reviewEntry(scriptOf("Z", "T"), "transpose", "0"),
		confirmed,
	}
	formulas := ReadFormulas(document)
	for _, given := range [][]meaningfile.Entry{want, reversed(want)} {
		items := formulas.Review(given)
		got := make([]meaningfile.Entry, len(items))
		for index, item := range items {
			got[index] = item.Suggestions[0].Entry
		}
		if !slices.Equal(got, want) {
			t.Errorf("order %+v\nwant %+v", got, want)
		}
	}
}

func reversed(entries []meaningfile.Entry) []meaningfile.Entry {
	result := slices.Clone(entries)
	slices.Reverse(result)
	return result
}

func TestReviewPartSaysWhatTheMeaningCovers(t *testing.T) {
	document := formulaDocument(map[string]string{"m1": transposeMathML, "m2": transposeMathML})
	first, second := reviewEntry(transposeMathML, "transpose", "0"), reviewEntry(transposeMathML, "closure", "0")
	first.Rank, second.Rank, second.Confidence = "1", "2", "medium"
	parts := ReadFormulas(document).Review([]meaningfile.Entry{second, first})
	if len(parts) != 1 || len(parts[0].Suggestions) != 2 {
		t.Fatalf("one part gets one question: %+v", parts)
	}
	part := parts[0]
	if part.State != meaningfile.ReviewDraft || part.Exported || !strings.Contains(part.Label, "held back") || part.Uses != 2 || part.Anchor != "m1" {
		t.Errorf("state %q label %q uses %d anchor %q", part.State, part.Label, part.Uses, part.Anchor)
	}
	if part.PartText != "Y^T" || part.Spoken != "capital Y superscript capital T" || part.Kind != "postfix-mark" || part.Place != "" {
		t.Errorf("part %q spoken %q kind %q place %q", part.PartText, part.Spoken, part.Kind, part.Place)
	}
	best, other := part.Suggestions[0], part.Suggestions[1]
	if best.Meaning != "the transpose of Y" || !best.Fits || best.Before != "" || best.After != " $Y^T$ is symmetric." ||
		best.Label != "held back until you confirm it" || other.Label != "not in the export" {
		t.Errorf("suggestions %+v", part.Suggestions)
	}
	if !strings.Contains(part.Formula, `<msup class='covered'>`) || strings.Contains(part.Part, "class=") || !strings.Contains(part.Part, "<msup>") {
		t.Errorf("formula %s\npart %s", part.Formula, part.Part)
	}
}

// The state of a part follows from its suggestions as the export takes them.
func TestReviewPartStates(t *testing.T) {
	power, closure := reviewEntry(transposeMathML, "power", "0 1"), reviewEntry(transposeMathML, "closure", "0")
	unfit := reviewEntry(transposeMathML, "norm", "7")
	with := func(entry meaningfile.Entry, status string) meaningfile.Entry { entry.Status = status; return entry }
	for name, tc := range map[string]struct {
		entries  []meaningfile.Entry
		state    string
		exported bool
	}{
		"exported":     {[]meaningfile.Entry{power}, meaningfile.ReviewDraft, true},
		"two likely":   {[]meaningfile.Entry{power, closure}, meaningfile.ReviewDraft, false},
		"one rejected": {[]meaningfile.Entry{power, with(closure, "rejected")}, meaningfile.ReviewDraft, true},
		"all rejected": {[]meaningfile.Entry{with(power, "rejected"), with(closure, "rejected")}, meaningfile.ReviewDone, false},
		"confirmed":    {[]meaningfile.Entry{with(power, "rejected"), with(closure, "confirmed")}, meaningfile.ReviewDone, false},
		"unused draft": {[]meaningfile.Entry{power, with(closure, "corrected")}, meaningfile.ReviewDone, false},
		"unfit choice": {[]meaningfile.Entry{power, with(unfit, "confirmed")}, meaningfile.ReviewStale, false},
		"none fits":    {[]meaningfile.Entry{unfit}, meaningfile.ReviewStale, false},
		"no formula":   {[]meaningfile.Entry{reviewEntry(scriptOf("Z", "T"), "power", "0 1")}, meaningfile.ReviewStale, false},
	} {
		part := ReadFormulas(formulaDocument(map[string]string{"m1": transposeMathML})).Review(tc.entries)[0]
		if part.State != tc.state || part.Exported != tc.exported {
			t.Errorf("%s: %s exported %v (%s)", name, part.State, part.Exported, part.Label)
		}
	}
}

// The drafts beside a meaning of the author's are said to be unused, and wait again when it is rejected.
func TestUnusedDraftsComeBack(t *testing.T) {
	formulas := ReadFormulas(formulaDocument(map[string]string{"m1": transposeMathML}))
	power, closure := reviewEntry(transposeMathML, "power", "0 1"), reviewEntry(transposeMathML, "closure", "0")
	entries := []meaningfile.Entry{power, closure}
	for _, step := range []struct{ verdict, state, label string }{
		{meaningfile.VerdictConfirm, meaningfile.ReviewDone, "not used: you gave the part another meaning"},
		{meaningfile.VerdictReject, meaningfile.ReviewDraft, labelExported},
	} {
		var outcome Outcome
		entries, outcome = formulas.Decide(entries, []meaningfile.Decision{{ID: closure.ID(), Verdict: step.verdict}})
		part := formulas.Review(entries)[0]
		if len(outcome.Refused) != 0 || part.State != step.state || part.Suggestions[0].Label != step.label {
			t.Errorf("%s: state %s suggestions %+v", step.verdict, part.State, part.Suggestions)
		}
	}
}

// A meaning the author wrote stays theirs when they give the part another one and then reject that: the
// page says so, and neither it nor the drafts beside it are exported before the author decides.
func TestAReplacedCorrectionStaysTheAuthors(t *testing.T) {
	formulas := ReadFormulas(formulaDocument(map[string]string{"m1": transposeMathML}))
	first, second, third := reviewEntry(transposeMathML, "power", "0 1"), reviewEntry(transposeMathML, "closure", "0"), reviewEntry(transposeMathML, "name", "")
	entries := []meaningfile.Entry{first, second, third}
	for _, step := range []struct {
		decision meaningfile.Decision
		label    string
	}{
		{meaningfile.Decision{ID: first.ID(), Verdict: meaningfile.VerdictCorrect, Concept: "inverse"}, "corrected by you"},
		{meaningfile.Decision{ID: second.ID(), Verdict: meaningfile.VerdictConfirm}, "your earlier meaning, not used: you gave the part another one"},
		{meaningfile.Decision{ID: second.ID(), Verdict: meaningfile.VerdictReject}, "your earlier meaning, not in the export until you confirm it"},
		{meaningfile.Decision{ID: third.ID(), Verdict: meaningfile.VerdictReject}, "your earlier meaning, not in the export until you confirm it"},
	} {
		var outcome Outcome
		entries, outcome = formulas.Decide(entries, []meaningfile.Decision{step.decision})
		part := formulas.Review(entries)[0]
		if len(outcome.Refused) != 0 || part.Suggestions[0].Entry.Concept != "inverse" || part.Suggestions[0].Label != step.label || part.Exported {
			t.Errorf("%+v: refused %v exported %v %+v", step.decision, outcome.Refused, part.Exported, part.Suggestions)
		}
		if draft := mathexport.MeaningDrafts(entries)[0]; draft.Status == meaningfile.StatusDrafted && mathexport.MeaningFate(draft) == mathexport.MeaningApplied {
			t.Errorf("%+v: the author's meaning is exported as a draft of the model", step.decision)
		}
	}
	entries, _ = formulas.Decide(entries, []meaningfile.Decision{{ID: first.ID(), Verdict: meaningfile.VerdictConfirm}})
	if entries[0].Status != meaningfile.StatusCorrected {
		t.Errorf("confirmed again: %s", entries[0].Status)
	}
}

// A derivative's arguments are its order, function and variable, a partial derivative's its function and
// variables: neither takes the other's as they stand.
func TestArgumentsMoveOnlyBetweenConceptsWithTheSameOperands(t *testing.T) {
	quotient := mathOf(`<mfrac><mrow><msup><mi>d</mi><mn>2</mn></msup><mi>f</mi></mrow><msup><mi>x</mi><mn>2</mn></msup></mfrac>`)
	formulas := ReadFormulas(formulaDocument(map[string]string{"m1": quotient}))
	derivative, partial := reviewEntry(quotient, "derivative", "0.0.1 0.1 1.0"), reviewEntry(quotient, "partial-derivative", "0.1 1.0 1.0")
	for _, tc := range []struct {
		entry   meaningfile.Entry
		concept string
	}{{derivative, "partial-derivative"}, {partial, "derivative"}} {
		for _, choice := range formulas.Review([]meaningfile.Entry{tc.entry})[0].Choices {
			if choice.Concept == tc.concept {
				t.Errorf("%s offers %q", tc.entry.Concept, choice.Meaning)
			}
		}
		_, outcome := formulas.Decide([]meaningfile.Entry{tc.entry}, []meaningfile.Decision{{ID: tc.entry.ID(), Verdict: meaningfile.VerdictCorrect, Concept: tc.concept}})
		if !strings.Contains(outcome.Refused[tc.entry.ID()], "--args") {
			t.Errorf("%s corrected to %s: %+v", tc.entry.Concept, tc.concept, outcome)
		}
	}
	for _, spec := range append(mathintent.Vocabulary(), mathintent.Extended()...) {
		if roleOf(spec.Name) == roleOther {
			t.Errorf("%s has no operand role", spec.Name)
		}
	}
}

// The corrections offered are the ones whose operands the notation shows, the usual ones first.
func TestChoicesFollowTheNotation(t *testing.T) {
	const sets = `<mi>H</mi><mo>(</mo><mi>Ω</mi><mo>)</mo>`
	for name, tc := range map[string]struct {
		mathml, concept, args string
		node                  string
		first                 string   // the concepts offered first
		want                  []string // meanings offered
		without               []string // concepts not offered
	}{
		"mark": {scriptOf("Y", "T"), "transpose", "0", "0", "hermitian-transpose adjoint name power",
			[]string{"the adjoint of the operator Y", "Y to the power T"}, []string{"transpose", "norm", "sobolev-space", "probability", "derivative"}},
		"star is no exponent": {mathOf(`<msup><mi>T</mi><mo>∗</mo></msup>`), "adjoint", "0", "0", "transpose hermitian-transpose name", nil, []string{"power"}},
		"both scripts": {mathOf(`<msubsup><mi>X</mi><mi>i</mi><mi>T</mi></msubsup>`), "transpose", "0", "0", "power name",
			[]string{"X to the power T (the subscript i is not read)"}, nil},
		"operand outside": {mathOf(`<msub><mi>𝔼</mi><mi>Q</mi></msub><mi>X</mi>`), "name", "", "0", "", nil,
			[]string{"expectation", "probability", "power", "transpose"}},
		"operator applied": {mathOf(`<msub><mi>𝔼</mi><mi>Q</mi></msub><mi>X</mi>`), "name", "", "", "", []string{"the expectation of X"}, []string{"norm", "power"}},
		"bars":             {mathOf(`<mo>|</mo><mi>S</mi><mo>|</mo>`), "absolute-value", "1", "", "", []string{"the norm of S"}, []string{"transpose", "given"}},
		"domain":           {mathOf(strings.Replace(sets, "<mi>H</mi>", "<msup><mi>H</mi><mn>1</mn></msup>", 1)), "name", "", "", "", []string{"the Sobolev space H^1 on Ω"}, []string{"probability", "expectation"}},
	} {
		entry := reviewEntry(tc.mathml, tc.concept, tc.args)
		entry.Node = tc.node
		choices := ReadFormulas(formulaDocument(map[string]string{"m1": tc.mathml})).Review([]meaningfile.Entry{entry})[0].Choices
		var concepts, meanings []string
		for _, choice := range choices {
			concepts, meanings = append(concepts, choice.Concept), append(meanings, choice.Meaning)
		}
		if !strings.HasPrefix(strings.Join(concepts, " "), tc.first) {
			t.Errorf("%s: offered %v, want %s first", name, concepts, tc.first)
		}
		for _, want := range tc.want {
			if !slices.Contains(meanings, want) {
				t.Errorf("%s: %q is not offered: %q", name, want, meanings)
			}
		}
		for _, not := range tc.without {
			if slices.Contains(concepts, not) {
				t.Errorf("%s: %s is offered", name, not)
			}
		}
	}
}

func TestSpokenReadsThePartAsItIsWritten(t *testing.T) {
	for inner, want := range map[string]string{
		`<msup><mi>𝑃</mi><mo>′</mo></msup>`:                                  "capital P prime",
		`<msup><mi>𝑃</mi><mo>♯</mo></msup>`:                                  "capital P superscript sharp",
		`<msubsup><mi>x</mi><mi>i</mi><mn>2</mn></msubsup>`:                  "x sub i superscript 2",
		`<msup><mrow><mo>(</mo><mi>A</mi><mo>)</mo></mrow><mi>H</mi></msup>`: "open parenthesis capital A close parenthesis superscript capital H",
		`<mi>ℙ</mi>`: "double-struck P",
	} {
		if got := mathexport.Spoken(mathexport.ParsePaper(mathOf(inner))); got != want {
			t.Errorf("%s reads %q, want %q", inner, got, want)
		}
	}
}

func TestEqualPartsAreToldApart(t *testing.T) {
	both := mathOf(`<msup><mi>Y</mi><mi>T</mi></msup><mi>X</mi><msup><mi>Y</mi><mi>T</mi></msup>`)
	entry := reviewEntry(both, "transpose", "0")
	entry.Node = "2"
	if part := ReadFormulas(formulaDocument(map[string]string{"m1": both})).Review([]meaningfile.Entry{entry})[0]; part.Place != "occurrence 2 of 2 in its formula" {
		t.Errorf("place %q", part.Place)
	}
}

// Every choice the page offers is one the import takes and the export applies, alone, on that part.
func TestEachOfferedCorrectionReachesTheExport(t *testing.T) {
	document := formulaDocument(map[string]string{"m1": transposeMathML})
	formulas, root := ReadFormulas(document), mathexport.ParsePaper(transposeMathML)
	entries := []meaningfile.Entry{reviewEntry(transposeMathML, "adjoint", "0"), reviewEntry(transposeMathML, "transpose", "0")}
	for _, choice := range formulas.Review(entries[1:])[0].Choices {
		decided, outcome := formulas.Decide(entries, []meaningfile.Decision{{ID: entries[1].ID(),
			Verdict: meaningfile.VerdictCorrect, Concept: choice.Concept}})
		if len(outcome.Corrected) != 1 {
			t.Errorf("%s: %+v", choice.Concept, outcome)
			continue
		}
		path := t.TempDir() + "/relatex/math-meanings.toml"
		if err := (meaningfile.File{Path: path}).Save(decided); err != nil {
			t.Fatal(err)
		}
		drafts, err := mathexport.ReadMeaningSidecar(path)
		if err != nil {
			t.Fatal(err)
		}
		exported := root.Clone()
		report := mathexport.ApplyMeaningsHashed(exported, entries[0].Formula, drafts)
		if report.Applied != 1 || report.Confirmed != 1 || !strings.Contains(exported.String(), "intent='"+choice.Concept) {
			t.Errorf("%s: %+v %s", choice.Concept, report, exported)
		}
	}
}

func TestDecideRefusesWhatTheExportWouldDrop(t *testing.T) {
	formulas := ReadFormulas(formulaDocument(map[string]string{"m1": transposeMathML}))
	here, gone := reviewEntry(transposeMathML, "transpose", "0"), reviewEntry(scriptOf("Z", "T"), "transpose", "0")
	entries := []meaningfile.Entry{here, gone}
	for name, decision := range map[string]meaningfile.Decision{
		"no such formula":  {ID: gone.ID(), Verdict: meaningfile.VerdictConfirm},
		"not a concept":    {ID: here.ID(), Verdict: meaningfile.VerdictCorrect, Concept: "bogus"},
		"does not fit":     {ID: here.ID(), Verdict: meaningfile.VerdictCorrect, Concept: "norm"},
		"with 1 arguments": {ID: here.ID(), Verdict: meaningfile.VerdictCorrect, Concept: "adjoint", Args: "7"},
	} {
		after, outcome := formulas.Decide(entries, []meaningfile.Decision{decision})
		if !strings.Contains(outcome.Refused[decision.ID], name) || outcome.Changed() || !slices.Equal(after, entries) {
			t.Errorf("%s: %+v", name, outcome)
		}
	}
	if after, outcome := formulas.Decide(entries, []meaningfile.Decision{{ID: gone.ID(), Verdict: meaningfile.VerdictReject}}); len(outcome.Rejected) != 1 ||
		after[1].Status != meaningfile.StatusRejected {
		t.Errorf("a meaning of a vanished formula can be rejected: %+v", outcome)
	}
}

// A part with a meaning of the author's is not asked about again; one whose meanings were all rejected
// is, and the question names them.
func TestDrafterAsksAboutRejectedPartsAgain(t *testing.T) {
	both := mathOf(`<msup><mi>Y</mi><mi>T</mi></msup><msup><mi>X</mi><mi>T</mi></msup>`)
	rejected, confirmed := reviewEntry(both, "adjoint", "0"), reviewEntry(both, "transpose", "0")
	rejected.Status, rejected.DraftedConcept = meaningfile.StatusRejected, "transpose"
	confirmed.Status, confirmed.Node = meaningfile.StatusConfirmed, "1"
	asked, answer := "", answerJSON("closure", "0")
	drafter := &Drafter{Ask: func(prompt string) (string, string, error) {
		asked = prompt
		return answer, "fake-model", nil
	}}
	run := func() Result {
		t.Helper()
		result, err := drafter.Run(formulaDocument(map[string]string{"m1": both}), []meaningfile.Entry{rejected, confirmed})
		if err != nil || result.Asked != 1 {
			t.Fatalf("asked %d err %v", result.Asked, err)
		}
		return result
	}
	if result := run(); len(result.Entries) != 1 || result.Entries[0].Concept != "closure" ||
		!strings.Contains(asked, "\n0  postfix-mark  YT  (rejected by the author: adjoint, transpose)\n") || strings.Contains(asked, "\n1  postfix-mark") {
		t.Errorf("result %+v prompt %s", result, asked)
	}
	answer = answerJSON("transpose", "0")
	if result := run(); len(result.Entries) != 0 || result.Dropped["rejected-concept"] != 1 {
		t.Errorf("a rejected meaning was drafted again: %+v", result)
	}
	answer = strings.Replace(answerJSON("closure", "0"), `"node":"0"`, `"node":"1"`, 1)
	if result := run(); len(result.Entries) != 0 || result.Dropped["node-not-candidate"] != 1 {
		t.Errorf("an answer on the confirmed part was kept: %+v", result)
	}
}

// The decisions of one page are checked against the entries it showed, a file can be imported again,
// and a part gets one meaning.
func TestDecideTakesAPageAsAWhole(t *testing.T) {
	formulas := ReadFormulas(formulaDocument(map[string]string{"m1": transposeMathML}))
	a, b := reviewEntry(transposeMathML, "transpose", "0"), reviewEntry(transposeMathML, "power", "0 1")
	seen := func(entry meaningfile.Entry, verdict string) meaningfile.Decision { // on the page that shows a and b
		return meaningfile.Decision{ID: entry.ID(), Verdict: verdict, Shown: entry.Shown([]meaningfile.Entry{a, b})}
	}
	corrected := seen(a, meaningfile.VerdictCorrect)
	corrected.Concept = "power"
	adjoint := seen(a, meaningfile.VerdictCorrect)
	adjoint.Concept = "adjoint"
	for _, page := range [][]meaningfile.Decision{
		{seen(a, meaningfile.VerdictConfirm), seen(b, meaningfile.VerdictReject)},
		{seen(b, meaningfile.VerdictReject), seen(a, meaningfile.VerdictConfirm)},
		{seen(a, meaningfile.VerdictReject), seen(b, meaningfile.VerdictReject)},
		{corrected},
		{adjoint, seen(b, meaningfile.VerdictReject)},
	} {
		after, outcome := formulas.Decide([]meaningfile.Entry{a, b}, page)
		if len(outcome.Refused) != 0 || !outcome.Changed() {
			t.Errorf("%+v: %+v", page, outcome)
		}
		if again, second := formulas.Decide(after, page); len(second.Refused) != 0 || second.Changed() || !slices.Equal(again, after) {
			t.Errorf("imported again: %+v", second)
		}
	}
	for name, page := range map[string][]meaningfile.Decision{
		"Choose one":     {seen(a, meaningfile.VerdictConfirm), seen(b, meaningfile.VerdictConfirm)},
		"as the meaning": {corrected, seen(b, meaningfile.VerdictReject)},
		"decided twice":  {seen(a, meaningfile.VerdictReject), seen(a, meaningfile.VerdictConfirm)},
	} {
		if _, outcome := formulas.Decide([]meaningfile.Entry{a, b}, page); len(outcome.Refused) != 1 || !strings.Contains(outcome.Refused[page[1].ID], name) {
			t.Errorf("%s: %+v", name, outcome)
		}
	}
	confirmed, _ := formulas.Decide([]meaningfile.Entry{a, b}, []meaningfile.Decision{seen(a, meaningfile.VerdictConfirm)})
	if after, outcome := formulas.Decide(confirmed, []meaningfile.Decision{seen(b, meaningfile.VerdictConfirm)}); len(outcome.Refused) != 1 ||
		!slices.Equal(after, confirmed) {
		t.Errorf("an old page must not overturn a newer decision: %+v", outcome)
	}
}

// A decided part of a formula that an earlier export wrote in parts is still the formula's: it is shown as decided and
// not asked about again. A part that cannot be found for certain is stale.
func TestDecisionsHoldThroughTheRewriting(t *testing.T) {
	const transposed, struck = `<msup><mi>A</mi><mi>T</mi></msup>`, `<mrow><mo>/</mo><mo>∈</mo></mrow><mi>B</mi>`
	former := mathOf(transposed + struck)
	document := formulaDocument(map[string]string{"m1": mathOf(transposed + `<mo>∉</mo><mi>B</mi>`)})
	document[mathexport.FormerKey] = map[string]any{"m1": former}
	confirmed := reviewEntry(former, "transpose", "0")
	confirmed.Status = meaningfile.StatusConfirmed
	lost := confirmed
	lost.Node = "1"
	formulas := ReadFormulas(document)
	if part := formulas.Review([]meaningfile.Entry{confirmed})[0]; part.State != meaningfile.ReviewDone {
		t.Errorf("a decided part is %q (%s)", part.State, part.Label)
	}
	if part := formulas.Review([]meaningfile.Entry{lost})[0]; part.State != meaningfile.ReviewStale {
		t.Errorf("a part that is gone is %q (%s)", part.State, part.Label)
	}
	asked := 0
	drafter := &Drafter{Today: "2026-12-22", Ask: func(string) (string, string, error) { asked++; return "{}", "model", nil }}
	if _, err := drafter.Run(document, []meaningfile.Entry{confirmed}); err != nil || asked != 0 {
		t.Errorf("asked %d times, %v", asked, err)
	}
}
