package synctexout

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const attemptRoot = "/home/someone/.cache/relatex/p/3aae49cb/w/c-2f4dep/layers/02-engine/source-probe-20261223-1808470-1gtjyh9/external"

// wrapped breaks each line at 79 characters, as TeX writes its log.
func wrapped(text string) string {
	var out strings.Builder
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		for len(line) > 79 {
			out.WriteString(line[:79] + "\n")
			line = line[79:]
		}
		out.WriteString(line + "\n")
	}
	return out.String()
}

func plain(raw, folder string) string {
	return string(PlainLog([]byte(raw), attemptRoot+"/working"+folder, attemptRoot+"/working", attemptRoot+"/output"))
}

func TestPlainLogNamesThePapersFilesAndMarksItsOwnLines(t *testing.T) {
	raw := wrapped("This is LuaHBTeX, Version 1.24.0 (TeX Live 2026)\n" +
		"**" + attemptRoot + "/output/inject.tex\n" +
		"(" + attemptRoot + "/output/inject.tex\n" +
		"LaTeX2e <2026-11-01>\n" +
		"Inserting `relatex.preamble' in `pre_linebreak_filter'. (./paper.tex (/texmf-dist/article.cls)\n" +
		") (" + attemptRoot + "/working/_relatex_probe/relatex-external.sty\n" +
		"Package: relatex-external 2026/10/15 External evidence (area: every document)\n\n" +
		"(" + attemptRoot + "/working/_relatex_probe/relatex.sty) ) (/texmf-dist/backend.def)\n" +
		"(" + attemptRoot + "/output/paper.aux)\n" +
		"Lua-only attribute relatex.text_script = 48\n" +
		"Overfull \\hbox (99.60316pt too wide) in paragraph at lines 18--18\n" +
		"[]\\TU/lmr/m/n/8 A note (with an open one\n []\n\n" +
		"[1]))\n")
	want := "This is LuaHBTeX, Version 1.24.0 (TeX Live 2026)\n" +
		"relatex: **inject.tex\n" +
		"relatex: (inject.tex\n" +
		"LaTeX2e <2026-11-01>\n" +
		"relatex: Inserting `relatex.preamble' in `pre_linebreak_filter'.\n" +
		"(./paper.tex (/texmf-dist/article.cls)\n" +
		")\n" +
		"relatex: (_relatex_probe/relatex-external.sty\n" +
		"relatex: Package: relatex-external 2026/10/15 External evidence (area: every document)\n" +
		"relatex: \n" +
		"relatex: (_relatex_probe/relatex.sty) )\n" +
		"(/texmf-dist/backend.def)\n" +
		"(./paper.aux)\n" +
		"relatex: Lua-only attribute relatex.text_script = 48\n" +
		"Overfull \\hbox (99.60316pt too wide) in paragraph at lines 18--18\n" +
		"[]\\TU/lmr/m/n/8 A note (with an open one\n []\n\n" +
		"[1]))\n"
	if got := plain(raw, ""); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

// Nothing of the paper's is ever marked: a block that does not close, or that holds a box warning or a
// file of the paper, stays as it is, and a paper about relatex keeps its own text.
func TestPlainLogMarksNothingOfThePaper(t *testing.T) {
	probe := "(" + attemptRoot + "/working/_relatex_probe/relatex-x.sty"
	for name, raw := range map[string]string{
		"unclosed": probe + "\nOverfull \\hbox (1.0pt too wide) in paragraph at lines 1--2\n",
		"warning":  probe + "\nOverfull \\hbox (1.0pt too wide) in paragraph at lines 1--2\n[]\n)\n",
		"file":     probe + " (./paper.tex)\nOverfull \\hbox (1.0pt too wide) in paragraph at lines 1--2\n)\n",
	} {
		if got := plain(wrapped(raw), ""); strings.Contains(got, LogPrefix) || !strings.Contains(got, "\nOverfull \\hbox (1.0pt") {
			t.Errorf("%s: %s", name, got)
		}
	}
	text := "[]\\TU/lmr/m/n/10 The attribute relatex.flow.math and Package relatex are de-\n"
	if got := plain(text, ""); got != text {
		t.Errorf("the paper's own words changed: %q", got)
	}
}

func TestPlainLogKeepsAWrappedLineOfThePaperAsTeXBrokeIt(t *testing.T) {
	raw := wrapped("(/texmf-dist/"+strings.Repeat("a", 90)+".sty)\n") + strings.Repeat("x", 79) + "\nOverfull \\hbox (2.0pt too wide) detected at line 9\n"
	if got := plain(raw, ""); got != raw {
		t.Fatalf("got %q\nwant %q", got, raw)
	}
	inFolder := "(" + attemptRoot + "/working/sub/part.tex) (" + attemptRoot + "/working/styles/own.sty)\n"
	if got := plain(wrapped(inFolder), "/sub"); got != "(./part.tex) (../styles/own.sty)\n" {
		t.Fatalf("a main file in a folder: %q", got)
	}
}

// writeAttempt lays out an attempt's instrumented build; the recorder names it at attemptRoot, as a
// build restored from a cache does.
func writeAttempt(t *testing.T, files map[string]string) string {
	t.Helper()
	attempt := t.TempDir()
	probe := filepath.Join(attempt, "layers", "02-engine", "source-probe-1")
	for name, text := range files {
		path := filepath.Join(probe, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return attempt
}

func attemptFiles() map[string]string {
	return map[string]string{
		"input/files/paper.tex": "a\nb\n", "external/working/paper.tex": "a\nb\n",
		"input/files/sub/part.tex": "caf\xe9\n", "external/working/sub/part.tex": "café\n",
		"input/files/refs.bib": "@book{x}\n", "input/files/unused.bib": "@book{y}\n", "input/files/notread.tex": "n\n",
		"input/files/plot.eps": "%!PS\n", "input/files/plot-eps-converted-to.pdf": "%PDF", "external/working/plot-eps-converted-to.pdf": "%PDF",
		"external/working/plot.eps": "%!PS\n", "external/working/refs.bib": "@book{x}\n",
		"external/output/paper.log": "This is LuaHBTeX, Version 1.24.0 (TeX Live 2026)  (format=lualatex)\n(./paper.tex)\n",
		"external/output/paper.aux": "\\bibstyle{plain}\n\\bibdata{refs}\n", "external/output/paper.bbl": "typeset",
		"external/output/inject.tex":        "\\RequirePackage[fontenc,inputenc]{relatex-compat}\n\\input{paper.tex}\n",
		"external/output/pass-1-stage.json": `{"timeout": true}`, "external/output/pass-2-stage.json": `{"timeout": false}`,
		"external/output/paper.fls": "PWD " + attemptRoot + "/working\nINPUT ./paper.tex\nINPUT sub/part.tex\nINPUT ./plot-eps-converted-to.pdf\n" +
			"INPUT " + attemptRoot + "/working/_relatex_probe/relatex.sty\nINPUT /texmf-dist/article.cls\nINPUT " + attemptRoot + "/output/paper.aux\n",
	}
}

func readAttempt(t *testing.T, files map[string]string) *EngineLog {
	t.Helper()
	return ReadEngineLog(writeAttempt(t, files), "/papers/one", func(path string) bool { return path != "plot-eps-converted-to.pdf" })
}

func names(log *EngineLog) []string { return sortedNames(log.Sources) }

func TestReadEngineLogNamesTheSourcesTheBuildRead(t *testing.T) {
	log := readAttempt(t, attemptFiles())
	if log == nil {
		t.Fatal("no log")
	}
	if want := []string{"paper.tex", "plot.eps", "refs.bib", "sub/part.tex"}; !reflect.DeepEqual(names(log), want) {
		t.Errorf("sources %v, want %v", names(log), want)
	}
	if log.Sources["sub/part.tex"] != hexSum([]byte("caf\xe9\n")) {
		t.Error("a re-encoded source keeps the digest of the author's file")
	}
	if !log.MapsToSources || log.Main != "paper.tex" || log.EngineVersion != "LuaHBTeX 1.24.0 (TeX Live 2026)" || log.Tagged {
		t.Errorf("read %+v", log)
	}
	if !reflect.DeepEqual(log.Adaptations, []string{"fontenc", "inputenc"}) {
		t.Errorf("adaptations %v", log.Adaptations)
	}
}

func TestReadEngineLogTakesTheAuthorsOwnBibliography(t *testing.T) {
	files := attemptFiles()
	files["input/files/paper.bbl"], files["external/working/paper.bbl"] = "typeset", "typeset"
	if log := readAttempt(t, files); log.Sources["paper.bbl"] == "" || log.Sources["refs.bib"] != "" {
		t.Errorf("sources %v", names(log))
	}
}

func TestReadEngineLogSaysWhenLinesMoved(t *testing.T) {
	files := attemptFiles()
	files["external/working/sub/part.tex"] = "one\nmore\n"
	if log := readAttempt(t, files); log.MapsToSources {
		t.Error("a copy with other lines does not map to the source")
	}
}

func TestReadEngineLogRefusesALogCutOff(t *testing.T) {
	files := attemptFiles()
	files["external/output/pass-2-stage.json"] = `{"timeout": true}`
	if log := readAttempt(t, files); log != nil {
		t.Error("the last pass was stopped by its time limit")
	}
	delete(files, "external/output/paper.log")
	if log := readAttempt(t, files); log != nil {
		t.Error("there is no log")
	}
	if ReadEngineLog(t.TempDir(), "/papers/one", nil) != nil {
		t.Error("there is no build")
	}
}

func TestWriteLogReplacesBothFilesAndMakesTheDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "build", "relatex", "paper.log")
	for _, text := range []string{"first", "second"} {
		if err := WriteLog(path, []byte(text), []byte("{}")); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != text {
			t.Fatalf("log %q, %v", data, err)
		}
	}
	log, _ := os.Stat(path)
	manifest, err := os.Stat(path + ".json")
	if err != nil || manifest.ModTime().Before(log.ModTime()) {
		t.Fatal("the manifest comes after its log")
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 2 {
		t.Fatalf("left %v", entries)
	}
}
