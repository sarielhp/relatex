package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/macroreport"
)

// macrosExample is test/demacro/two-versions copied, its first line switched to the journal version when asked.
func macrosExample(t *testing.T, journal bool) string {
	t.Helper()
	example := filepath.Join(repositoryRoot(t), "test", "demacro", "two-versions")
	if _, err := os.Stat(example); os.IsNotExist(err) {
		t.Skip("the public copy has no such example")
	}
	paper := t.TempDir()
	if err := os.CopyFS(paper, os.DirFS(example)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(paper, "expected")); err != nil {
		t.Fatal(err)
	}
	if !journal {
		return paper
	}
	main := filepath.Join(paper, "paper.tex")
	data, err := os.ReadFile(main)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, []byte(strings.TrimPrefix(string(data), "%")), 0o644); err != nil {
		t.Fatal(err)
	}
	return paper
}

type macrosOutput struct {
	Summary macroreport.Summary `json:"summary"`
	macroreport.Report
}

func macrosJSON(t *testing.T, paper string) macrosOutput {
	t.Helper()
	var out bytes.Buffer
	if status := Run(repositoryRoot(t), []string{"macros", filepath.Join(paper, "paper.tex"), "--json"}, &out, os.Stderr); status != 0 {
		t.Fatalf("status %d: %s", status, out.String())
	}
	return decodeMacros(t, out.Bytes())
}

func decodeMacros(t *testing.T, data []byte) macrosOutput {
	t.Helper()
	var report macrosOutput
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	return report
}

// selected are the names of the macros of the paper's own files that in accepts, sorted.
func selected(report macrosOutput, in func(macroreport.Macro) bool) []string {
	var names []string
	for _, m := range report.Macros {
		if !m.Style && in(m) {
			names = append(names, m.Name)
		}
	}
	slices.Sort(names)
	return names
}

func macroNamed(t *testing.T, report macrosOutput, name string) macroreport.Macro {
	t.Helper()
	for _, m := range report.Macros {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no macro %s", name)
	return macroreport.Macro{}
}

// TestMacrosOfTheTwoVersions checks both versions of the example against what its source holds, counted by hand.
func TestMacrosOfTheTwoVersions(t *testing.T) {
	if !inCleanProcess(t) {
		return
	}
	unused := []string{"BibTexMode", "NN", "claim", "dsmY", "reals", "secref"}
	for _, journal := range []bool{false, true} {
		report := macrosJSON(t, macrosExample(t, journal))
		if got := selected(report, func(m macroreport.Macro) bool { return m.Unused }); !slices.Equal(got, unused) {
			t.Errorf("journal %t: unused %q, want %q", journal, got, unused)
		}
		replaced := selected(report, func(m macroreport.Macro) bool { return m.Hides && !m.Setting && m.Inside == "" })
		if want := []string{"P", "Re", "th"}; !slices.Equal(replaced, want) {
			t.Errorf("journal %t: replaces %q, want %q", journal, replaced, want)
		}
		ahead := selected(report, func(m macroreport.Macro) bool { return m.Grade == "reads ahead" })
		if want := []string{"ANN", "DiskANN", "NN", "th"}; !slices.Equal(ahead, want) {
			t.Errorf("journal %t: reads ahead %q, want %q", journal, ahead, want)
		}
		checkExampleUses(t, report)
		checkExampleVersion(t, report, journal)
	}
}

// checkExampleUses compares uses counted by hand: in the text, and in other macros' bodies.
func checkExampleUses(t *testing.T, report macrosOutput) {
	t.Helper()
	for name, want := range map[string][2]int{"dmY": {5, 0}, "P": {3, 0}, "Re": {2, 1}, "ANN": {1, 0}, "DiskANN": {2, 0},
		"NN": {0, 0}, "DCGVer": {8, 1}, "pth": {1, 4}, "LemmaWalkBody": {2, 0}, "Term": {0, 3}, "HLink": {0, 4}} {
		m := macroNamed(t, report, name)
		if got := [2]int{m.TextUses, m.MacroUses}; got != want {
			t.Errorf("\\%s used %v, want %v", name, got, want)
		}
	}
	for name, grade := range map[string]string{"defrefY": "assigns", "SaveContent": "defines", "figurelab": "assigns", "dmY": "plain"} {
		if got := macroNamed(t, report, name).Grade; got != grade {
			t.Errorf("\\%s is %s, want %s", name, got, grade)
		}
	}
}

// checkExampleVersion checks what differs between the versions: the definition in force and the switches.
func checkExampleVersion(t *testing.T, report macrosOutput, journal bool) {
	t.Helper()
	line, dcg, style := 93, "not defined", 0
	if journal {
		line, dcg, style = 96, "defined", 18
	}
	href := macroNamed(t, report, "hrefX")
	if href.Line != line || !href.Switched {
		t.Errorf("journal %t: \\hrefX in force at line %d (switched %t), want %d", journal, href.Line, href.Switched, line)
	}
	index := slices.IndexFunc(report.Switches, func(s macroreport.Switch) bool { return s.Name == "DCG" })
	if index < 0 || report.Switches[index].Value != dcg {
		t.Errorf("journal %t: switches %v, want \\DCG %s", journal, report.Switches, dcg)
	}
	if report.Summary.Style != style {
		t.Errorf("journal %t: %d macros in style files, want %d", journal, report.Summary.Style, style)
	}
}
