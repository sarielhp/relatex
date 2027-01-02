package macroreport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Truth is what TeX said at \begin{document} (the JSON extensions/macros/relatex-macros.lua writes).
type Truth struct {
	// Paper are the names whose meaning changed while a file of the paper was read.
	Paper map[string]struct {
		Files    []string `json:"files"`
		Hides    bool     `json:"hides"` // the TeX tree had defined it before
		Replaced string   `json:"replaced,omitempty"`
	} `json:"paper"`
	// Names are the meanings of the names asked for.
	Names map[string]Meaning `json:"names"`
	// Known are all the names that have a meaning.
	Known []string `json:"known"`
	// Reads are how many arguments the commands the source uses read.
	Reads map[string]int `json:"reads,omitempty"`

	known map[string]bool
}

// Meaning is one control sequence as TeX has it.
type Meaning struct {
	Cmd     string `json:"cmd"`
	True    *bool  `json:"true,omitempty"` // of a conditional made by \newif
	Meaning string `json:"meaning,omitempty"`
}

// ReadTruth reads the file TeX wrote.
func ReadTruth(path string) (Truth, error) {
	var truth Truth
	data, err := os.ReadFile(path)
	if err != nil {
		return truth, fmt.Errorf("reading what TeX wrote: %w", err)
	}
	if err := json.Unmarshal(data, &truth); err != nil {
		return truth, fmt.Errorf("reading what TeX wrote: %w", err)
	}
	truth.known = make(map[string]bool, len(truth.Known))
	for _, name := range truth.Known {
		truth.known[name] = true
	}
	return truth, nil
}

// RecordedFiles are the files under source that the run read, relative to it, from its .fls recorder file.
func RecordedFiles(recorder, source, working string) (files []string, tree map[string]string) {
	data, err := os.ReadFile(recorder)
	if err != nil {
		return nil, nil
	}
	tree = map[string]string{}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		path, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "INPUT ")
		if !ok {
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(working, path)
		}
		relative, err := filepath.Rel(source, path)
		if err != nil || !filepath.IsLocal(relative) {
			tree[filepath.Base(path)] = path
			continue
		}
		if seen[relative] || strings.HasPrefix(relative, "_relatex") {
			continue
		}
		seen[relative] = true
		files = append(files, filepath.ToSlash(relative))
	}
	return files, tree
}

// Names are the names to ask TeX about: every one the source defines or tests. The reading before the TeX run needs
// no conditionals but the primitive ones.
func Names(project Project) []string {
	s := newScanner(&project, nil)
	s.scan()
	var names []string
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && !seen[name] && !strings.ContainsAny(name, "\n\r") {
			seen[name] = true
			names = append(names, name)
		}
	}
	for _, d := range s.defs {
		name := strings.TrimPrefix(d.Name, "env:")
		if toggle, ok := strings.CutPrefix(name, "toggle:"); ok {
			add("etb@tgl@" + toggle)
			name = "if" + toggle
		}
		add(name)
		if strings.HasPrefix(d.Name, "env:") {
			add("end" + name)
		}
		if d.form == formLet && len(d.code) > 0 && d.code[0].kind == command {
			add(d.code[0].text)
		}
	}
	for name := range s.tested {
		add(name)
	}
	add(xspaceExceptions)
	for _, use := range s.uses { // \ifLuaTeX is a conditional of a package
		if strings.HasPrefix(use.Name, "if") {
			add(use.Name)
		}
	}
	return names
}

// Commands are the commands the source uses, which TeX is asked about when macros are to be written out.
func Commands(project Project) []string {
	s := newScanner(&project, nil)
	s.scan()
	names := map[string]bool{}
	for _, use := range s.uses {
		if use.to > 0 && !strings.ContainsAny(use.Name, "\n\r") {
			names[use.Name] = true
		}
	}
	return sorted(names)
}

// Read is the report on a paper: its source read again with what TeX knows.
func Read(project Project, truth Truth) Report {
	return analyze(scanProject(&project, truth), truth)
}

// scanProject is the source read with the conditionals TeX knows.
func scanProject(project *Project, truth Truth) *scanner {
	var conditionals []string
	for name, meaning := range truth.Names {
		if meaning.Cmd == "if_test" {
			conditionals = append(conditionals, name)
		}
	}
	s := newScanner(project, conditionals)
	s.scan()
	return s
}
