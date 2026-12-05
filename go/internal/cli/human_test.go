package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/ojson"
)

func sampleResult(t *testing.T, status string, errors, warnings int) ojson.Object {
	t.Helper()
	attempt := t.TempDir()
	if err := os.WriteFile(filepath.Join(attempt, "run.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := t.TempDir()
	if err := os.Mkdir(filepath.Join(output, "typst-source"), 0o755); err != nil {
		t.Fatal(err)
	}
	var lines []any
	for index := range errors {
		lines = append(lines, fmt.Sprintf("paper: error[code.%d]: problem %d", index, index))
	}
	lines = append(lines, "paper: warning[language.undeclared]: no language")
	return ojson.Object{{"status", status}, {"directory", attempt}, {"output", output}, {"outputs", []any{filepath.Join(output, "typst"), filepath.Join(output, "html")}},
		{"product", filepath.Join(output, "product")},
		{"configuration", ojson.Object{{"formats", []any{"markdown", "html"}}}},
		{"diagnostics", ojson.Object{{"fatal", int64(0)}, {"error", int64(errors)}, {"alert", int64(0)}, {"warning", int64(warnings)}}},
		{"diagnostic_lines", lines}}
}

// A successful conversion ends with one line: where the requested formats are, the counts and the report.
func TestHumanSummaryNamesTheRequestedPlaceTheCountsAndTheReport(t *testing.T) {
	result := sampleResult(t, "diagnostic", 0, 1)
	text := humanSummary(result, false)
	for _, want := range []string{"Conversion succeeded: ", ojson.ToS(result.Get("output")), "0 errors, 1 warning", "report ", "run.json"} {
		if !strings.Contains(text, want) {
			t.Errorf("summary %q lacks %q", text, want)
		}
	}
	if strings.Contains(text, "\n") {
		t.Errorf("the summary is one line: %q", text)
	}
	if strings.Contains(text, "product") {
		t.Errorf("the summary names the deliverables, not the product: %q", text)
	}
}

// One deliverable is named itself; nothing delivered names the product.
func TestHumanSummaryNamesTheOneDeliverable(t *testing.T) {
	result := sampleResult(t, "diagnostic", 0, 1).Set("outputs", []any{"/x/output/typst"})
	if text := humanSummary(result, false); !strings.Contains(text, ": /x/output/typst (") {
		t.Errorf("summary %q", text)
	}
	none := sampleResult(t, "diagnostic", 0, 1).Set("outputs", []any{}).Set("output", nil)
	if text := humanSummary(none, false); !strings.Contains(text, "product (") {
		t.Errorf("summary %q", text)
	}
}

func TestHumanSummaryOfAFailedConversion(t *testing.T) {
	text := humanSummary(sampleResult(t, "failed", 2, 1), false)
	if !strings.HasPrefix(text, "Conversion failed: paper: error[code.0]: problem 0") || !strings.Contains(text, "2 errors, 1 warning") {
		t.Errorf("summary %q", text)
	}
}

// At most ten error-level diagnostics are listed, then how many more the report holds; warnings are only counted.
func TestHumanErrorsAreShortListedWithTheRest(t *testing.T) {
	result := sampleResult(t, "failed", 14, 3)
	text := humanErrors(result, "REPORT", false)
	if lines := strings.Split(strings.TrimSpace(text), "\n"); len(lines) != maxErrorLines+1 || lines[maxErrorLines] != "and 4 more in REPORT" {
		t.Errorf("errors:\n%s", text)
	}
	if strings.Contains(text, "warning[") {
		t.Errorf("a warning is listed:\n%s", text)
	}
	if humanErrors(sampleResult(t, "diagnostic", 0, 1), "REPORT", false) != "" {
		t.Error("a run without errors lists none")
	}
}

// On a terminal the summary puts the report on a dim line of its own instead of jamming it into
// the sentence; a pipe keeps the one line scripts read.
func TestHumanSummaryPutsTheReportOnItsOwnLineWithAWidth(t *testing.T) {
	result := sampleResult(t, "diagnostic", 0, 1)
	wide := humanSummary(result, false, 60)
	if !strings.Contains(wide, "\n  Report:   ") || !strings.Contains(wide, "run.json") {
		t.Errorf("wide summary = %q", wide)
	}
	if strings.Contains(wide, "report "+ojson.ToS(result.Get("directory"))) {
		t.Errorf("report still inline: %q", wide)
	}
	narrow := humanSummary(result, false)
	if !strings.Contains(narrow, "report ") || strings.Contains(narrow, "\n") {
		t.Errorf("width-0 summary = %q", narrow)
	}
}

// A conversion failure names its report and its evidence on separate lines, the report under the
// same short link as the evidence directory.
func TestHumanFailureNamesReportAndEvidenceSeparately(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	previous := conversionHuman
	defer func() { conversionHuman = previous }()
	work := filepath.Join(t.TempDir(), strings.Repeat("work", 12))
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "run.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	conversionHuman = &humanRun{attempt: work}
	text := humanFailure("Conversion failed in layout: the page is too tall\nEvidence: "+work, false, 60)
	if strings.Contains(text, "(report ") {
		t.Errorf("report jammed inline: %q", text)
	}
	lines := strings.Split(text, "\n")
	if lines[0] != "Conversion failed in layout: the page is too tall" {
		t.Errorf("first line = %q, want %q", lines[0], "Conversion failed in layout: the page is too tall")
	}
	report, evidence := "", ""
	for _, line := range lines {
		if after, ok := strings.CutPrefix(line, "  Report:   "); ok {
			report = after
		}
		if after, ok := strings.CutPrefix(line, "  Evidence: "); ok {
			evidence = after
		}
	}
	if report == "" || evidence == "" {
		t.Fatalf("report or evidence line absent:\n%s", text)
	}
	if report != evidence+string(filepath.Separator)+"run.json" {
		t.Errorf("report %q does not reuse evidence %q", report, evidence)
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "  Report:") || strings.HasPrefix(line, "  Evidence:") {
			continue // a path is one token and is never split
		}
		if visibleWidth(line) > 60 {
			t.Errorf("line %q is %d wide", line, visibleWidth(line))
		}
	}
}

func TestHumanFailurePreservesSpaceWhenWrapping(t *testing.T) {
	previous := conversionHuman
	defer func() { conversionHuman = previous }()
	conversionHuman = nil

	wrapped := humanFailure("Conversion failed in layout: the page is too tall to fit on a single terminal line", false, 45)
	lines := strings.Split(wrapped, "\n")
	if len(lines) < 2 {
		t.Fatalf("expected wrapped output, got %q", wrapped)
	}
	if !strings.HasPrefix(lines[0], "Conversion failed in layout:") {
		t.Errorf("first wrapped line = %q, want prefix %q", lines[0], "Conversion failed in layout:")
	}
	if strings.Contains(lines[0], "Conversion failedin") {
		t.Errorf("space dropped after label: %q", lines[0])
	}

	colon := humanFailure("Conversion failed: invalid input", false, 60)
	if colon != "Conversion failed: invalid input" {
		t.Errorf("colon failure = %q, want %q", colon, "Conversion failed: invalid input")
	}
}

// --report keeps the JSON report on stdout; without it a conversion prints for a person.
func TestReportIsAnOptionOfEveryConversionCommand(t *testing.T) {
	for _, arguments := range [][]string{{"--report"}, {"convert", "--report"}, {"replay", "attempt", "--report"}} {
		if _, err := parseLine(arguments...); err != nil {
			t.Errorf("relatex %v: %v", arguments, err)
		}
	}
	if options, _ := parsedConvert(t, "--report", "./paper"); options["report"] != true {
		t.Errorf("--report not recorded: %v", options)
	}
	if options, _ := parsedConvert(t, "./paper"); options["report"] != nil {
		t.Errorf("a report without --report: %v", options)
	}
}

// The default output of a conversion leaves out the engine stage's per-build lines, failed ones too:
// they stay in the run report and the logs.
func TestHumanOutputSilencesTheEngineBuildLines(t *testing.T) {
	quiet, failures := engine.Quiet, engine.QuietFailures
	defer func() { engine.Quiet, engine.QuietFailures, conversionHuman = quiet, failures, nil }()
	startHuman("paper").finish()
	if !engine.Quiet || !engine.QuietFailures {
		t.Errorf("Quiet %v, QuietFailures %v", engine.Quiet, engine.QuietFailures)
	}
}
