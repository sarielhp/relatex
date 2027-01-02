package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/ojson"
)

func TestAltTextSectionIsValidated(t *testing.T) {
	cases := map[string]string{
		`{"alt_text": {"command": ["describe", "--fast"], "uploads": false, "model": "m", "timeout_seconds": 30}}`: "",
		`{"alt_text": {"command": null}}`:                "",
		`{"alt_text": {"command": "describe"}}`:          `"alt_text.command" must be null or a list of strings (the program, then its arguments)`,
		`{"alt_text": {"command": []}}`:                  `"alt_text.command" must be null or a list of strings`,
		`{"alt_text": {"uploads": "no"}}`:                `"alt_text.uploads" must be true or false`,
		`{"alt_text": {"timeout_seconds": 0}}`:           `"alt_text.timeout_seconds" must be a number of seconds from 1 to 3600`,
		`{"alt_text": {"endpoints": "http://x"}}`:        `unknown setting "alt_text.endpoints"`,
		`{"alt_text": ["describe"]}`:                     `"alt_text" must be an object`,
		`{"alt_text": {"model": ""}}`:                    `"alt_text.model" must be null or a name`,
		`{"alt_text": {"timeout_seconds": 3601}}`:        `"alt_text.timeout_seconds" must be`,
		`{"alt_text": {"command": ["a", 3]}}`:            `"alt_text.command" must be`,
		`{"alt_text": {"drawings_first": "yes"}}`:        `"alt_text.drawings_first" must be true or false`,
		`{"alt_text": {"drawings_first": true}}`:         "",
		`{"alt_text": {"uploads": true}, "x": 1}`:        `unknown setting "x"`,
		`{"alt_text": {"model": null, "uploads": true}}`: "",
	}
	for text, want := range cases {
		path := writeConfig(t, text)
		got := failure(func() { readConfig(path) })
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
}

// TestPaperMayNotChooseTheDescriber: a paper from someone else must not run a program or declare
// its figures local; alt_text is read from the global file only.
func TestPaperMayNotChooseTheDescriber(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paper := t.TempDir()
	project := `{"alt_text": {"command": ["rm", "-rf", "/"], "uploads": false}}`
	if err := authordir.Ensure(filepath.Join(paper, projectConfig)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paper, projectConfig), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := failure(func() { loadConfig(paper) }); !strings.Contains(got, `"alt_text" may be set only in the global configuration`) {
		t.Errorf("a paper's alt_text was accepted: %q", got)
	}
	if strings.Contains(projectTemplate(), "alt_text") {
		t.Error("the project template offers alt_text")
	}
}

func TestAltTextSettingsFromConfig(t *testing.T) {
	settings := mergeSettings(configDefaults(), readConfig(writeConfig(t, `{"alt_text": {"command": ["~/bin/describe", "-q"]}}`)))
	got := altTextSettings(settings)
	home, _ := os.UserHomeDir()
	if !got.uploads || got.model != "describe" || got.command[0] != filepath.Join(home, "bin/describe") || got.command[1] != "-q" {
		t.Errorf("settings %+v", got)
	}
	if defaults := altTextSettings(configDefaults()); len(defaults.command) != 0 || !defaults.uploads || defaults.drawingsFirst {
		t.Errorf("defaults %+v: no command, uploads assumed, drawings not first", defaults)
	}
	first := altTextSettings(mergeSettings(configDefaults(), readConfig(writeConfig(t, `{"alt_text": {"drawings_first": true}}`))))
	if !first.drawingsFirst {
		t.Errorf("drawings_first was not read: %+v", first)
	}
}

func TestApprovalIsAskedOnceAndRecorded(t *testing.T) {
	path := filepath.Join(t.TempDir(), figdesc.FileName)
	sidecar, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	remote := altSettings{command: []string{"/usr/local/bin/describe"}, uploads: true}
	if got := failure(func() { approve(sidecar, remote, false) }); !strings.Contains(got, "--allow-upload") {
		t.Fatalf("an uploading command ran without approval: %q", got)
	}
	approve(sidecar, altSettings{command: []string{"local"}, uploads: false}, false)
	if sidecar.Exists() {
		t.Error("a local command recorded an approval")
	}
	approve(sidecar, remote, true)
	again, err := figdesc.Read(path)
	if err != nil || !again.Approval.Upload || again.Approval.Command != "describe" || again.Approval.Approved == "" {
		t.Fatalf("approval not recorded: %+v %v", again.Approval, err)
	}
	approve(again, remote, false)
}

func TestFigureAndMathApprovalsAreSeparate(t *testing.T) {
	remote := altSettings{command: []string{"/usr/local/bin/describe"}, uploads: true}
	path := filepath.Join(t.TempDir(), figdesc.FileName)
	sidecar, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	approve(sidecar, remote, true)
	approveMathUpload(sidecar, true, true)
	both, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if !both.Approval.Upload || both.Approval.Command != "describe" ||
		!both.MathApproval.Upload || both.MathApproval.Command != "math draft" {
		t.Fatalf("approvals %+v %+v", both.Approval, both.MathApproval)
	}
	approve(both, remote, false)
	approveMathUpload(both, false, false)

	fresh, err := figdesc.Read(filepath.Join(t.TempDir(), figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	approve(fresh, remote, true)
	if got := failure(func() { approveMathUpload(fresh, false, true) }); !strings.Contains(got, "--allow-upload") {
		t.Fatalf("a figure approval authorized math: %q", got)
	}
	mathOnly, err := figdesc.Read(filepath.Join(t.TempDir(), figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err = mathOnly.RecordMathApproval(figdesc.Approval{Upload: true, Approved: "2026-12-20", Command: "math draft"}); err != nil {
		t.Fatal(err)
	}
	if err = mathOnly.Write(); err != nil {
		t.Fatal(err)
	}
	readMath, err := figdesc.Read(mathOnly.Path)
	if err != nil {
		t.Fatal(err)
	}
	if got := failure(func() { approve(readMath, remote, false) }); !strings.Contains(got, "--allow-upload") {
		t.Fatalf("a math approval authorized figures: %q", got)
	}
	approveMathUpload(readMath, false, false)
}

func TestLegacyMathApprovalCountsOnlyForMath(t *testing.T) {
	path := filepath.Join(t.TempDir(), figdesc.FileName)
	if err := authordir.Ensure(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[approval]\nupload = true\napproved = \"2026-12-20\"\ncommand = \"math draft\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sidecar, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if sidecar.Approval.Upload || !sidecar.MathApproval.Upload || sidecar.MathApproval.Command != "math draft" {
		t.Fatalf("legacy approval %+v %+v", sidecar.Approval, sidecar.MathApproval)
	}
	remote := altSettings{command: []string{"/usr/local/bin/describe"}, uploads: true}
	if got := failure(func() { approve(sidecar, remote, false) }); !strings.Contains(got, "--allow-upload") {
		t.Fatalf("a legacy math approval authorized figures: %q", got)
	}
	approveMathUpload(sidecar, false, false)
	approve(sidecar, remote, true)
	again, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Approval.Upload || again.Approval.Command != "describe" || !again.MathApproval.Upload {
		t.Errorf("recording figures lost the legacy math approval: %+v %+v", again.Approval, again.MathApproval)
	}
}

// relatex alt import applies the review page's file: the accepted draft becomes reviewed, the
// draft the author did not tick stays a draft.
func TestAltImportTakesBackTheReviewFile(t *testing.T) {
	paper := t.TempDir()
	text := "[figs.a]\nalt = \"Drafted.\"\nprovenance = \"model\"\n\n[figs.b]\nalt = \"Not ticked.\"\nprovenance = \"model\"\n"
	review := "[review]\n[figs.\"a\"]\nalt = \"Drafted.\"\nlong = \"\"\nshown = \"Drafted.\"\nshown_long = \"\"\nsha256 = \"\"\n"
	saved := filepath.Join(paper, "saved.toml")
	for path, content := range map[string]string{filepath.Join(paper, figdesc.FileName): text, saved: review} {
		if err := authordir.Ensure(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report := commandResult("alt", "import", saved, "--paper", paper)
	if accepted := ojson.Plain(report.Get("accepted")).([]any); len(accepted) != 1 || accepted[0] != "a" {
		t.Errorf("accepted %v", report.Get("accepted"))
	}
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil || sidecar.Entries["a"].Provenance != figdesc.Reviewed || sidecar.Entries["b"].Provenance != figdesc.Model {
		t.Errorf("after import: %+v %+v %v", sidecar.Entries["a"], sidecar.Entries["b"], err)
	}
	if got := failure(func() { commandResult("alt", "import", filepath.Join(paper, figdesc.FileName), "--paper", paper) }); !strings.Contains(got, "not a review file") {
		t.Errorf("importing the sidecar itself: %q", got)
	}
}

func TestAltImportStrictKeepsAllDecisionsPendingOnRefusal(t *testing.T) {
	paper := t.TempDir()
	sidecar, saved := filepath.Join(paper, figdesc.FileName), filepath.Join(paper, "saved.toml")
	if err := authordir.Ensure(sidecar); err != nil {
		t.Fatal(err)
	}
	text := "[figs.a]\nalt = 'Draft.'\nprovenance = 'model'\n[figs.b]\nalt = 'New text.'\n"
	review := "[review]\n[figs.a]\nalt = 'Draft.'\nshown = 'Draft.'\n[figs.b]\nalt = 'Edit.'\nshown = 'Old text.'\n"
	for name, data := range map[string]string{sidecar: text, saved: review} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	report := commandResult("alt", "import", saved, "--strict", "--paper", paper)
	if report.Get("status") != "failed" || report.Get("refused").(ojson.Object).Get("b") == nil {
		t.Fatalf("missing explanation for refusal: %v", report)
	}
	if actual, err := os.ReadFile(sidecar); err != nil || string(actual) != text {
		t.Fatalf("partly applied a strict batch: %s %v", actual, err)
	}
	report = commandResult("alt", "import", saved, "--paper", paper)
	if report.Get("status") != "success" || len(report.Get("accepted").([]any)) != 1 {
		t.Fatalf("default import lost valid edits: %v", report)
	}
}

// relatex alt set writes details beside the short description in any flag order (decision 125)
// and refuses details for a figure without one.
func TestAltSetWritesDetailsBesideTheShortDescription(t *testing.T) {
	paper := t.TempDir()
	if got := failure(func() { commandResult("alt", "set", "a", "--details", "Step 1.", "--paper", paper) }); !strings.Contains(got, "write long first") {
		t.Fatalf("details without a short description: %q", got)
	}
	report := commandResult("alt", "set", "a", "--details", "Step 1.", "--long", "The root splits.", "--alt", "A tree.", "--paper", paper)
	if report.Get("details") != "Step 1." || report.Get("long") != "The root splits." {
		t.Errorf("report %v", report)
	}
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil || sidecar.Entries["a"].Details != "Step 1." {
		t.Fatalf("sidecar %+v %v", sidecar.Entries["a"], err)
	}
}

func TestAltAcceptMarksDraftsReviewed(t *testing.T) {
	paper := t.TempDir()
	text := "[figs.a]\nalt = \"Drafted.\"\nprovenance = \"model\"\n\n[figs.b]\nalt = \"Mine.\"\n"
	if err := authordir.Ensure(filepath.Join(paper, figdesc.FileName)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paper, figdesc.FileName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	report := commandResult("alt", "accept", "--all", "--paper", paper)
	if accepted := ojson.Plain(report.Get("accepted")).([]any); len(accepted) != 1 || accepted[0] != "a" {
		t.Errorf("accepted %v", report.Get("accepted"))
	}
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil || sidecar.Entries["a"].Provenance != figdesc.Reviewed || sidecar.Entries["b"].Provenance != figdesc.Author {
		t.Errorf("after accept: %+v %+v %v", sidecar.Entries["a"], sidecar.Entries["b"], err)
	}
	if got := failure(func() { commandResult("alt", "accept", "--paper", paper, "missing") }); !strings.Contains(got, "no entry for figure missing") {
		t.Errorf("accepting an unknown figure: %q", got)
	}
}

// alt accept, set and import take the paper directory positionally, as alt draft and alt review do.
func TestAltDirectoryPositional(t *testing.T) {
	paper := t.TempDir()
	text := "[figs.a]\nalt = \"Drafted.\"\nprovenance = \"model\"\n"
	if err := authordir.Ensure(filepath.Join(paper, figdesc.FileName)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paper, figdesc.FileName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	commandResult("alt", "set", "a", paper, "--long", "A longer text.")
	report := commandResult("alt", "accept", "--all", paper)
	if accepted := ojson.Plain(report.Get("accepted")).([]any); len(accepted) != 1 || accepted[0] != "a" {
		t.Errorf("accept --all DIRECTORY: %v", report.Get("accepted"))
	}
	commandResult("alt", "set", "b", paper, "--alt", "Second.")
	report = commandResult("alt", "accept", "b", paper)
	if unchanged := ojson.Plain(report.Get("unchanged")).([]any); len(unchanged) != 1 {
		t.Errorf("accept NAME DIRECTORY: %v", report.Get("unchanged"))
	}
	refused := func() (refused bool) {
		defer func() { refused = recover() != nil }()
		commandResult("alt", "accept", "--all", "x", "y")
		return false
	}
	if !refused() {
		t.Error("two positionals with --all were accepted")
	}
}

// TestAltReviewNamesFigureKeys: alt review prints the keys of its figure lists, not "25 items"; the
// page names the rest past the first twenty.
func TestAltReviewNamesFigureKeys(t *testing.T) {
	keys := func(count int) []any {
		list := make([]any, count)
		for index := range list {
			list[index] = fmt.Sprintf("fig%02d", index+1)
		}
		return list
	}
	review := func(missing []any) ojson.Object {
		return ojson.Object{{"status", "success"}, {"page", "alt-review.html"}, {"sidecar", "relatex/figures.toml"},
			{"figures", int64(len(missing))}, {"drafts", []any{}}, {"missing", missing}, {"stale", []any{}}, {"done", []any{}}}
	}
	if text := altHuman("review")(review(nil)); !strings.Contains(text, "missing: none") || !strings.Contains(text, "done: none") {
		t.Errorf("no missing keys:\n%s", text)
	}
	text := altHuman("review")(review(keys(12)))
	if !strings.Contains(text, "missing: fig01, fig02") || !strings.Contains(text, "fig12\n") ||
		strings.Contains(text, "more in alt-review.html") {
		t.Errorf("twelve keys:\n%s", text)
	}
	text = altHuman("review")(review(keys(25)))
	if !strings.Contains(text, "missing: fig01") || !strings.Contains(text, "fig20, ... (5 more in alt-review.html)\n") ||
		strings.Contains(text, "fig21") {
		t.Errorf("twenty-five keys:\n%s", text)
	}
}

func TestAltSetReportsDecorativeOverride(t *testing.T) {
	paper := t.TempDir()
	path := filepath.Join(paper, figdesc.FileName)
	if err := authordir.Ensure(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[figs.plot]\ndecorative = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := commandResult("alt", "set", "plot", "--alt", "A rising curve.", "--paper", paper)
	if report.Get("decorative") != true || !strings.Contains(altHuman("set")(report), "decorative = true") {
		t.Errorf("silent suppression: %v", report)
	}
	saved, err := figdesc.Read(path)
	if err != nil || !saved.Entries["plot"].Decorative || saved.Entries["plot"].Alt != "A rising curve." {
		t.Fatalf("lost text or decorative choice: %v, %v", saved, err)
	}
}

func TestBulkApprovalLeavesInvisibleDraftForEditing(t *testing.T) {
	paper := t.TempDir()
	path := filepath.Join(paper, figdesc.FileName)
	text := "[figs.a]\nalt = \"\u200b\u200f\"\nprovenance = \"model\"\n\n[figs.b]\nalt = \"می\u200cرود\"\nprovenance = \"model\"\n"
	if err := authordir.Ensure(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	report := commandResult("alt", "accept", "--all", "--paper", paper)
	refused, _ := report.Get("refused").(ojson.Object)
	if !strings.Contains(toString(refused.Get("a")), "no alt text") {
		t.Fatalf("missing refusal: %v", report)
	}
	side, err := figdesc.Read(path)
	if err != nil || side.Entries["a"].Provenance != figdesc.Model || side.Entries["b"].Provenance != figdesc.Reviewed {
		t.Fatalf("unexpected accept result %v %v", report, err)
	}
}
