package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/macroreport"
	"github.com/sarielhp/relatex/internal/papersource"
)

// reviewCase is a small paper on which the report once said something false.
type reviewCase struct {
	name, preamble, body, file string
	extra                      map[string]string
	check                      func(t *testing.T, report macrosOutput)
}

// notUnused fails when a macro is listed as certainly unused, or is not listed at all.
func notUnused(names ...string) func(*testing.T, macrosOutput) {
	return func(t *testing.T, report macrosOutput) {
		t.Helper()
		for _, name := range names {
			if macroNamed(t, report, name).Unused {
				t.Errorf("\\%s is listed as unused", name)
			}
		}
	}
}

func notPlain(names ...string) func(*testing.T, macrosOutput) {
	return func(t *testing.T, report macrosOutput) {
		t.Helper()
		for _, name := range names {
			if grade := macroNamed(t, report, name).Grade; grade == "plain" {
				t.Errorf("\\%s is graded plain", name)
			}
		}
	}
}

func definitionShown(name string, line, args int, body string) func(*testing.T, macrosOutput) {
	return func(t *testing.T, report macrosOutput) {
		t.Helper()
		m := macroNamed(t, report, name)
		if m.Line != line || m.Args != args || m.Body != body {
			t.Errorf("\\%s shows line %d, %d args, %q; want %d, %d, %q", name, m.Line, m.Args, m.Body, line, args, body)
		}
		for _, d := range m.Definitions {
			if d.InForce == "yes" && d.Line != line {
				t.Errorf("\\%s: line %d is marked in force", name, d.Line)
			}
		}
	}
}

func both(checks ...func(*testing.T, macrosOutput)) func(*testing.T, macrosOutput) {
	return func(t *testing.T, report macrosOutput) {
		t.Helper()
		for _, check := range checks {
			check(t, report)
		}
	}
}

const zzlive = `\def\zzlive{Hello}` + "\n"

var reviewCases = []reviewCase{
	{name: "01 input in a called macro", preamble: zzlive + `\def\zzload{\input{part}}`, body: `\zzload`,
		extra: map[string]string{"part.tex": `\zzlive`}, check: notUnused("zzlive")},
	{name: "01 input through two macros", preamble: zzlive + `\def\zzload{\input{part}}\def\zzouter{\zzload}`, body: `\zzouter`,
		extra: map[string]string{"part.tex": `\zzlive`}, check: notUnused("zzlive")},
	{name: "01 input of a computed name", preamble: zzlive + `\def\zzdir{part}\def\zzload{\input{\zzdir}}`, body: `\zzload`,
		extra: map[string]string{"part.tex": `\zzlive`}, check: notUnused("zzlive")},
	{name: "02 begin of a command", preamble: `\def\zzbox{Hello}\def\endzzbox{Goodbye}`, body: `\begin{zzbox}\end{zzbox}`,
		check: notUnused("zzbox", "endzzbox")},
	{name: "03 xparse default", preamble: zzlive + `\NewDocumentCommand{\zzsay}{O{\zzlive}}{#1}`, body: `\zzsay`, check: notUnused("zzlive")},
	{name: "04 computed csname", preamble: zzlive + `\def\zzkey{zzlive}`, body: `\csname\zzkey\endcsname`, check: notUnused("zzlive")},
	{name: "04 short prefix", preamble: `\def\zzlive{Hello}\def\zzgo#1{\csname zz#1\endcsname}`, body: `\zzgo{live}`,
		check: notUnused("zzlive")},
	{name: "04 csname of a parameter", preamble: zzlive + `\def\zzdead{x}\def\zzgo#1{\csname zz#1\endcsname}`, body: `\zzgo{live}`,
		check: both(notUnused("zzlive"), func(t *testing.T, report macrosOutput) {
			t.Helper()
			if !macroNamed(t, report, "zzdead").Unused {
				t.Error(`\zzdead is not listed as unused`)
			}
		})},
	{name: "05 verbatim argument", preamble: zzlive + `\NewDocumentCommand{\zzshow}{v}{#1}`, body: `\zzshow|%|\zzlive`,
		check: both(notUnused("zzlive"), notPlain("zzshow"))},
	{name: "06 percent made a letter", preamble: zzlive, body: "\\catcode37=12\\relax %\\zzlive", check: notUnused("zzlive")},
	{name: "07 hat notation", preamble: zzlive, body: `^^5czzlive`, check: notUnused("zzlive")},
	{name: "08 space after verb", preamble: zzlive, body: `\verb |x|\zzlive .`, check: notUnused("zzlive")},
	{name: "09 parameter text", preamble: "\\def\\zzpick#1{A}\n\\ifdefined\\zzabsent\n\\def\\zzpick{A}\n\\fi", body: `\zzpick{B}`,
		check: definitionShown("zzpick", 2, 1, "A")},
	{name: "09 spaces", preamble: "\\def\\zzpick{A B}\n\\ifdefined\\zzabsent\n\\def\\zzpick{AB}\n\\fi", body: `\zzpick`,
		check: definitionShown("zzpick", 2, 0, "A B")},
	{name: "09 end of environment", preamble: "\\newenvironment{zzenv}{a}{b}\n\\ifdefined\\zzabsent\n\\renewenvironment{zzenv}{a}{c}\n\\fi",
		body: `\begin{zzenv}\end{zzenv}`, check: definitionShown("zzenv", 2, 0, "a…b")},
	{name: "10 end hook of the paper", preamble: "\\def\\zzpick{A}\n\\AddToHook{begindocument/end}{\\def\\zzpick{B}}", body: `\zzpick`,
		check: definitionShown("zzpick", 3, 0, "B")},
	{name: "11 later definition", preamble: `\def\zzpick{A}`, body: "\\zzpick\n\\def\\zzpick#1;{[#1]}\n\\zzpick B;", check: notPlain("zzpick")},
	{name: "12 frozen meanings", preamble: "\\def\\zzsource{A}\n\\let\\zzcopy\\zzsource\n\\edef\\zzsaved{\\zzsource}\n\\def\\zzsource{B}",
		body: `\zzcopy\zzsaved`, check: notPlain("zzcopy", "zzsaved")},
	{name: "13 spaces kept", preamble: "\\def\\zzword#1 {[#1]}\n\\def\\zzspace{Hello }", body: `\zzword abc \zzspace World`,
		check: func(t *testing.T, report macrosOutput) {
			t.Helper()
			word, space := macroNamed(t, report, "zzword"), macroNamed(t, report, "zzspace")
			if word.Signature != "#1 " || word.Grade == "plain" || space.Body != "Hello " {
				t.Errorf("signature %q (%s), body %q", word.Signature, word.Grade, space.Body)
			}
		}},
	{name: "14 made by a macro", preamble: "\\def\\zzmake#1{\\def#1##1{[##1]}}\n\\zzmake{\\zzmade}", body: `\zzmade{A}`,
		check: func(t *testing.T, report macrosOutput) {
			t.Helper()
			if m := macroNamed(t, report, "zzmade"); m.Grade != "unknown" {
				t.Errorf("\\zzmade is %s with body %q", m.Grade, m.Body)
			}
		}},
	{name: "15 the name is compared", preamble: `\def\zzmark{!}`, body: `\ifx\zzmark!Y\else N\fi`, check: notPlain("zzmark")},
	{name: "16 math operator", preamble: "\\usepackage{amsmath}\n\\DeclareMathOperator{\\zzrank}{rank}", body: `$\zzrank A$`,
		check: definitionShown("zzrank", 3, 0, `\operatorname{rank}`)},
	{name: "17 true toggle", preamble: "\\usepackage{etoolbox}\n\\newtoggle{zzflag}\n\\toggletrue{zzflag}\n\\newtoggle{zzoff}",
		body: `\iftoggle{zzflag}{YES}{NO}`, check: func(t *testing.T, report macrosOutput) {
			t.Helper()
			want := []macroreport.Switch{{Name: "zzflag", Kind: "toggle", Value: "true"}, {Name: "zzoff", Kind: "toggle", Value: "false"}}
			if len(report.Switches) != 2 || report.Switches[0] != want[0] || report.Switches[1] != want[1] {
				t.Errorf("switches %v", report.Switches)
			}
		}},
	{name: "18 twice in one branch", preamble: "\\ifdefined\\relax\n\\def\\zzpick{A}\n\\def\\zzpick{B}\n\\fi", body: `\zzpick`,
		check: func(t *testing.T, report macrosOutput) {
			t.Helper()
			if !macroNamed(t, report, "zzpick").Twice {
				t.Error("\\zzpick is not listed as defined twice")
			}
		}},
	{name: "19 percent in the file name", file: "draft%2 #~.tex", preamble: zzlive, body: `\zzlive`, check: notUnused("zzlive")},
	{name: "2.01 optional argument", preamble: zzlive + `\def\zzfile{Y}\newcommand{\zzgo}[2][zzlive]{\csname #1\endcsname\input{#1}}`, body: `\zzgo{other}`,
		extra: map[string]string{"zzlive.tex": `\zzfile`}, check: notUnused("zzlive", "zzfile")},
	{name: "2.02 verbatim environment", preamble: zzlive + `\NewDocumentEnvironment{zzshow}{v}{#1}{}`, body: "\\begin{zzshow}|%|\\zzlive\n\\end{zzshow}",
		check: notUnused("zzlive")},
	{name: "2.03 hexadecimal catcode", preamble: zzlive, body: "\\catcode\"25=12\\relax %\\zzlive", check: notUnused("zzlive")},
	{name: "2.04 four carets", preamble: zzlive, body: `^^^^005czzlive`, check: notUnused("zzlive")},
	{name: "2.05 arrow in the parameters", preamble: "\\def\\zzpick#1->{A}\n\\ifdefined\\zzabsent\n\\def\\zzpick#1{->A}\n\\fi", body: `\zzpick B->`,
		check: both(notPlain("zzpick"), func(t *testing.T, report macrosOutput) {
			t.Helper()
			for _, d := range macroNamed(t, report, "zzpick").Definitions {
				if d.InForce == "yes" {
					t.Errorf("line %d is marked in force", d.Line)
				}
			}
		})},
	{name: "2.06 next-invocation hook", preamble: "\\def\\zzpick{A}\n\\AddToHookNext{begindocument/end}{\\def\\zzpick{B}}", body: `\zzpick`,
		check: definitionShown("zzpick", 3, 0, "B")},
	{name: "2.06 after the preamble", preamble: "\\usepackage{etoolbox}\\def\\zzpick{A}\n\\AfterEndPreamble{\\def\\zzpick{B}}", body: `\zzpick`,
		check: definitionShown("zzpick", 3, 0, "B")},
	{name: "2.07 earlier definition", preamble: "\\ifdefined\\relax\n\\def\\zzpick{A}\n\\edef\\zzsaved{\\zzpick}\n\\ifdefined\\relax\n\\def\\zzpick{B}\n\\fi\n\\fi",
		body: `\zzsaved\zzpick`, check: both(notPlain("zzpick"), func(t *testing.T, report macrosOutput) {
			t.Helper()
			if !macroNamed(t, report, "zzpick").Twice {
				t.Error(`\zzpick is not listed as defined twice`)
			}
		})},
	{name: "2.08 temporary redefinition", preamble: "\\def\\zzsrc{A}\n\\let\\zzcopy\\zzsrc\n{\\def\\zzsrc{B}\\xdef\\zzout{\\zzcopy}}", body: `\zzout`,
		check: notPlain("zzcopy")},
	{name: "2.09 compared argument", preamble: `\def\zzmark{!}\def\zztest#1{\ifx#1!Y\else N\fi}\def\zzouter#1{\zztest{#1}}\def\zzother{!}`,
		body: `\zztest{\zzmark}\zzouter\zzother`, check: notPlain("zzmark", "zzother")},
	{name: "2.10 control symbol", preamble: `\def\? {A}`, body: `\? X`, check: func(t *testing.T, report macrosOutput) {
		t.Helper()
		if m := macroNamed(t, report, "?"); m.Signature != " " || m.Grade == "plain" {
			t.Errorf("signature %q, %s", m.Signature, m.Grade)
		}
	}},
	{name: "2.11 toggle and newif", preamble: "\\usepackage{etoolbox}\n\\newif\\ifzz\n\\newtoggle{zz}\n\\toggletrue{zz}\n\\newbool{zzb}\\booltrue{zzb}", body: `\iftoggle{zz}{Y}{N}`,
		check: func(t *testing.T, report macrosOutput) {
			t.Helper()
			want := map[string]string{"newif ifzz": "false", "toggle zz": "true", "toggle zzb": "true"}
			for _, sw := range report.Switches {
				if value, ok := want[sw.Kind+" "+sw.Name]; ok && sw.Value != value {
					t.Errorf("%s %s is %s", sw.Kind, sw.Name, sw.Value)
				}
			}
		}},
}

// casePaper writes the case's paper and gives its main file.
func casePaper(t *testing.T, test reviewCase) string {
	t.Helper()
	paper := t.TempDir()
	if test.file == "" {
		test.file = "main.tex"
	}
	files := map[string]string{test.file: "\\documentclass{article}\n" + test.preamble + "\n\\begin{document}\n" + test.body + "\n\\end{document}\n"}
	for name, content := range test.extra {
		files[name] = content
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(paper, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(paper, test.file)
}

// inCleanProcess reruns the test in a process of its own: an earlier test's command.KillTree leaves
// command.Stopping() true. It reports whether the caller is that process.
func inCleanProcess(t *testing.T) bool {
	t.Helper()
	if testing.Short() {
		t.Skip("runs LuaLaTeX")
	}
	if _, err := exec.LookPath(papersource.DefaultEngine()); err != nil {
		t.Skip("lualatex not available: " + err.Error())
	}
	if os.Getenv("RELATEX_MACROS_TEST") != t.Name() {
		t.Parallel() // the processes share nothing
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), "RELATEX_MACROS_TEST="+t.Name())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("subprocess failed: %v\n%s", err, out)
		}
		return false
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", "")
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	return true
}

func TestMacrosReviewFindings(t *testing.T)     { reviewedPart(t, 0) }
func TestMacrosReviewFindingsMore(t *testing.T) { reviewedPart(t, 1) }
func TestMacrosReviewFindingsLast(t *testing.T) { reviewedPart(t, 2) }

// reviewedPart runs every third case, so that three processes share them.
func reviewedPart(t *testing.T, part int) {
	if !inCleanProcess(t) {
		return
	}
	for index, test := range reviewCases {
		if index%3 != part {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			main := casePaper(t, test)
			if status := Run(repositoryRoot(t), []string{"macros", main, "--json"}, &out, os.Stderr); status != 0 {
				t.Fatalf("status %d: %s", status, out.String())
			}
			test.check(t, decodeMacros(t, out.Bytes()))
		})
	}
}

// TestMacrosTextEscapesControlCharacters: a byte of the source never reaches the terminal as an instruction.
func TestMacrosTextEscapesControlCharacters(t *testing.T) {
	if !inCleanProcess(t) {
		return
	}
	var out bytes.Buffer
	main := casePaper(t, reviewCase{body: "\\def\\zzmessage{A\x1b[31mB}"})
	if status := Run(repositoryRoot(t), []string{"macros", main}, &out, os.Stderr); status != 0 {
		t.Fatalf("status %d: %s", status, out.String())
	}
	if strings.ContainsRune(out.String(), 0x1b) || !strings.Contains(out.String(), `\x1b`) {
		t.Errorf("control character in the report: %q", out.String())
	}
}

// TestMacrosRefusals: a main file name TeX would read as another, and a scratch folder inside the paper, stop the
// command before anything is made.
func TestMacrosRefusals(t *testing.T) {
	if !inCleanProcess(t) {
		return
	}
	var out bytes.Buffer
	errorsTo, err := os.Create(filepath.Join(t.TempDir(), "errors"))
	if err != nil {
		t.Fatal(err)
	}
	said := func(text string) bool {
		data, err := os.ReadFile(errorsTo.Name())
		return err == nil && (strings.Contains(string(data), text) || strings.Contains(out.String(), text))
	}
	main := casePaper(t, reviewCase{file: "draft^^41.tex"})
	if status := Run(repositoryRoot(t), []string{"macros", main}, &out, errorsTo); status == 0 || !said("^^") {
		t.Errorf("status %d: %s", status, out.String())
	}
	out.Reset()
	main = casePaper(t, reviewCase{})
	t.Setenv("RELATEX_PROJECTS_DIR", filepath.Join(filepath.Dir(main), "scratch"))
	if status := Run(repositoryRoot(t), []string{"macros", main}, &out, errorsTo); status == 0 || !said("RELATEX_PROJECTS_DIR") {
		t.Errorf("status %d: %s", status, out.String())
	}
	if entries, err := os.ReadDir(filepath.Dir(main)); err != nil || len(entries) != 1 {
		t.Errorf("the paper's folder: %v %v", entries, err)
	}
}
