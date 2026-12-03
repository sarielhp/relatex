package a11ylint

import (
	"strings"
	"testing"
)

// A table hint keyed by a defined label or a caption number is quiet; an unreadable one, or one
// keyed by a label the paper does not define, is an item (decision 131).
func TestTableHintItems(t *testing.T) {
	paper := hintPaper(t, "%% relatex tables:\n"+
		"%%   tab:a = \"header_rows=1\"\n"+
		"%%   A.1 = \"header_columns=1\"\n"+
		"%%   tab:missing = \"header_rows=1\"\n"+
		"%%   tab:b = \"rows=1\"\n"+
		"\\begin{table}\\caption{x}\\label{tab:a}\\label{tab:b}\\end{table}\n")
	items := Lint(paper, Options{Root: testRepoRoot})
	if hintOf(t, items, `"tab:a"`) != nil || hintOf(t, items, `"A.1"`) != nil {
		t.Error("a valid table hint was flagged")
	}
	if hintOf(t, items, `table hint for "tab:missing", neither a label`) == nil {
		t.Error("no item for a key naming no label")
	}
	if hintOf(t, items, `table hint for "tab:b" cannot be read`) == nil {
		t.Error("no item for an unreadable table hint")
	}
	if hintOf(t, items, "unknown hint section") != nil {
		t.Error("tables is a known section")
	}
}

func TestHeaderDeclarationSuppressesPatchOnlyForItsTable(t *testing.T) {
	for _, fromJSON := range []bool{false, true} {
		source := exportSource
		paper := hintPaper(t, source)
		if fromJSON {
			paper.Directory = writeTree(t, map[string]string{"relatex/hints.json": `{"tables":{"tab:pets":{"header_rows":2}}}`})
		} else {
			paper = hintPaper(t, source+"\n%% relatex tables: tab:pets = \"header_rows=2\"\n")
		}
		if item := only(t, Lint(paper, Options{Root: testRepoRoot}), "table"); item.Line != 4 {
			t.Errorf("source hint (JSON %v) suppressed the wrong table: %+v", fromJSON, item)
		}
		paper.SourceMap = exportWords()
		paper = paper.WithExport(exportReport(), exportDocument())
		for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
			if item.Kind == "table" && item.Line == 12 && (item.Suggestion != "" || strings.Contains(item.Fix, `\hline`)) {
				t.Errorf("old export proposed a rule inside a declared header: %+v", item)
			}
		}
	}
}

func TestZeroHeaderCountsKeepSourceFinding(t *testing.T) {
	for _, hint := range []string{"header_columns=0", "header_rows=0 header_columns=0", "header_rows=0 header_columns=1"} {
		paper := hintPaper(t, exportSource+"\n%% relatex tables: tab:pets = \""+hint+"\"\n")
		found := false
		for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
			found = found || item.Kind == "table" && item.Line == 12
		}
		if found == strings.Contains(hint, "=1") {
			t.Errorf("%s: table finding present = %t", hint, found)
		}
	}
}
