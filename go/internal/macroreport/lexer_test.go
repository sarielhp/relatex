package macroreport

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// commands are the control words of the tokens, and verbatims the texts read with other catcodes.
func commands(tokens []tok) (words, verbatims []string) {
	for _, t := range tokens {
		switch t.kind {
		case command:
			words = append(words, t.text)
		case verbatim:
			verbatims = append(verbatims, t.text)
		}
	}
	return words, verbatims
}

func TestLex(t *testing.T) {
	for _, test := range []struct {
		name, source     string
		style            bool
		words, verbatims []string
	}{
		{name: "comment", source: "\\a % \\b\n\\c", words: []string{"a", "c"}},
		{name: "escaped percent", source: `\% \a`, words: []string{"%", "a"}},
		{name: "brace in comment", source: "\\RegVer{%}\n\\x}", words: []string{"RegVer", "x"}},
		{name: "empty line", source: "\\a\n\n\\b", words: []string{"a", "par", "b"}},
		{name: "at outside a style", source: `\a@b`, words: []string{"a"}},
		{name: "at in a style", source: `\a@b`, style: true, words: []string{"a@b"}},
		{name: "makeatletter", source: `\makeatletter\a@b\makeatother\c@d`, words: []string{"makeatletter", "a@b", "makeatother", "c"}},
		{name: "expl", source: `\ExplSyntaxOn \a_b:n \ExplSyntaxOff`, words: []string{"ExplSyntaxOn", "a_b:n", "ExplSyntaxOff"}},
		{name: "verb", source: `\verb|\a%| \b \verb*+{+`, words: []string{"verb", "b", "verb"}, verbatims: []string{`\a%`, "{"}},
		{name: "lstinline", source: `\lstinline[language=C]{x\y} \b`, words: []string{"lstinline", "b"}, verbatims: []string{"language=C", `x\y`}},
		{name: "mintinline", source: `\mintinline{tex}|\a| \b`, words: []string{"mintinline", "b"}, verbatims: []string{"tex", `\a`}},
		{name: "url", source: `\url{a%b#c} \d`, words: []string{"url", "d"}, verbatims: []string{"a%b#c"}},
		{name: "verbatim", source: "\\begin{verbatim}\n\\a %\n\\end{verbatim}\\b", words: []string{"begin", "end", "b"},
			verbatims: []string{"\n\\a %\n"}},
		{name: "letters beyond ASCII", source: `\é x`, words: []string{"é"}},
	} {
		words, verbatims := commands(lex(test.source, test.style, nil))
		if !slices.Equal(words, test.words) || !slices.Equal(verbatims, test.verbatims) {
			t.Errorf("%s: commands %q verbatim %q, want %q and %q", test.name, words, verbatims, test.words, test.verbatims)
		}
	}
}

func TestLexKeepsLines(t *testing.T) {
	tokens := lex("a % x\n\\b\n\\begin{verbatim}\nq\n\\end{verbatim}\n\\c", false, nil)
	for _, token := range tokens {
		if want, ok := map[string]int{"b": 2, "c": 6}[token.text]; ok && token.kind == command && token.line != want {
			t.Errorf("\\%s on line %d, want %d", token.text, token.line, want)
		}
	}
}

// scanned reads one main file without TeX.
func scanned(t *testing.T, source string) *scanner {
	t.Helper()
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "main.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newScanner(&Project{Directory: directory, Main: "main.tex"}, nil)
	s.scan()
	return s
}

func TestDefinitions(t *testing.T) {
	for _, test := range []struct {
		source, name, by, body, grade string
		args                          int
	}{
		{`\newcommand{\a}{x}`, "a", `\newcommand`, "x", "plain", 0},
		{`\newcommand*\a[2][d]{#1#2}`, "a", `\newcommand*`, "#1#2", "optional", 1},
		{`\def\a#1.{#1}`, "a", `\def`, "#1", "reads ahead", 1},
		{`\long\def\a#1#2{\ifx#1\empty\fi}`, "a", `\def`, `\ifx#1\empty\fi`, "conditional", 2},
		{`\let\a=\b`, "a", `\let`, `\b`, "plain", 0},
		{`\DeclareMathOperator*{\a}{arg\,max}`, "a", `\DeclareMathOperator*`, `\operatorname*{arg\,max}`, "plain", 0},
		{`\NewDocumentCommand{\a}{s m O{x}}{#2}`, "a", `\NewDocumentCommand`, "#2", "optional", 1},
		{`\newenvironment{a}[1]{\begin{center}#1}{\end{center}}`, "env:a", `\newenvironment`, `\begin{center}#1…\end{center}`, "plain", 1},
		{`\newtheorem{a}[b]{A name}`, "env:a", `\newtheorem`, "A name", "plain", 0},
		{`\expandafter\def\csname a\endcsname{x}`, "a", `\def`, "x", "plain", 0},
		{`\newcommand{\a}{\setcounter{page}{1}}`, "a", `\newcommand`, `\setcounter{page}{1}`, "assigns", 0},
		{`\newcommand{\a}[1]{\newcommand{#1}{x}}`, "a", `\newcommand`, `\newcommand{#1}{x}`, "defines", 1},
		{`\newcommand{\a}{\xspace}`, "a", `\newcommand`, `\xspace`, "reads ahead", 0},
		{`\newcommand{\a}{\catcode 64=11}`, "a", `\newcommand`, `\catcode 64=11`, "catcodes", 0},
	} {
		s := scanned(t, test.source)
		if len(s.defs) == 0 {
			t.Errorf("%s: no definition", test.source)
			continue
		}
		d := s.defs[0]
		got, _ := grade(d, s.conditionals)
		if d.Name != test.name || d.By != test.by || d.Body != test.body || d.Args != test.args || got != test.grade {
			t.Errorf("%s: %s %s %q %d args %s, want %s %s %q %d args %s", test.source, d.By, d.Name, d.Body, d.Args, got,
				test.by, test.name, test.body, test.args, test.grade)
		}
	}
}

func TestConditionsAndUses(t *testing.T) {
	s := scanned(t, strings.Join([]string{
		`\iffalse \newcommand{\gone}{} \fi`,
		`\newif\iffull`,
		`\iffull \newcommand{\a}{1} \else \newcommand{\a}{\b} \fi`,
		`\begin{document}`,
		`\a \csname c\endcsname % \d`,
		`\verb|\e|`,
		`\end{document}`,
	}, "\n"))
	var names []string
	for _, d := range s.defs {
		names = append(names, d.Name)
	}
	if want := []string{"iffull", "a", "a"}; !slices.Equal(names, want) {
		t.Fatalf("definitions %q, want %q", names, want)
	}
	if !branches(s.defs[1], s.defs[2]) || s.defs[1].Conditions[0].Test != `\iffull` || s.defs[1].InText {
		t.Errorf("conditions %+v and %+v", s.defs[1].Conditions, s.defs[2].Conditions)
	}
	used := map[string]int{}
	for _, use := range s.uses {
		used[use.Name]++
	}
	if used["a"] != 1 || used["b"] != 1 || used["c"] != 1 || used["d"] != 0 || used["e"] != 0 || used["gone"] != 0 {
		t.Errorf("uses %v", used)
	}
}
