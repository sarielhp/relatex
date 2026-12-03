package bibclean

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// raceBib exercises macros, a cross-referenced parent and a nested brace group that the parser
// must keep balanced.
const raceBib = `
@string{conf = "Proc. " # "{ACM}"}
@proceedings{parent,
  title = {Proceedings},
  year = 2024,
}
@inproceedings{child,
  author = {Ada {Lovelace}},
  title = {A {Nested} Study},
  booktitle = conf,
  crossref = {parent},
  year = 2024,
}
`

func TestConcurrentCleanInputs(t *testing.T) {
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			out, report, err := CleanInputs([]Input{{Name: "race.bib", Data: raceBib}}, Options{Keys: []string{"child"}})
			if err != nil {
				t.Errorf("CleanInputs: %v", err)
				return
			}
			if report.Converted < 2 {
				t.Errorf("converted = %d, want at least the child and its parent", report.Converted)
			}
			if !strings.Contains(out, "@inproceedings{child,") || !strings.Contains(out, "@proceedings{parent,") {
				t.Errorf("cleaned output lost an entry:\n%s", out)
			}
			if !strings.Contains(out, "Nested") {
				t.Errorf("cleaned output lost the nested brace group:\n%s", out)
			}
		})
	}
	wait.Wait()
}

func TestConcurrentMalformedInputsFailCleanly(t *testing.T) {
	malformed := []Input{{Name: "broken.bib", Data: "@article{k, title = {unterminated"}}
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			out, report, err := CleanInputs(malformed, Options{All: true})
			if err == nil {
				t.Errorf("truncated input returned no error: out=%q report=%+v", out, report)
			}
		})
	}
	wait.Wait()
}

func TestMalformedAndEdgeInputs(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		wantErr bool
		want    string
	}{
		{name: "empty", data: ""},
		{name: "comment with nested braces", data: "@comment{ignored {and {deeper}}}", want: ""},
		{name: "nested braces", data: "@article{k, title = {A {B {C}} D}, year = 2020}", want: "@article{k,"},
		{name: "unclosed value", data: "@article{k, title = {unclosed", wantErr: true},
		{name: "unclosed entry", data: "@article{k, title = {ok}", wantErr: true},
		{name: "missing type", data: "@{k}", wantErr: true},
		{name: "truncated string", data: "@string{x = \"unclosed", wantErr: true},
		{name: "unterminated comment directive", data: "@comment{open", wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, report, err := CleanInputs([]Input{{Name: "case.bib", Data: c.data}}, Options{All: true})
			if (err != nil) != c.wantErr {
				t.Fatalf("error = %v, want error %v", err, c.wantErr)
			}
			if c.wantErr {
				return
			}
			if c.want != "" && !strings.Contains(out, c.want) {
				t.Errorf("output %q missing %q", out, c.want)
			}
			if report.Converted < 0 || len(report.Entries) < report.Converted {
				t.Errorf("inconsistent report: %+v", report)
			}
		})
	}
}

func TestCleanFilesReportsMissingPath(t *testing.T) {
	_, _, err := CleanFiles([]string{filepath.Join(t.TempDir(), "absent.bib")}, Options{All: true})
	if err == nil {
		t.Fatal("CleanFiles accepted a missing path")
	}
	if !strings.Contains(err.Error(), "absent.bib") {
		t.Errorf("error does not name the path: %v", err)
	}
}
