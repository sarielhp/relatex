package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const abstractNotePaper = `\documentclass[aip,jcp,reprint,twocolumn]{revtex4-2}
\begin{document}
\title{Tt}
\author{A. B}
\affiliation{Somewhere}
\begin{abstract}
First para.\\
Second para.\setcounter{mpfootnote}{1}\footnote{For Context.}
\end{abstract}
\maketitle
\section{Introduction}
Body text here.
\end{document}
`

// A footnote inside a revtex abstract is typed as a note: its mark stays in the abstract text as a
// note call linked to a footnote body, and no unlinked-call diagnostic is raised.
func TestRevtexAbstractFootnoteIsATypedNote(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX or OCR run: the full gate runs it (go test without -short)")
	}
	binary, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "relatex"))
	if err == nil {
		_, err = os.Stat(binary)
	}
	if err != nil {
		t.Skip("build/relatex not built")
	}
	if _, lookErr := exec.LookPath("lualatex"); lookErr != nil {
		t.Skip("lualatex not installed")
	}
	directory := t.TempDir()
	source := filepath.Join(directory, "m.tex")
	if err = os.WriteFile(source, []byte(abstractNotePaper), 0o644); err != nil {
		t.Fatal(err)
	}
	message, err := exec.Command(binary, "convert", source, "--html", "-o", filepath.Join(directory, "out")).CombinedOutput()
	if err != nil {
		t.Fatalf("convert: %v: %s", err, message)
	}
	page, err := os.ReadFile(filepath.Join(directory, "out", "html", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-kind="note_reference"`, `role="doc-footnote"`, "For Context."} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}
