package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type demacroOutput struct {
	Replaced map[string]int    `json:"replaced"`
	Removed  []string          `json:"removed"`
	Kept     map[string]string `json:"kept"`

	Switches     map[string]int    `json:"switches"`
	SwitchesKept map[string]string `json:"switchesKept"`
}

func TestDemacroOfTheArticle(t *testing.T) { demacroExample(t, false) }

func TestDemacroOfTheJournalVersion(t *testing.T) { demacroExample(t, true) }

func TestDemacroOfOneVersionOfTheArticle(t *testing.T) { demacroOneVersion(t, false) }

func TestDemacroOfOneVersionOfTheJournal(t *testing.T) { demacroOneVersion(t, true) }

// TestDemacroOneVersionFromNothing has a branch that only the numbers of an earlier run choose: the copy must build without them, and
// without the author's old paper.aux, which names a macro that is gone.
func TestDemacroOneVersionFromNothing(t *testing.T) {
	text := demacroSmall(t, "\\newif\\ifdraft\\drafttrue\n\\newcommand{\\oldtag}{}\n\\begin{document}\n\\makeatletter\nX\\label{foo}\n"+
		"\\ifdefined\\r@foo\\r@foo\\else first\\fi\n\\ifdraft yes\\else no\\fi\n", map[string]string{"paper.aux": "\\oldtag\n"})
	if text != "" && (!strings.Contains(text, `\ifdefined\r@foo`) || strings.Contains(text, `\ifdraft`) || strings.Contains(text, `\oldtag`)) {
		t.Errorf("the copy reads\n%s", text)
	}
}

// TestDemacroOfAMacroInTheContents: the original's paper.toc, from which the first version starts, names a macro that is gone.
func TestDemacroOfAMacroInTheContents(t *testing.T) {
	text := demacroSmall(t, "\\DeclareRobustCommand{\\hard}{\\textsc{np}}\n\\begin{document}\n\\tableofcontents\n\\section{On \\hard{} problems}\nX\n", map[string]string{})
	if text != "" && (strings.Contains(text, `\hard`) || !strings.Contains(text, `\section{On \textsc{np}{} problems}`)) {
		t.Errorf("the copy reads\n%s", text)
	}
}

// TestDemacroLeavesOutWhatThePaperDoesNotRead: an old chapter that names a macro is not in the copy, with its folder; data that is no TeX is.
func TestDemacroLeavesOutWhatThePaperDoesNotRead(t *testing.T) {
	paper := t.TempDir()
	text := demacroSmallIn(t, paper, "\\newcommand{\\word}{yes}\n\\begin{document}\n\\word\\input{part}\n",
		map[string]string{"part.tex": "\\word\n", "old/part.tex": "\\word\n", "data/x.txt": "1\n"}, func(copied string) {
			for name, there := range map[string]bool{"part.tex": true, "old": false, "data/x.txt": true} {
				if _, err := os.Stat(filepath.Join(copied, name)); (err == nil) != there {
					t.Errorf("%s: in the copy: %v, want %v", name, err == nil, there)
				}
			}
		})
	if text != "" && strings.Contains(text, `\word`) {
		t.Errorf("the copy reads\n%s", text)
	}
	if _, err := os.Stat(filepath.Join(paper, "old/part.tex")); text != "" && err != nil {
		t.Error("the paper itself lost a file")
	}
}

// TestDemacroKeepsAFileThatIsOnlyLookedFor: the text asks whether a file is there and does not read it.
func TestDemacroKeepsAFileThatIsOnlyLookedFor(t *testing.T) {
	demacroSmallIn(t, t.TempDir(), "\\begin{document}\n\\directlua{local f = io.open('flag.tex') tex.print(f and 'there' or 'gone')}\n",
		map[string]string{"flag.tex": "x\n"}, func(copied string) {
			if _, err := os.Stat(filepath.Join(copied, "flag.tex")); err != nil {
				t.Error("flag.tex is not in the copy")
			}
		})
}

// TestDemacroOfAMacroWithADefinitionForBookmarks: LaTeX says where each definition is used.
func TestDemacroOfAMacroWithADefinitionForBookmarks(t *testing.T) {
	text := demacroSmall(t, "\\usepackage{hyperref}\n\\NewDocumentCommand{\\point}{={label}o}{\\par--}\n\\DeclareRobustCommand{\\hard}[1]{\\textsc{#1}}\n\\pdfstringdefDisableCommands{\\def\\hard#1{#1!}}\n"+
		"\\begin{document}\n\\section{On \\hard{np}\nproblems}\nIt is \\hard{x},\n\\emph{and \\hard{y}\nagain}.\n\\point \\hard{z}\n", map[string]string{})
	if text != "" && (!strings.Contains(text, "\\section{On \\hard{np}") || !strings.Contains(text, `It is \textsc{x},`) || !strings.Contains(text, `\emph{and \textsc{y}`) || !strings.Contains(text, `\point \textsc{z}`) ||
		!strings.Contains(text, `\DeclareRobustCommand{\hard}`)) {
		t.Errorf("the copy reads\n%s", text)
	}
}

// TestDemacroOneVersionThatCannotBeReadAgain reads a file by a number in the preamble, which a run from nothing has not.
func TestDemacroOneVersionThatCannotBeReadAgain(t *testing.T) {
	text := demacroSmall(t, "\\usepackage{refcount}\n\\makeatletter\n\\AtBeginDocument{\\ifdefined\\r@x\\input{data-\\getrefnumber{x}.tex}\\fi}\n\\makeatother\n"+
		"\\begin{document}\n\\refstepcounter{section}\\label{x}Hello\n", map[string]string{"data-1.tex": "\\relax\n"})
	if text != "" && !strings.Contains(text, `\ifdefined\r@x`) {
		t.Errorf("the copy reads\n%s", text)
	}
}

// demacroSmall is a small paper in one version and without macros; "" in the process that only starts the test.
func demacroSmall(t *testing.T, body string, beside map[string]string) string {
	t.Helper()
	return demacroSmallIn(t, t.TempDir(), body, beside, func(string) {})
}

// demacroSmallIn writes the paper to a folder and looks at the copy.
func demacroSmallIn(t *testing.T, paper, body string, beside map[string]string, look func(copied string)) string {
	t.Helper()
	if !inCleanProcess(t) {
		return ""
	}
	beside["paper.tex"] = "\\documentclass{article}\n" + body + "\\end{document}\n"
	for name, text := range beside {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(paper, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(paper, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copied := filepath.Join(t.TempDir(), "copy")
	var out bytes.Buffer
	if status := Run(repositoryRoot(t), []string{"demacro", filepath.Join(paper, "paper.tex"), "--output", copied, "--one-version"}, &out, os.Stderr); status != 0 {
		t.Fatalf("status %d: %s", status, out.String())
	}
	if _, err := os.Stat(filepath.Join(copied, "paper.aux")); err == nil {
		t.Error("an old paper.aux is in the copy")
	}
	look(copied)
	text, err := os.ReadFile(filepath.Join(copied, "paper.tex"))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// demacroOneVersion leaves nothing of the other version, and of the switches that choose.
func demacroOneVersion(t *testing.T, journal bool) {
	t.Helper()
	if !inCleanProcess(t) {
		return
	}
	copied := filepath.Join(t.TempDir(), "copy")
	var out bytes.Buffer
	words := []string{"demacro", filepath.Join(macrosExample(t, journal), "paper.tex"), "--output", copied, "--json", "--one-version"}
	if status := Run(repositoryRoot(t), words, &out, os.Stderr); status != 0 {
		t.Fatalf("status %d: %s", status, out.String())
	}
	var report demacroOutput
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if len(report.Switches) != 2 || len(report.SwitchesKept) != 0 {
		t.Errorf("decided %v, kept %v", report.Switches, report.SwitchesKept)
	}
	for _, name := range []string{"ANN", "RegVer", "DCGVer", "BibLatexMode", "hrefX"} {
		if report.Kept[name] != "" {
			t.Errorf("\\%s stays: %s", name, report.Kept[name])
		}
	}
	text := readPaper(t, copied)
	this, other := `\documentclass[11pt]{article}`, `{minijnl}`
	if journal {
		this, other = `\documentclass[lineno]{minijnl}`, `{article}`
	}
	if !strings.Contains(text, this) || strings.Contains(text, other) || strings.Contains(text, `\undefined`) || strings.Contains(text, "{}{}") {
		t.Errorf("the copy reads\n%s", text)
	}
}

// demacroExample writes a version of the example without its simple macros; the command itself compares the PDFs.
func demacroExample(t *testing.T, journal bool) {
	t.Helper()
	if !inCleanProcess(t) {
		return
	}
	paper := macrosExample(t, journal)
	before := readPaper(t, paper)
	copied := filepath.Join(t.TempDir(), "copy")
	var out bytes.Buffer
	words := []string{"demacro", filepath.Join(paper, "paper.tex"), "--output", copied, "--json"}
	if status := Run(repositoryRoot(t), words, &out, os.Stderr); status != 0 {
		t.Fatalf("status %d: %s", status, out.String())
	}
	var report demacroOutput
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	for name, places := range map[string]int{"dmY": 5, "HLink": 3, "emphi": 2, "emphic": 1, "eps": 2} {
		if report.Replaced[name] != places {
			t.Errorf("\\%s replaced in %d places, want %d", name, report.Replaced[name], places)
		}
	}
	for _, name := range []string{"RegVer", "hrefX", "SaveContent", "defrefY"} {
		if report.Kept[name] == "" {
			t.Errorf("\\%s does not stay", name)
		}
	}
	if !strings.Contains(strings.Join(report.Removed, " "), "dsmY") {
		t.Errorf("removed %v", report.Removed)
	}
	text := readPaper(t, copied)
	if !strings.Contains(text, `The \textcolor{blue25emph}{\textbf{\emph{ball}}}\index{ball} of radius $r$ is $\mathbf{b}\mleft(p,r\mright)`) ||
		!strings.Contains(text, `% We use \NN search, see \secref{old}.`) || strings.Contains(text, `\newcommand{\dmY}`) {
		t.Errorf("the copy reads\n%s", text)
	}
	if readPaper(t, paper) != before {
		t.Error("the paper was changed")
	}
	out.Reset()
	if status := Run(repositoryRoot(t), words, &out, os.Stderr); status == 0 {
		t.Error("an output directory that exists is written again")
	}
}

func readPaper(t *testing.T, directory string) string {
	t.Helper()
	var text strings.Builder
	for _, name := range []string{"paper.tex", "prefix.tex"} {
		data, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		text.Write(data)
	}
	return text.String()
}

func TestSearchInCopy(t *testing.T) {
	paper := realpath(t.TempDir())
	for search, want := range map[string]string{"": "", "./:": ".:", paper + ":/else//:": ".:/else//:", ".:": ".:", "/else": "/else"} {
		if got := searchInCopy(search, paper); got != want {
			t.Errorf("%q gives %q, want %q", search, got, want)
		}
	}
	for _, search := range []string{"./shared:", ".//:", paper + "/styles//:"} {
		if !fails(func() { searchInCopy(search, paper) }) {
			t.Errorf("%q is taken", search)
		}
	}
}

func fails(run func()) (failed bool) {
	defer func() { failed = recover() != nil }()
	run()
	return false
}

// TestDemacroWritesOnlyToANewDirectory refuses the paper's own folder by any name, and every place inside it.
func TestDemacroWritesOnlyToANewDirectory(t *testing.T) {
	directory := t.TempDir()
	paper := filepath.Join(directory, "paper")
	source := "\\documentclass{article}\\begin{document}x\\end{document}\n"
	if err := os.Mkdir(paper, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paper, "paper.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(paper, filepath.Join(directory, "link")); err != nil {
		t.Skip(err)
	}
	for _, output := range []string{paper, directory + "/missing/../paper", directory + "/link", directory + "/link/new", paper + "/new", directory + "/missing/new"} {
		var out bytes.Buffer
		if status := Run(repositoryRoot(t), []string{"demacro", paper, "--output", output}, &out, os.Stderr); status == 0 {
			t.Errorf("%s is written to", output)
		}
	}
	entries, err := os.ReadDir(paper)
	text, unread := os.ReadFile(filepath.Join(paper, "paper.tex"))
	if err != nil || unread != nil || len(entries) != 1 || string(text) != source {
		t.Errorf("the paper was changed: %v %v %v", entries, err, unread)
	}
}
