package a11ylint

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

func TestDiscardedFigureDescriptionAtWrapperCall(t *testing.T) {
	directory := writeTree(t, map[string]string{
		"main.tex":         "\\usepackage{diffyqssetup}\n\\input{chapter}",
		"diffyqssetup.sty": `\newcommand{\diffyincludegraphics}[4]{\includegraphics[#1]{figures/#3}}`,
		"chapter.tex": `% \diffyincludegraphics{}{}{hidden}{Comment text}
\diffyincludegraphics{width=3in}{width=4.5in}{slope}{%
 Three {red} lines converge at $x=0$.}
\diffyincludegraphics{alt={A curve}}{}{already}{Alternative text}
\diffyincludegraphics{artifact}{}{ornament}{An ornament}
\diffyincludegraphics{}{}{blank}{ }
\diffyincludegraphics{}{}{draft}{A reviewed image}
\diffyincludegraphics{}{}{partial}
`,
	})
	files, err := Load(directory, "main.tex")
	if err != nil {
		t.Fatal(err)
	}
	paper := Paper{Files: files, Sidecar: &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{"draft": {Alt: "Reviewed"}}}}
	var hints []Item
	for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
		if strings.Contains(item.Message, "discards argument") {
			hints = append(hints, item)
		}
	}
	if len(hints) != 1 {
		t.Fatalf("got discarded-description hints %+v", hints)
	}
	item := hints[0]
	if item.File != "chapter.tex" || item.Line != 2 || item.Target != "figures/slope" || !item.Advisory ||
		!strings.Contains(item.Message, `\diffyincludegraphics discards argument #4`) || !strings.Contains(item.Fix, "alt={#4}") {
		t.Errorf("wrong placement or advice %+v", item)
	}
}

func TestDiscardedDescriptionRequiresAnUnusedGraphicArgument(t *testing.T) {
	source := `\newcommand{\used}[2]{\includegraphics[alt={#2}]{#1}}
\newcommand{\plain}[2]{\textit{#1}}
\newcommand{\plot}[3][scale=1]{\includegraphics[#1]{#3}}
\used{plot}{A rising line}
\plain{plot}{Unused prose}
\plot{Sine wave}{wave}
\plot[width=5in]{width=2in}{axes}
\plot{2.5cm}{grid}
\plotExtra{Another graph}{graph}
\verb|\plot{Text in an example}{example}|
\newcommand{\never}{\plot{Unused template}{unused}}`
	file := newFile("curves.tex", source)
	hints := discardedDescriptionItems(file, macros([]*File{file}), nil)
	if len(hints) != 1 || hints[0].Line != 6 || !strings.Contains(hints[0].Fix, "alt={#2}") {
		t.Errorf("discarded description hints %+v", hints)
	}
}

func TestDiscardedDescriptionRequiresProseOrMarker(t *testing.T) {
	for _, tc := range []struct {
		value string
		hint  bool
	}{
		{"2 cm", false}, {"clip", false}, {"overview", false}, {"clip, keepaspectratio", false},
		{"clip, width=2 cm", false}, {"width=2 cm, height=3 cm", false}, {"plot-file.pdf", false},
		{"A curve", true}, {"final trajectory", true}, {"Peaks, valleys and plateaus", true}, {`\Description{Overview}`, true},
	} {
		file := newFile("fig.tex", `\newcommand{\plot}[2]{\includegraphics{#1}}\plot{curve}{`+tc.value+`}`)
		items := discardedDescriptionItems(file, macros([]*File{file}), nil)
		if len(items) > 1 || (len(items) == 1) != tc.hint {
			t.Errorf("%q: hints %+v", tc.value, items)
		}
	}
}

func TestDiscardedDescriptionUsesOptionalDefault(t *testing.T) {
	file := newFile("fig.tex", `\newcommand{\plot}[3][alt={A curve}]{\includegraphics[#1]{#2}}
\plot{covered}{A rising line}
\plot[]{empty}{An empty override}
\plot[width=2cm]{width}{An explicit override}
\plot[alt={Falling}]{other}{Another line}
\newcommand{\pic}[2][Unused default]{\includegraphics{#2}}
\pic{implicit}`)
	items := discardedDescriptionItems(file, macros([]*File{file}), nil)
	if len(items) != 2 || items[0].Target != "empty" || items[1].Target != "width" {
		t.Errorf("optional graphic descriptions: %+v", items)
	}
}

func TestDiscardedDescriptionIgnoresUnexecutedCalls(t *testing.T) {
	source := `\newcommand{\plot}[2]{\includegraphics{#1}}
\newcommand{\omitarg}[2][]{}
\omitarg{\plot{discarded}{A rising line}}
\omitarg[\plot{optional}{A rising line}]{}
\omitarg{\begin{verbatim}}
`
	var expanded strings.Builder
	expanded.WriteString(source)
	for _, env := range []string{"verbatim", "verbatim*", "Verbatim", "lstlisting", "minted", "comment"} {
		expanded.WriteString("\\begin{" + env + "}\n" + `\plot{literal}{A rising line}` + "\n\\end{" + env + "}\n")
	}
	file := newFile("fig.tex", expanded.String()+`\plot{real}{A rising line}`)
	items := discardedDescriptionItems(file, macros([]*File{file}), nil)
	if len(items) != 1 || items[0].Target != "real" {
		t.Errorf("expected only the executed call: %+v", items)
	}
}

func TestDiscardedDescriptionInsideTexttt(t *testing.T) {
	file := newFile("fig.tex", `\newcommand{\plot}[2]{\includegraphics{#1}}
\lstinline|\texttt{\plot{example}{A rising line}}|
\texttt{\plot{curve}{A rising line}}`)
	items := discardedDescriptionItems(file, macros([]*File{file}), nil)
	if len(items) != 1 || items[0].Target != "curve" || items[0].Line != 3 {
		t.Errorf("expected a hint for the typeset graphic: %+v", items)
	}
}

func TestDiscardedDescriptionAfterLiteralVerb(t *testing.T) {
	file := newFile("fig.tex", `\newcommand{\plot}[2]{\includegraphics{#1}}
\verb|\verb+|\plot{real}{A rising line}+\verb|\plot{example}{A falling line}|`)
	items := discardedDescriptionItems(file, macros([]*File{file}), nil)
	if len(items) != 1 || items[0].Target != "real" {
		t.Errorf("expected a hint for the call between literals: %+v", items)
	}
}

func TestDiscardedDescriptionVerbDelimiters(t *testing.T) {
	for _, line := range []string{
		`\verb@\plot{example}{A falling line}@ \plot{real}{A rising line}`,
		`\verb|%| \plot{real}{A rising line} % \plot{comment}{A falling line}`,
	} {
		file := newFile("fig.tex", `\newcommand{\plot}[2]{\includegraphics{#1}}`+"\n"+line)
		items := discardedDescriptionItems(file, macros([]*File{file}), nil)
		if len(items) != 1 || items[0].Target != "real" || items[0].Line != 2 {
			t.Errorf("%q: expected only the real call on line 2, got %+v", line, items)
		}
	}
}
