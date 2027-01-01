package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/collectbundle"
)

func TestTheFoldersThatAPaperNames(t *testing.T) {
	folders := []string{"common", "shared", "ch1", "ch2", "26", "2026", "my figs", "data", "x"}
	for text, want := range map[string][]string{
		`\bibliography{shared/refs}`:                             {"shared/"},
		`\input{Shared/a/b.tex}`:                                 {"shared/a/"},
		`\graphicspath{{common/}}`:                               {"common/"},
		`\graphicspath{{common/v2/}}`:                            {"common/v2/"},
		`\input{common/v2/\name}`:                                {"common/v2/"},
		`\import{common/v2/}{macros}`:                            {"common/v2/"},
		`\includegraphics{common/my figs/x}`:                     {"common/", "my figs/"},
		`\def\dir{common} \input{\dir/a}`:                        {"common/"},
		`\def\dir{shared/v2} \input{\dir/x}`:                     {"shared/"},
		`\NewDocumentCommand{\s}{}{common}`:                      {"common/"},
		`\input{ch\i/text}`:                                      {"ch1/", "ch2/"},
		`\IfFileExists{ch\i/text}`:                               {"ch1/", "ch2/"},
		`\RequirePackage{a,ch\the\n{}/pkg}`:                      {"ch1/", "ch2/"},
		`\includegraphics[width=2cm]{ch#1/f}`:                    {"ch1/", "ch2/"},
		`\includegraphics{my figs/one}`:                          {"my figs/"},
		`\bibliography{a, shared/refs}`:                          {"shared/"},
		`\setmainfont[BoldFont={A-Bold}, Path=common/fonts/]{A}`: {"common/fonts/"},
		`\lstset{basicstyle={\small}, inputpath=common/src}`:     {"common/"},
		"\\lstset{basicstyle={\\small}, inputpath = common\n}":   {"common/"},
		`\tcbinputlisting{title={A}, listing file=common/a.py}`:  {"common/"},
		`\lstinputlisting[file=shared/x]{common/\name{}}`:        {"common/", "shared/"},
		`\input common/note`:                                     {"common/"},
		`\@@input common/macros`:                                 {"common/"},
		`\input"common/macros"`:                                  {"common/"},
		`\openin\stream=common/data.tex`:                         {"common/"},
		`\font\f="file:common/myfont.otf"`:                       {"common/"},
		`dofile("common/helper.lua")`:                            {"common/"},
		`dofile(dir .. '/a.lua') dir = 'common'`:                 {"common/"},
		`\input{../common/x} \input{other/file}`:                 {"common/"},
		`\item[$\bullet$] the data, \definecolor{code}{RGB}{1}`:  {},
		`\[ x/\alpha \] and $[0,1)$ with data`:                   {"x/"},
		`$26/\pi$, \frac{26/\pi}{26/7}, ch\i, {26}`:              {},
		`[2026/11/12] \copyrightyear{2026}`:                      {},
		`\input{26/talk/figs/x} 2026/talk`:                       {"2026/", "26/talk/figs/"},
		`my-common/x uncommon/x .data/x common work`:             {},
		`We talk of shared \emph{common} work, in shared/x.`:     {"common/", "shared/"},
	} {
		got := namedFolders([]byte(text), folders)
		slices.Sort(got)
		if !slices.Equal(slices.Compact(got), want) {
			t.Errorf("%s names %q, not %q", text, got, want)
		}
	}
}

// papersFolder is a paper in a folder of papers that TEXINPUTS names.
func papersFolder(t *testing.T, texinputs string) (papers string, state func() *PaperState) {
	t.Helper()
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	papers = t.TempDir()
	putFile(t, papers, "paper/main.tex", "main")
	return papers, func() *PaperState {
		read, err := ReadPaperState(Options{Input: filepath.Join(papers, "paper"), TexInputs: texinputs, Output: filepath.Join(papers, "out"),
			Records: filepath.Join(papers, "paper", ".records")})
		if err != nil {
			t.Fatal(err)
		}
		return read
	}
}

func TestWhatComesToStandInASearchFolderIsSeen(t *testing.T) {
	papers, state := papersFolder(t, "..:")
	putFile(t, papers, "shared/refs.bib", "one")
	putFile(t, papers, "shared/notes.txt", "one")
	putFile(t, papers, "common/a.sty", "one")
	putFile(t, papers, "nested/readme", "one")
	names := &collectbundle.Lookups{Paths: []string{"common/", "missing/", "nested/v2/", "paper/", "shared/"}}
	last := state().lookUp("main.tex", names, 0)
	for _, step := range []struct {
		file string
		seen bool
	}{
		{"other/refs.bib", false}, {"common/a.log", false}, {"nested/readme", false}, {"nested/v20/a.sty", false},
		{"paper/notes.tex", false}, {"paper/html/index.html", false},
		{"shared/notes.txt", true}, {"shared/refs.bst", true}, {"shared/refs.bib", true}, {"common/b/deep.sty", true},
		{"common/a.aux", true}, {"nested/v2/a.sty", true}, {"nested/v2/b.sty", true},
	} {
		time.Sleep(2 * time.Millisecond)
		putFile(t, papers, step.file, "changed")
		now := state().lookUp("main.tex", names, 0)
		if now == "" || (now != last) != step.seen {
			t.Errorf("%s: seen %v", step.file, now != last)
		}
		last = now
	}
	if state().lookUp("main.tex", names, time.Now().Add(-time.Minute).UnixNano()) != "" {
		t.Error("files that changed while LaTeX ran prove something")
	}
	if state().lookUp("main.tex", names, time.Now().Add(time.Minute).UnixNano()) != last {
		t.Error("files from before the run do not count")
	}
}

// -o ../out below a search folder: what relatex writes there is no news, what the author adds is.
func TestTheOutputsInASearchFolderAreNoNews(t *testing.T) {
	papers, state := papersFolder(t, "..:")
	out := filepath.Join(papers, "out")
	ours := func() bool { return slices.Contains(state().ours(), out) }
	if !ours() {
		t.Error("the directory that is not there yet counts")
	}
	putFile(t, out, "html/index.html", "page")
	records := &conversion{output: out, options: state().c.options}
	files := ownership{"html": {"index.html": {digestOf(filepath.Join(out, "html/index.html"))}}}
	if err := os.MkdirAll(records.outputRecords(), 0o755); err != nil {
		t.Fatal(err)
	}
	records.writeOwnedState(files, nil)
	if !ours() {
		t.Error("the directory with nothing but the page counts")
	}
	putFile(t, out, "macros.sty", "mine")
	if ours() || !slices.Contains(state().ours(), filepath.Join(out, "html")) {
		t.Errorf("with a file of the author's these are relatex's: %q", state().ours())
	}
}

// The record of a build from the stage cache names the directory it ran in, which is gone.
func TestTheTextsOfABuildThatWasTakenFromTheCache(t *testing.T) {
	probe := t.TempDir()
	c := &conversion{probe: probe, pdf: filepath.Join(probe, "external", "output", "main.pdf")}
	putFile(t, probe, "external/working/main.tex", "main")
	putFile(t, probe, "external/working/part.tex", "part")
	putFile(t, probe, "external/working/_relatex_probe/relatex.sty", "ours")
	gone := "/gone/probe/external/working"
	record := "PWD " + gone + "\nINPUT ./main.tex\nINPUT " + gone + "/part.tex\nINPUT " + gone + "/_relatex_probe/relatex.sty\n"
	putFile(t, probe, "external/output/main.fls", record)
	if texts, complete := c.textsRead(); !complete || len(texts) != 2 {
		t.Errorf("complete %v, read %q", complete, texts)
	}
	putFile(t, probe, "external/output/main.fls", record+"INPUT ./missing.tex\n")
	if _, complete := c.textsRead(); complete {
		t.Error("a file of the paper that cannot be read is passed over")
	}
}

// "work": "output" puts relatex's own directories beside the outputs. A later run to another place leaves them out of
// the paper, but not a directory of that name without a product in it.
func TestTheWorkingDirectoriesInAnOutputDirectory(t *testing.T) {
	root := t.TempDir()
	putFile(t, root, "_work/c-abc/run.json", "{}")
	putFile(t, root, "notes.txt", "mine")
	state := ownedState{Root: root}
	if places := state.places(); len(places) != 0 {
		t.Errorf("without a product %q are relatex's", places)
	}
	putFile(t, root, "_product/_stale/index.html", "page") // a failed run set the product aside
	putFile(t, root, "_product/_stale/manifest.json", listOf("index.html"))
	want := []string{filepath.Join(root, "_product"), filepath.Join(root, "_work"), filepath.Join(root, "_cache")}
	if places := state.places(); !slices.Equal(places, want) {
		t.Errorf("relatex's are %q", places)
	}
}
