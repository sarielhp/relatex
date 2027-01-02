package macroreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// cleaned writes a one-file paper out again; TeX knows every command it names, and how many arguments some read.
func cleaned(t *testing.T, preamble, text string) (string, Rewritten) {
	t.Helper()
	return cleanedKeeping(t, preamble, text, nil)
}

func cleanedKeeping(t *testing.T, preamble, text string, keep map[string]string) (string, Rewritten) {
	t.Helper()
	source := preamble + "\\begin{document}\n" + text + "\\end{document}\n"
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "paper.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	truth := Truth{known: map[string]bool{"mathaccentV": true}, Reads: map[string]int{"frac": 2, "emph": 1, "textcolor": 2}}
	for _, token := range lex(source, true, nil) {
		truth.known[token.text] = true
	}
	project := Project{Directory: directory, Main: "paper.tex"}
	// LaTeX says of every name the paper defines that a file of the paper did.
	entries := map[string]any{}
	for _, name := range Names(project) {
		entries[name] = map[string]any{"files": []string{"paper.tex"}}
	}
	data, err := json.Marshal(map[string]any{"paper": entries})
	if err == nil {
		err = json.Unmarshal(data, &truth)
	}
	if err != nil {
		t.Fatal(err)
	}
	result := Clean(project, truth, keep)
	written := result.Files["paper.tex"]
	if written == "" {
		written = source
	}
	before, after, _ := strings.Cut(written, "\\begin{document}\n")
	return before + "|" + strings.TrimSuffix(after, "\\end{document}\n"), result
}

func TestCleanWritesTheTokensTeXHad(t *testing.T) {
	for _, c := range []struct{ name, preamble, text, want string }{
		{"a symbol", `\newcommand{\Re}{\mathbb{R}}` + "\n", `$f:\Re^d \to \Re$`, `|$f:\mathbb{R}^d \to \mathbb{R}$`},
		{"arguments", `\newcommand{\pth}[1]{\left( #1 \right)}` + "\n", `$f\pth{x} \leq \pth{\pth{y}}$`, `|$f\left( x \right) \leq \left( \left( y \right) \right)$`},
		{"an argument without braces", `\newcommand{\pth}[1]{(#1)}` + "\n", `$\pth x+\pth\alpha y$`, `|$(x)+(\alpha) y$`},
		{"a letter behind a command", `\def\a{\alpha}` + "\n", `$\a x\a$`, `|$\alpha x\alpha$`},
		{"a letter put behind a command", `\def\b#1{\mathbf#1}` + "\n", `$\b{x}$`, `|$\mathbf x$`},
		{"a space TeX skips in text", `\def\a{one}` + "\n", "\\a two \\a\nthree \\a\n\nfour", "|onetwo one%\nthree one\n\nfour"},
		{"a space TeX skips in a formula", `\def\a{1}` + "\n", "$\\a + \\a\n$", "|$1 + 1\n$"},
		{"a space TeX keeps", `\def\a#1{#1\dag}` + "\n", `\a{x} y`, `|x\dag{} y`},
		{"nothing between two spaces", `\def\no#1{}` + "\n", "a \\no{x} b\n\\no{y}\nc", "|a {} b\n{}\nc"},
		{"one argument of another command", `\def\R{\mathbb{R}}\def\x{x}` + "\n", `$\frac\R\R \hat\R \frac12\R \frac\x\x$`,
			`|$\frac{\mathbb{R}}{\mathbb{R}} \hat{\mathbb{R}} \frac12\mathbb{R} \frac xx$`},
		{"a superscript", `\def\R{\mathbb{R}}\def\n{12}` + "\n", `$x^\R y^\n$`, `|$x^{\mathbb{R}} y^12$`},
		{"a bracket behind a command", `\def\iv{[0,1]}` + "\n", `$a\\\iv$`, `|$a\\{}[0,1]$`},
		{"a macro in a macro", `\def\a{\b{z}}\def\b#1{(#1)}` + "\n", `\a`, `|(z)`},
		{"comments and lines of an argument", `\def\b#1{(#1)}` + "\n", "\\b{x% why\n  y}", "|(x% why\n  y)"},
		{"the code of a macro that stays", `\def\R{\mathbb{R}}` + "\n" + `\newcommand{\f}[1]{\setcounter{a}{1}\R^#1}` + "\n", `$\f{x}$`,
			`\newcommand{\f}[1]{\setcounter{a}{1}\mathbb{R}^#1}` + "\n" + `|$\f{x}$`},
		{"a branch never taken", `\def\R{\mathbb{R}}` + "\n", `\iffalse $\R$ \fi $\R$`, `|\iffalse $\R$ \fi $\mathbb{R}$`},
		{"an address", `\def\web#1{\url{#1}}` + "\n", `\web{http://x.org/~a}`, `|\url{http://x.org/~a}`},
		{"behind an argument that is a command", `\def\n{12}` + "\n", `$\sqrt[3]\n\frac\alpha\n$`, `|$\sqrt[3]{12}\frac\alpha{12}$`},
		{"another notation that would join a name", `\def\b#1{#1}` + "\n", `$\b{\alpha}^^61$`, `|$\alpha ^^61$`},
		{"a comment that stays as it is", `\def\b#1{(#1)}` + "\n", "a \\b%% why%%\n{x}", "|a %% why%%\n(x)"},
		{"a definition in another's default", `\newcommand{\f}[1][\def\zz{A}]{\def\x{#1}}` + "\n", `\f[x]`, `\newcommand{\f}[1][\def\zz{A}]{\def\x{#1}}` + "\n" + `|\f[x]`},
		{"a name built from an argument", `\def\mx{x}` + "\n" + `\def\f#1{\csname m#1\endcsname}` + "\n", `\mx \f{\jobname}.`, `\def\mx{x}` + "\n" + `|\mx \csname m\jobname\endcsname.`},
		{"a name built from an argument without braces", `\def\mx{x}` + "\n" + `\def\f#1{\csname m#1\endcsname}\def\x{x}` + "\n", `\mx \f\x.`,
			`\def\mx{x}` + "\n" + `|\mx \csname mx\endcsname.`},
		{"a byte that is no character", `\def\b{X}` + "\n" + `\def\f#1{\csname m#1\endcsname}` + "\n", "\\b \\f{\\verb|\xff|}", "|X\\csname m\\verb|\xff|\\endcsname"},
		{"the document's end in a default", `\def\b{X}` + "\n" + `\newcommand{\f}[1][\end{document}]{#1}` + "\n", `\b\f[x]`, `|Xx`},
		{"an argument read character by character", `\def\b#1{#1\index{q!#1}}` + "\n", "\\b{The   last% why\n  man}", "|The   last% why\n  man\\index{q!The lastman}"},
		{"an optional argument", `\newcommand{\f}[2][a]{#1(#2)}` + "\n", `\f{x} \f[b]{x} \f [{c]}] y \emph{\f x}`, `|a(x) b(x) c](y) \emph{a(x)}`},
		{"an optional argument and nothing else", `\newcommand{\f}[1][a]{(#1)}` + "\n", `\f x \f[b] x {\f}`, `|(a)x (b) x {(a)}`},
		{"an optional argument in an argument", `\newcommand{\f}[1][a]{(#1)}\def\g#1{#1;#1[}` + "\n", `\g{\f}.`, "\\newcommand{\\f}[1][a]{(#1)}\n|\\f;\\f[."},
		{"a comment in an optional argument", `\newcommand{\f}[1][a]{(#1)}` + "\n", "\\f[x% why\ny]", "|(x% why\ny)"},
		{"a comment before an optional argument", `\newcommand{\f}[1][a]{(#1)}` + "\n", "\\f% why\n[xy]", "|% why\n(xy)"},
		{"xspace at the end of an optional argument", `\newcommand{\A}{ANN\xspace}` + "\n", `\begin{x}[\A]`, `|\begin{x}[ANN\xspace]`},
		{"a name made free", `\let\b\undefined` + "\n", `x`, `\let\b\undefined` + "\n" + `|x`},
		{"xspace before nothing", `\newcommand{\A}{ANN\xspace}` + "\n", `\A\empty,`, `|ANN\xspace\empty,`},
		{"a name that a macro undefines", `\def\u#1{\let#1\undefined}` + "\n" + `\def\b{x}` + "\n", `\b\u{\b}\u\b`, `\def\u#1{\let#1\undefined}` + "\n" + `\def\b{x}` + "\n" + `|\b\u{\b}\u\b`},
		{"comments around a grouped optional argument", `\newcommand{\f}[1][a]{(#1)}` + "\n", "\\f[% why\n{b}% who\n]", "|% why\n% who\n(b)"},
		{"a default in braces", `\newcommand{\f}[1][{[0,1]}]{#1}` + "\n", `$\f$ $\f[{[2]}]$`, `|$[0,1]$ $[2]$`},
		{"a default that ends with a call", `\newcommand{\p}[1][b]{(#1)}\newcommand{\m}[1][\p]{\def\x{#1[y]}}` + "\n", `\m\p`,
			`\newcommand{\p}[1][b]{(#1)}\newcommand{\m}[1][\p]{\def\x{#1[y]}}` + "\n" + `|\m\p`},
		{"a default that defines", `\newcommand{\f}[1][\def\w{A}]{#1}` + "\n", `\f[B]`, `\newcommand{\f}[1][\def\w{A}]{#1}` + "\n" + `|\f[B]`},
		{"used before by an environment's command", "\\def\\a{x}\n\\newenvironment{v}{\\a}{}\n\\v\\endv\n\\def\\a{y}\n", `\a`, "\\def\\a{x}\n\\newenvironment{v}{\\a}{}\n\\v\\endv\n\\def\\a{y}\n|\\a"}, {"one definition after the other", "\\def\\a{x}\n\\renewcommand{\\b}{\\a}\n\\def\\a{y}\n", `\b\a`, "\\def\\a{x}\n\\def\\a{y}\n|\\a\\a"}, {"xspace", `\newcommand{\A}{ANN\xspace}` + "\n", "\\A is \\A, \\A\nnew {\\A}\\A$x$ \\A % why\nb \\A\n\nC", "|ANN is ANN, ANN\nnew {ANN}ANN $x$ ANN % why\nb ANN\n\nC"},
		{"xspace in other macros", `\def\A{ANN\xspace}\def\B{\A and \A}\def\g#1{#1s #1, #1}` + "\n", `\B.\g\A!\g{\B}`, `|ANN and ANN.ANN s ANN, ANN!ANN and ANN s ANN and ANN, ANN and ANN `},
		{"xspace before a macro", `\def\A{ANN\xspace}\def\c{,}\def\d{d}` + "\n", `\A\c\A\d\A\cite{x}`, `|ANN,ANN dANN \cite{x}`},
		{"xspace that stays", `\def\A{ANN\xspace}\newcommand{\k}[1]{\def\x{#1}\A}` + "\n", `\k{x}\A\fi`, "\\newcommand{\\k}[1]{\\def\\x{#1}ANN\\xspace}\n|\\k{x}ANN\\xspace\\fi"},
		{"an argument that becomes empty", `\def\e{}` + "\n", `$\sqrt\e x$`, `|$\sqrt{} x$`},
		{"a space behind a control symbol", `\def\b#1{#1}` + "\n", `\b\% next`, `|\% next`},
		{"a comment before the arguments", `\def\b#1{(#1)}` + "\n", "a \\b% why\n  {x} c", "|a % why\n(x) c"},
		{"a space at the start behind a comment", `\def\b#1{ (#1)}` + "\n", "a\\b% why\n{x}", "|a% why\n{} (x)"},
		{"another notation behind a name", `\def\b{X}` + "\n", `\b^^21`, `|X^^21`},
		{"text behind the document", `\def\b{X}` + "\n", "\\b\\end{document}\n\\b ", "|X\\end{document}\n\\b "},
		{"the other notation of characters", `\def\a{z}` + "\n", `^^41\a^^5ca`, `|^^41zz`},
	} {
		if got, result := cleaned(t, c.preamble, c.text); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q\nkept %v", c.name, got, c.want, result.Kept)
		}
	}
}

func TestCleanTakesDefinitionsOut(t *testing.T) {
	preamble := "% Symbols\n\\newcommand{\\R}{\\mathbb{R}} % the reals\n\\long\\def\\b#1{(#1)} \\def\\c{c}\n\n\\newcommand{\\unused}{\\R}\n\n" +
		"\\usepackage{x}\\def\\d{d}% kept\n"
	got, result := cleaned(t, preamble, `\b{\c\d}`)
	if want := "% Symbols\n\n\\usepackage{x}% kept\n|(cd)"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if strings.Join(result.Removed, " ") != "R unused" || result.Replaced["b"] != 1 || len(result.Kept) != 0 {
		t.Errorf("removed %v, replaced %v, kept %v", result.Removed, result.Replaced, result.Kept)
	}
}

// TestPackagedNames tells a name that a package uses from one that it only defines.
func TestPackagedNames(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cite.def")
	if err := os.WriteFile(file, []byte(`\newcommand*{\delim}{;}\def\list{\delim}\newcommand\Re{R}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &analysis{s: &scanner{project: &Project{Tree: map[string]string{"cite.def": file}}},
		macros: []*Macro{{Name: "delim", Hides: true}, {Name: "Re", Hides: true}}}
	if a.packaged("delim") != "cite.def" || a.packaged("Re") != "" {
		t.Errorf("used: %v", a.packages)
	}
}

func TestCleanLeavesWhatItCannotReplace(t *testing.T) {
	for _, c := range []struct{ name, preamble, text, why string }{
		{"an optional argument", `\NewDocumentCommand{\m}{s}{x}`, `\m`, "optional"},
		{"a macro that looks ahead", `\newcommand{\m}{\futurelet\x\y}`, `\m`, "reads ahead"},
		{"a name that is compared", `\def\m{x}`, `\ifx\m\relax\fi \m`, "looked at"},
		{"a built name", `\def\m{x}`, `\csname m\endcsname`, "cannot be replaced"},
		{"an argument that is not there", `\def\m#1{x#1}`, `{\m}y`, "does not show all its arguments"},
		{"a macro in its own argument's place", `\def\m#1{x#1}\def\n{\m}`, `\n{a}`, "does not show all its arguments"},
		{"expandafter", `\def\m{x}`, `\uppercase\expandafter{\m}`, `\expandafter`},
		{"a command's argument with arguments", `\def\m#1{x#1}`, `\emph\m{a}`, "without braces"},
		{"a switch", `\newif\iflong\iflong\def\m{x}\else\def\m{y}\fi`, `\m`, ""},
		{"a use of itself", `\def\m{x\m}`, `\m`, "uses itself"},
		{"a name that may be built", `\def\m{x}`, `\m \csname m\jobname\endcsname`, "another way"},
		{"a doubling of nothing", `\def\m#1{#1#1}`, strings.Repeat(`\m{`, 40) + strings.Repeat("}", 40), "many times longer"},
		{"a long argument many times", `\def\m#1{` + strings.Repeat("#1", 9000) + "}", `\m{` + strings.Repeat("x", 9000) + "}", "many times longer"},
		{"delimited arguments", `\NewDocumentCommand{\m}{r()}{[#1]}`, `\m(ab)`, "simple kind"},
		{"a doubling that never ends", `\def\m#1{#1#1}`, strings.Repeat(`\m{`, 30) + "x" + strings.Repeat("}", 30), "many times longer"},
		{"a private name", `\makeatletter\def\m{\x@y}\makeatother`, `\m`, "@"},
	} {
		got, result := cleaned(t, c.preamble+"\n", c.text+"\n")
		if want := c.preamble + "\n|" + c.text + "\n"; got != want && c.name != "a macro in its own argument's place" {
			t.Errorf("%s: changed to %q", c.name, got)
		}
		if why := result.Kept["m"]; why == "" || !strings.Contains(why, c.why) {
			t.Errorf("%s: kept because %q, want %q", c.name, why, c.why)
		}
	}
}

func TestCleanKeepsLineEnds(t *testing.T) {
	got, _ := cleaned(t, "\\def\\R{\\mathbb{R}}\r\n% one\r\n", "a\r\n$\\R$\r\n")
	if want := "% one\r\n\\begin{document}\r\na\r\n$\\mathbb{R}$\r\n\\end{document}\r\n|"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestProveFindsTheMacroThatChangesThePages(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	rewrite := func(keep map[string]string) Rewritten {
		r := Rewritten{Files: map[string]string{}, Replaced: map[string]int{}, Kept: keep}
		for _, name := range names {
			if keep[name] == "" {
				r.Replaced[name] = 1
				r.Files[name] = name
			}
		}
		return r
	}
	try := func(files map[string]string) (string, error) {
		if files["c"] != "" || files["g"] != "" {
			return "page 2 differs", nil
		}
		return "", nil
	}
	proven, ok, err := Prove(rewrite, try, 60, func(string) {})
	if err != nil || !ok || len(proven.Replaced) != 6 || proven.Kept["c"] == "" || proven.Kept["g"] == "" || proven.Trials > 10 {
		t.Errorf("replaced %v, kept %v after %d builds (%v %v)", proven.Replaced, proven.Kept, proven.Trials, ok, err)
	}
	if proven, ok, _ = Prove(rewrite, try, 3, func(string) {}); !ok || proven.Replaced["c"] != 0 || proven.Replaced["g"] != 0 {
		t.Errorf("a search cut short gives %v (%v)", proven.Replaced, ok)
	}
	suspecting := func(keep map[string]string) Rewritten {
		result := rewrite(keep)
		result.Suspects = map[string]string{"c": "a package uses it", "g": "a package uses it"}
		return result
	}
	if proven, ok, _ = Prove(suspecting, try, 60, func(string) {}); !ok || proven.Trials != 2 || proven.Kept["c"] == "" || len(proven.Replaced) != 6 {
		t.Errorf("with suspects: %v after %d builds (%v)", proven.Replaced, proven.Trials, ok)
	}
	naming := func(files map[string]string) (string, error) {
		if files["g"] != "" {
			return `LaTeX stops: Command \g already defined`, nil
		}
		return "", nil
	}
	if proven, ok, _ = Prove(rewrite, naming, 60, func(string) {}); !ok || proven.Trials != 2 || proven.Kept["g"] == "" || len(proven.Replaced) != 7 {
		t.Errorf("with a message that names it: %v after %d builds (%v)", proven.Replaced, proven.Trials, ok)
	}
	if _, ok, _ = Prove(rewrite, func(map[string]string) (string, error) { return "page 1 differs", nil }, 60, func(string) {}); ok {
		t.Error("a paper whose builds always differ passes")
	}
}

// TestCleanKnowsTheFilesOfTheWholeBuild: a call that LaTeX skips names a file; the list of the files it read says that it does.
func TestCleanKnowsTheFilesOfTheWholeBuild(t *testing.T) {
	directory := t.TempDir()
	for name, text := range map[string]string{
		"paper.tex": "\\def\\gone{x}\\def\\needed{y}\\def\\data{z}\\newcommand{\\skip}[1]{}\\newcommand{\\part}[1]{\\input{parts/\\jobname#1.tex}}\n" +
			"\\begin{document}\n\\skip{\\part{one}}\\input{\\jobname.txt}\n\\end{document}\n",
		"parts/one.tex": "\\needed\n", "paper.txt": "\\data\n"} {
		path := filepath.Join(directory, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	project := Project{Directory: directory, Main: "paper.tex", Read: []string{"paper.tex", "paper.txt"}}
	if before := Clean(project, Truth{}, nil); len(before.Removed) != 0 {
		t.Errorf("without the whole list, removed %v", before.Removed)
	}
	project.Complete = true
	after := Clean(project, Truth{}, nil)
	if !slices.Contains(after.Removed, "gone") || slices.Contains(after.Removed, "needed") || slices.Contains(after.Removed, "data") {
		t.Errorf("removed %v, kept %v", after.Removed, after.Kept)
	}
}

// TestAnotherDocumentKeepsItsMacros: the talk uses \myterm in a file that only it reads.
func TestAnotherDocumentKeepsItsMacros(t *testing.T) {
	directory := t.TempDir()
	for name, text := range map[string]string{"paper.tex": "\\documentclass{article}\n\\input{defs}\n\\begin{document}X\\end{document}\n",
		"defs.tex": "\\newcommand{\\myterm}{Example}\n\\newcommand{\\other}{x}\n", "way.tex": "\\input{defs}\n\\newcommand{\\word}{\\myterm}\n",
		"talk.tex": "\\documentclass{article}\n\\input{way}\n\\begin{document}\\word\\end{document}\n"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	truth := Truth{known: map[string]bool{"myterm": true, "other": true}}
	if err := json.Unmarshal([]byte(`{"paper":{"myterm":{"files":["defs.tex"]},"other":{"files":["defs.tex"]}}}`), &truth); err != nil {
		t.Fatal(err)
	}
	result := Clean(Project{Directory: directory, Main: "paper.tex"}, truth, nil)
	if result.Kept["myterm"] == "" || !slices.Equal(result.Removed, []string{"other"}) {
		t.Errorf("kept %v, removed %v", result.Kept, result.Removed)
	}
}

// TestCarefulKeepsTheSpaceOfADefinition: between two lines of text TeX prints the line end behind a definition too.
func TestCarefulKeepsTheSpaceOfADefinition(t *testing.T) {
	text := "a\n\\def\\b{x{y}}\n% why\n  \\newcommand{\\c}{}\nb\n\n\\def\\d{z}\nc \\b\\c\\d.\n"
	want := map[bool]string{false: "a\n% why\nb\n\nc x{y}z.\n", true: "a\n{}\n% why\n  {}\nb\n\nc x{y}z.\n"}
	for careful, want := range want {
		keep := map[string]string{}
		if careful {
			keep[Careful] = "told"
		}
		if got, result := cleanedKeeping(t, "", text, keep); got != "|"+want || !result.Closer || result.Careful != careful || result.Kept[Careful] != "" {
			t.Errorf("careful %v:\n got %q\nwant %q\nkept %v", careful, got, want, result.Kept)
		}
	}
}

// TestAFileThatIsThereIsNoSwitch: \IfFileExists of one of the paper's files has one branch that runs.
func TestAFileThatIsThereIsNoSwitch(t *testing.T) {
	for asked, want := range map[string]string{"paper.tex": "", "other.tex": "its definition depends on a switch"} {
		_, result := cleaned(t, `\IfFileExists{`+asked+`}{\def\b{x}}{\input{elsewhere}}`+"\n", `\b`)
		if result.Kept["b"] != want {
			t.Errorf("%s: kept because %q, want %q", asked, result.Kept["b"], want)
		}
	}
}

// TestCarefulKeepsTheGroupOfAFormula: LaTeX's tagging reads a formula up to its $, and TeX takes the braces off that are around all of it.
func TestCarefulKeepsTheGroupOfAFormula(t *testing.T) {
	preamble := `\newcommand\b[2]{{{#1}\to{#2}}}\newcommand\c{\b{x}{y}}` + "\n"
	for text, want := range map[string]string{
		`$\b uv$`:       `${{{u}\to{v}}}$`,
		`$\c$`:          `${{{x}\to{y}}}$`,
		`\(\c\)`:        `\({{{x}\to{y}}}\)`,
		`\item[\c]`:     `\item[{{{x}\to{y}}}]`,
		`$\c+\c$`:       `${{x}\to{y}}+{{x}\to{y}}$`,
		`$z_{\b uv}=1$`: `$z_{{{u}\to{v}}}=1$`,
	} {
		got, result := cleanedKeeping(t, preamble, text, map[string]string{Careful: "told"})
		if got != "|"+want || result.Closer != (text != `$\c+\c$` && text != `$z_{\b uv}=1$`) {
			t.Errorf("%s:\n got %q\nwant %q\nbraces %v, kept %v", text, got, want, result.Closer, result.Kept)
		}
	}
}

// TestCarefulKeepsXspaceInArguments: a run-in heading prints more behind its title, and \xspace gives a space before it.
func TestCarefulKeepsXspaceInArguments(t *testing.T) {
	text := `\section{Fast \A}\emph{\A} x{\A}\a{\A}{\A}\b[o]{\A} \A.`
	for careful, want := range map[bool]string{
		false: `\section{Fast ANN}\emph{ANN} x{ANN}\a{ANN}{ANN}\b[o]{ANN} ANN.`,
		true:  `\section{Fast ANN\xspace}\emph{ANN} x{ANN}\a{ANN\xspace}{ANN\xspace}\b[o]{ANN\xspace} ANN.`,
	} {
		keep := map[string]string{}
		if careful {
			keep[Careful] = "told"
		}
		if got, result := cleanedKeeping(t, `\newcommand{\A}{ANN\xspace}`+"\n", text, keep); got != "|"+want || !result.Closer {
			t.Errorf("careful %v:\n got %q\nwant %q\nkept %v", careful, got, want, result.Kept)
		}
	}
}

// TestIndexedHeadingsAreSuspects: in the table of contents, the \index of a robust macro runs again.
func TestIndexedHeadingsAreSuspects(t *testing.T) {
	preamble := `\DeclareRobustCommand{\A}{a\index{a}}\DeclareRobustCommand{\B}{b\index{b}}\DeclareRobustCommand{\C}{c}\newcommand{\D}{d\index{d}}` + "\n"
	_, result := cleaned(t, preamble, `\SubSection[x]{On {\A} \C\D} \B\A`)
	if got := sorted(result.Suspects); !slices.Equal(got, []string{"A"}) {
		t.Errorf("suspects %v, kept %v", got, result.Kept)
	}
}

// TestFilesThePaperDoesNotNeed: what LaTeX did not read and no branch names is left out and keeps nothing in the paper.
func TestFilesThePaperDoesNotNeed(t *testing.T) {
	const named, built = "\\ifdraft\\input{other}\\fi\n", "\\ifdraft\\input{\\which}\\fi\n"
	for _, test := range []struct {
		name, text string
		change     func(*Project)
		leftOut    []string
		stays      bool
	}{
		{"nothing names it", "", nil, []string{"old/dead.tex", "other.tex", "unused.sty"}, false},
		{"a branch names one", named, nil, []string{"old/dead.tex", "unused.sty"}, false},
		{"text that TeX skips names it", "\\iffalse\\input{old/dead}\\fi\n% \\input{old/dead}\n", nil, []string{"old/dead.tex", "other.tex", "unused.sty"}, false},
		{"a branch builds a name", built, nil, nil, true},
		{"the text builds a name, and LaTeX listed the file", "\\input{\\which}\n", nil, []string{"old/dead.tex", "other.tex", "unused.sty"}, false},
		{"a branch builds a name, in one version", built, func(p *Project) { p.OneVersion = true }, []string{"old/dead.tex", "other.tex", "unused.sty"}, false},
		{"LaTeX read one of that name elsewhere", "", func(p *Project) { p.Namesakes = map[string]bool{"unused.sty": true} }, []string{"old/dead.tex", "other.tex"}, true},
		{"one of them is needed", "", func(p *Project) { p.KeepUnread = true }, nil, true},
	} {
		directory := t.TempDir()
		if err := os.Mkdir(filepath.Join(directory, "old"), 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"old/dead.tex": "\\b\n", "other.tex": "o\n", "unused.sty": "\\b\n", "notes.txt": "\\b\n",
			"paper.tex": "\\newif\\ifdraft\n\\newcommand{\\b}{x}\n\\begin{document}\n\\b\n" + test.text + "\\end{document}\n"} {
			if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		project := Project{Directory: directory, Main: "paper.tex", Read: []string{"paper.tex"}, Complete: true}
		if test.change != nil {
			test.change(&project)
		}
		result := Clean(project, Truth{known: map[string]bool{"b": true}}, nil)
		if !slices.Equal(result.LeftOut, test.leftOut) || (result.Kept["b"] != "") != test.stays {
			t.Errorf("%s: left out %v, kept %v", test.name, result.LeftOut, result.Kept)
		}
	}
}

// TestSeenDefinitions: a macro with a second definition for bookmarks is written out where LaTeX reported the first one alone.
func TestSeenDefinitions(t *testing.T) {
	directory := t.TempDir()
	source := "\\DeclareRobustCommand{\\A}[1]{\\textsc{#1}}\n\\hook{\\def\\A#1{#1}}\n\\newcommand{\\B}{\\A{b}}\n\\begin{document}\n\\A{one} \\B\n\\section{On \\A{two}\nand \\B}\n" +
		"{\\A{three}\n}\n\\A{four}\n\\end{document}\n"
	if err := os.WriteFile(filepath.Join(directory, "paper.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	project := Project{Directory: directory, Main: "paper.tex", Read: []string{"paper.tex"}, Complete: true}
	truth := Truth{known: map[string]bool{"A": true, "B": true}, Names: map[string]Meaning{"A": {Meaning: `->\protect \A  `}, "A ": {Meaning: `#1->\textsc {#1}`}, "B": {Meaning: `->\A {b}`}}}
	if err := json.Unmarshal([]byte(`{"paper": {"A": {}, "B": {}}}`), &truth); err != nil {
		t.Fatal(err)
	}
	seen, notes := AskDefinitions(project, truth)
	if seen == nil || !strings.Contains(notes["paper.tex"], `{\directlua{rlxseen(0)}\textsc{#1}}`) || !strings.Contains(notes["paper.tex"], `\def\A#1{\directlua{rlxseen(1)}#1}`) {
		t.Fatalf("the notes are\n%s", notes["paper.tex"])
	}
	project.Seen = &Seen{asked: seen.asked, runs: map[string]map[string]map[int][]int{"A": {"paper.tex": {5: {0}, 7: {0, 1}}}}}
	text := strings.Replace(source, "\\A{one} ", "", 1)
	if err := os.WriteFile(filepath.Join(directory, "paper.tex"), []byte(strings.Replace(text, "\\B\n", "\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if none := Clean(project, truth, nil); none.Kept["A"] == "" || len(none.Replaced) > 1 {
		t.Errorf("no use is certain, but replaced %v, kept %v", none.Replaced, none.Kept)
	}
	if err := os.WriteFile(filepath.Join(directory, "paper.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	// The file is ./paper.tex; the heading ran both, the group ran at its end, and line 10 is not reported.
	seen.Answer("rlx.file 1 46-47-112-97-112-101-114-46.\nrlx.file 1 116-101-120. [1]\nrlx.seen 0 1 5.\nrlx.seen 1 1 7.\nrlx.seen 0 1 7.\nrlx.seen 0 1 9.\n", "paper.tex")
	project.Seen = seen
	result := Clean(project, truth, nil)
	_, text, _ = strings.Cut(result.Files["paper.tex"], "\\begin{document}\n")
	want := "\\textsc{one} \\textsc{b}%\n\\section{On \\A{two}\nand \\A{b}}\n{\\textsc{three}\n}\n\\A{four}\n\\end{document}\n"
	if text != want || result.Replaced["A"] == 0 || result.Uses["A"] != 3 || !strings.Contains(result.Files["paper.tex"], `\hook{\def\A#1{#1}}`) {
		t.Errorf("got\n%s\nwant\n%s\nreplaced %v, kept %v, uses %v", result.Files["paper.tex"], want, result.Replaced, result.Kept, result.Uses)
	}
}

// TestReadingEnds on macros that use each other ten times each, twelve deep: a walk over every way takes years.
func TestReadingEnds(t *testing.T) {
	deep := func(first, step string) string {
		text := first
		for name := 'b'; name <= 'm'; name++ {
			text += strings.NewReplacer("NAME", `\z`+string(name), "LAST", `\z`+string(name-1)).Replace(step) + "\n"
		}
		return text
	}
	for name, preamble := range map[string]string{
		"definitions": deep("\\def\\za{x}\n\\def\\za{y}\n", `\def NAME{`+strings.Repeat("LAST", 10)+"}"),
		"arguments":   deep("\\def\\za#1{A\\xspace#1.}\n", `\def NAME#1{LAST{`+strings.Repeat("#1", 10)+"}}"),
	} {
		start := time.Now()
		cleaned(t, preamble, `\zm{}`)
		if took := time.Since(start); took > 20*time.Second {
			t.Errorf("%s: %v", name, took)
		}
	}
}
