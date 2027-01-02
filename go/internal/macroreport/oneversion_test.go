package macroreport

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// decided writes the one version of a paper whose branches TeX took as told, in the order of the source.
func decided(t *testing.T, preamble, text, taken string) (string, Rewritten, string) {
	t.Helper()
	source := preamble + "\\begin{document}\n" + text + "\n\\end{document}\n"
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "paper.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	truth := Truth{known: map[string]bool{"chapter": true}}
	versions := FindSwitches(Project{Directory: directory, Main: "paper.tex"}, truth)
	asked := versions.Ask()["paper.tex"]
	var log strings.Builder
	for i, branch := range strings.Fields(taken) {
		for _, one := range branch {
			if one != '-' {
				fmt.Fprintf(&log, "rlx.branch %d %c.\n", i, one)
			}
		}
	}
	versions.Answer(log.String())
	result := versions.Write(nil)
	written := result.Files["paper.tex"]
	if written == "" {
		written = source
	}
	before, after, _ := strings.Cut(written, "\\begin{document}\n")
	return before + "|" + strings.TrimSuffix(after, "\n\\end{document}\n"), result, asked
}

func TestOneVersionKeepsTheBranchTaken(t *testing.T) {
	const draft = "\\newif\\ifdraft\n\\drafttrue\n"
	for _, c := range []struct{ name, preamble, text, taken, want string }{
		{"a switch", draft, `a \ifdraft b\else c\fi d \ifdraft\else e\fi.`, "0 0", `|a bd .`},
		{"the other branch", draft, `a \ifdraft b\else c\fi d \ifdraft e\fi.`, "1 1", `|a cd .`},
		{"lines of their own", draft, "a\n\\ifdraft\nb\n\\else\nc\n\\fi\nd", "1", "|a\nc\nd"},
		{"a test of a name", "%\\def\\J{1}\n\\ifx\\J\\undefined\n\\def\\a{x}\n\\else\n\\def\\a{y}\n\\fi\n", `\a`, "0", "%\\def\\J{1}\n\\def\\a{x}\n|\\a"},
		{"a name that is there", "\\def\\J{1}\n\\ifdefined\\J A\\else B\\fi\n", `\J`, "0", "\\def\\J{1}\nA\n|\\J"},
		{"a command with two branches", "\\makeatletter\\@ifundefined{J}{A}{B}\\makeatother\n", "x", "0", "\\makeatletter A\\makeatother\n|x"},
		{"one in another", draft, `\ifdraft a\ifdraft b\else c\fi\else d\ifdraft e\fi\fi`, "0 0 -", `|ab%`},
		{"in a macro", draft + "\\def\\m#1{\\ifdraft #1\\fi}\n", `\m{x}`, "0", "\\def\\m#1{#1}\n|\\m{x}"},
		{"a macro that is not called", draft + "\\def\\m#1{\\ifdraft #1\\fi}\n", `\ifdraft x\fi`, "- 0", "\\def\\m#1{#1}\n|x%"},
		{"both branches", draft, `\ifdraft a\fi \ifdraft b\fi`, "01 0", draft + `|\ifdraft a\fi b%`},
		{"set in the text", draft, `\ifdraft a\fi\draftfalse\ifdraft b\fi`, "0 1", draft + `|\ifdraft a\fi\draftfalse\ifdraft b\fi`},
		{"set by a macro in the text", draft + "\\def\\off{\\draftfalse}\n", `\off\ifdraft a\fi`, "0", draft + "\\def\\off{\\draftfalse}\n|\\off\\ifdraft a\\fi"},
		{"a name of LaTeX", "", `\ifx\chapter\undefined a\else b\fi`, "1", `|\ifx\chapter\undefined a\else b\fi`},
		{"an engine", "", `\ifx\pdfoutput\undefined a\else b\fi`, "1", `|\ifx\pdfoutput\undefined a\else b\fi`},
		{"a test of an argument", `\def\m#1{\ifx#1\undefined a\else b\fi}` + "\n", `\m\x`, "0", `\def\m#1{\ifx#1\undefined a\else b\fi}` + "\n" + `|\m\x`},
		{"an expansion before the branch ends", draft + "\\def\\m#1{(#1)}\n", `\ifdraft\expandafter\m\else\expandafter\n\fi{x}`, "0", "\\def\\m#1{(#1)}\n|\\m{x}"},
		{"an expansion before the test", draft, `\expandafter\m\ifdraft a\else b\fi`, "0", draft + `|\expandafter\m\ifdraft a\else b\fi`},
		{"set by the program that runs", "\\newif\\ifmine\n\\ifdefined\\directlua\\minetrue\\else\\minefalse\\fi\n", `\ifmine a\else b\fi`, "- 0",
			"\\newif\\ifmine\n\\ifdefined\\directlua\\minetrue\\else\\minefalse\\fi\n|\\ifmine a\\else b\\fi"},
		{"set by a switch that a program sets", "\\newif\\ifmine\\newif\\ifours\n\\ifdefined\\directlua\\minetrue\\fi\n\\ifmine\\ourstrue\\fi\n", `\ifours a\else b\fi`, "- - 0",
			"\\newif\\ifmine\\newif\\ifours\n\\ifdefined\\directlua\\minetrue\\fi\n\\ifmine\\ourstrue\\fi\n|\\ifours a\\else b\\fi"},
		{"set by a name of a program", "\\newif\\ifmine\n\\ifcsname directlua\\endcsname\\minetrue\\fi\n", `\ifmine a\else b\fi`, "- 0",
			"\\newif\\ifmine\n\\ifcsname directlua\\endcsname\\minetrue\\fi\n|\\ifmine a\\else b\\fi"},
		{"set by a macro that a program runs", "\\newif\\ifmine\n\\def\\on{\\minetrue}\n\\ifdefined\\directlua\\on\\fi\n", `\ifmine a\else b\fi`, "- 0",
			"\\newif\\ifmine\n\\def\\on{\\minetrue}\n\\ifdefined\\directlua\\on\\fi\n|\\ifmine a\\else b\\fi"},
		{"set by a command with two branches", "\\makeatletter\\newif\\ifmine\n\\@ifundefined{pdfoutput}{}{\\minetrue}\n", `\ifmine a\else b\fi`, "- 0",
			"\\makeatletter\\newif\\ifmine\n\\@ifundefined{pdfoutput}{}{\\minetrue}\n|\\ifmine a\\else b\\fi"},
		{"a definition that ends with an expansion", draft + "\\ifdraft\\def\\e{\\expandafter}\\fi\n", "x", "0", "\\def\\e{\\expandafter}\n|x"},
		{"set by a default in the text", draft + "\\newcommand{\\on}[1][\\draftfalse]{#1}\n", `\ifdraft a\fi\on\ifdraft b\fi`, "0 1",
			draft + "\\newcommand{\\on}[1][\\draftfalse]{#1}\n|\\ifdraft a\\fi\\on\\ifdraft b\\fi"},
		{"comments with words", draft, "a\n\\ifdraft % first\nb\n\\else % second\nc\n\\fi % third\nd", "1", "|a\n% second\nc\n% third\nd"},
		{"a space before the branch ends", draft, `\ifdraft\expandafter\m \else b\fi c`, "0", `|\m  c`},
		{"a lone unless", draft + "\\newcommand{\\z}[1][]{}\n", `\ifdraft\z[\unless\fi]X`, "1", "\\newcommand{\\z}[1][]{}\n|]X"},
		{"a space behind a command", draft, `\alpha\ifdraft b\fi`, "0", `|\alpha b%`},
	} {
		got, result, _ := decided(t, c.preamble, c.text, c.taken)
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q\nkept %v, decided %v", c.name, got, c.want, result.Kept, slices.Sorted(maps.Keys(result.Replaced)))
		}
	}
}

func TestAskPutsANoteInEveryBranch(t *testing.T) {
	_, _, asked := decided(t, "\\newif\\ifdraft\n", `\ifdraft a\else b\fi\ifdraft c\fi`, "")
	note := func(place, branch int) string {
		return fmt.Sprintf(`\directlua{texio.write_nl([[term and log]],[[rlx.branch %d %d.]])}`, place, branch)
	}
	want := `\ifdraft` + note(0, 0) + `\empty a\else` + note(0, 1) + `\empty b\fi\ifdraft` + note(1, 0) + `\empty c\else` + note(1, 1) + `\fi`
	if !strings.Contains(asked, want) {
		t.Errorf("got  %s\nwant %s", asked, want)
	}
}

// TestASwitchThatEndsInAnotherFile stays: neither file can be cut by itself.
func TestASwitchThatEndsInAnotherFile(t *testing.T) {
	directory := t.TempDir()
	for name, text := range map[string]string{
		"paper.tex": "\\newif\\ifdraft\n\\begin{document}\n\\ifdraft A\\else B\\input{tail}\n\\end{document}\n", "tail.tex": "\\fi\n"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	versions := FindSwitches(Project{Directory: directory, Main: "paper.tex"}, Truth{})
	versions.Answer("rlx.branch 0 1.")
	if result := versions.Write(nil); versions.Ask() != nil || len(result.Files) != 0 || len(result.Kept) != 1 {
		t.Errorf("written %v, kept %v", result.Files, result.Kept)
	}
}

// TestNamesAskAboutConditionalsOfPackages: \ifLuaTeX is a conditional only because LaTeX says so.
func TestNamesAskAboutConditionalsOfPackages(t *testing.T) {
	directory := t.TempDir()
	source := "\\usepackage{iftex}\n\\newif\\ifmine\n\\ifLuaTeX\\minetrue\\fi\n\\begin{document}\n\\ifmine a\\else b\\fi\n\\end{document}\n"
	if err := os.WriteFile(filepath.Join(directory, "paper.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	project := Project{Directory: directory, Main: "paper.tex"}
	if !slices.Contains(Names(project), "ifLuaTeX") {
		t.Error("LaTeX is not asked about \\ifLuaTeX")
	}
	versions := FindSwitches(project, Truth{Names: map[string]Meaning{"ifLuaTeX": {Cmd: "if_test"}}})
	if versions.Ask() != nil {
		t.Errorf("a switch that the program sets is asked about: %v", versions.Ask())
	}
}
