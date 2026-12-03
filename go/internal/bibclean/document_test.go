package bibclean

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordedDocumentMacros(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("shared/book_notations.tex", `% \def\Comment{commented out}
\newcommand{\template}[1]{\def\Nested{hidden}}
\iffalse\def\Conditional{never}\fi
\begingroup\def\Local{no}\endgroup
\verb|\def\Example{not a definition}|
\def\Alias{old}\let\Alias\relax
\def\Maybe{old}\ifx\a\b\def\Maybe{new}\fi
\providecommand{\Frechet}{Fr\'{e}chet\xspace}%
\newcommand*{\Town}[0]{Z\"{u}rich}
\def\AuthorName{P. Indyk}
\def\Conflict{first}
\def\WithArg#1{wrong}
\def\Exec{\input{anything}}
\def\Cycle{\Cycle}
\def\Redirect{#raw}
\endinput
\def\PastEnd{late}`)
	write("book/chapter.sty", `\def\Conflict{second}\def\Override{source}`)
	write("book/MAIN.TEX", `\def\Upper{Found}\begin{document}\def\InBody{body}`)
	write("other.tex", `\def\Unrecorded{no}`)
	write("book/data.bib", `\def\NotTeX{no}`)
	outside := filepath.Join(t.TempDir(), "elsewhere.tex")
	if err := os.WriteFile(outside, []byte(`\def\External{no}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "book", "link.tex")); err != nil {
		t.Fatal(err)
	}
	write("book.fls", "PWD /old/build/book\r\nINPUT ../shared/book_notations.tex\nINPUT /old/build/shared/book_notations.tex\n"+
		"INPUT /old/build/book/chapter.sty\nINPUT MAIN.TEX\nINPUT data.bib\nINPUT link.tex\nINPUT "+outside+"\nOUTPUT other.tex\n")
	defs := ReadDocumentMacros(filepath.Join(root, "book.fls"), root, "book")
	if defs["Upper"] != "Found" {
		t.Fatalf("missing definition from MAIN.TEX: %v", defs)
	}
	opts := Options{All: true, Document: defs}
	entry := `@preamble{"\def\Override{bibliography}"}
@article{i-annaf-02, author={\AuthorName}, title={Approximate {\Frechet}~distance in \Town{} by \Override}}`
	out, report, err := CleanInputs([]Input{{Name: "book.bib", Data: entry}}, opts)
	if err != nil || report.Converted != 1 || !strings.Contains(out, "{#[Fréchet]}~distance in Zürich by bibliography") ||
		!strings.Contains(out, "P. Indyk") {
		t.Fatalf("book entry: %s %+v %v", out, report, err)
	}
	for name := range strings.FieldsSeq("Comment Nested Conditional Local Example Alias Maybe Conflict WithArg Exec Cycle Redirect PastEnd InBody Unrecorded NotTeX External") {
		bib := `@book{k,title={\` + name + `}}`
		_, report, err := CleanInputs([]Input{{Name: "refs.bib", Data: bib}}, opts)
		if err != nil || report.Unconverted != 1 || report.Entries[0].Reasons[0].Name != `\`+name {
			t.Errorf("expected unresolved %s: %+v %v", name, report, err)
		}
	}
}

func TestDocumentXspaceAtCallSite(t *testing.T) {
	defs := DocumentMacros{}
	defs.addSource(`\newcommand{\Name}{Fr\'{e}chet\xspace}\def\Plain{plain}\def\Accent{caf{\'e}}\def\Spaced{ hi }`)
	for _, tc := range []struct{ field, want string }{
		{`\Name distance`, "Fréchet distance"},
		{`\Name , \Name.`, "Fréchet, Fréchet."},
		{`\Name{}like`, "Fréchetlike"},
		{`\Name~distance`, "Fréchet~distance"},
		{`\Name-\Name`, "Fréchet-Fréchet"},
		{`\Name\Plain`, "Fréchet plain"},
		{`\Accent,\Spaced!`, "café, hi !"},
		{`\Plain word`, "plainword"},
		{`\Plain{} word`, "plain word"},
	} {
		raw := `@misc{k,note={` + tc.field + `}}`
		out, report, err := CleanInputs([]Input{{Name: "refs.bib", Data: raw}}, Options{All: true, Document: defs})
		if err != nil || report.Converted != 1 || !strings.Contains(out, "note = {"+tc.want+"}") {
			t.Errorf("%s: got %s %+v %v", tc.field, out, report, err)
		}
	}
}

func TestPreambleAliasPreservesXspaceGroupBoundary(t *testing.T) {
	raw := `@preamble{"\def\Alias{\Name}\def\Site{example.org}"}
@misc{k,note={\Alias{}word, \Alias word},url={https://\Site{}/page}}`
	out, report, err := CleanInputs([]Input{{Data: raw}}, Options{All: true, Document: DocumentMacros{"Name": `Text\xspace`}})
	if err != nil || report.Converted != 1 || !strings.Contains(out, "note = {Textword, Text word}") ||
		!strings.Contains(out, "url = {https://example.org/page}") {
		t.Fatalf("alias expansion: %s %+v %v", out, report, err)
	}
}

func TestVerbPercentLeavesFollowingDefinitionsVisible(t *testing.T) {
	defs := DocumentMacros{}
	defs.addSource(`\setbox0=\hbox{\verb|%|}\def\AfterBox{one}
\verb*%\def\Literal{hidden}%\def\AfterStar{two}% \def\Comment{hidden}
\verb§%§\def\Last{three}`)
	if len(defs) != 3 || defs["AfterBox"] != "one" || defs["AfterStar"] != "two" || defs["Last"] != "three" {
		t.Fatalf("definitions around literal percent signs: %v", defs)
	}
}

func TestVerbAtDelimiter(t *testing.T) {
	defs := DocumentMacros{}
	defs.addSource(`\verb@%@\def\After{visible}% \def\Comment{hidden}`)
	if len(defs) != 1 || defs["After"] != "visible" {
		t.Errorf("definitions after @-delimited verb: %v", defs)
	}
}

func TestDocumentRedefinitionsInOneSource(t *testing.T) {
	defs := DocumentMacros{}
	defs.addSource(`\newcommand{\Name}{First}\renewcommand{\Name}{Second}
\newcommand{\Robust}{Old}\DeclareRobustCommand *{\Robust}[0]{New}
\def\Again{old}\def\Again{new}
\providecommand{\Name}{Fallback}
\def\Takes{old}\DeclareRobustCommand{\Takes}[1]{Ignored}
\def\Optional{old}\DeclareRobustCommand{\Optional}[1][default]{Ignored}
\def\Maybe{old}\ifx\a\b\renewcommand{\Maybe}{Conditional}\fi`)
	for name, want := range map[string]string{"Name": "Second", "Robust": "New", "Again": "new", "Takes": "", "Optional": "", "Maybe": ""} {
		if defs[name] != want {
			t.Errorf("%s = %q, want %q", name, defs[name], want)
		}
	}
}

func TestPreambleEnvironmentResumesAtMatchingEnd(t *testing.T) {
	defs := DocumentMacros{}
	defs.addSource(`\begin{filecontents*}{example.tex}
\def\Hidden{no}
\begin{document}\endinput
\end{filecontents*}
\begin{outer}\begin{outer}\end{outer}\def\Nested{no}\end{outer}
\def\Visible{yes}
\begin {document}\def\Late{no}`)
	if len(defs) != 1 || defs["Visible"] != "yes" {
		t.Errorf("preamble definitions = %v", defs)
	}
}

func TestCommentPreservesControlWordButJoinsText(t *testing.T) {
	defs := DocumentMacros{}
	defs.addSource(`\def\Pick{old}
\def\Pick% a delimited macro
   END{word}
\def\Joined{some% remove the end of line
   thing}`)
	if defs["Pick"] != "" || defs["PickEND"] != "" || defs["Joined"] != "something" {
		t.Errorf("definitions after comments = %v", defs)
	}
}

func TestXspaceUsesNormalMacroPrecedence(t *testing.T) {
	defs := DocumentMacros{"Name": `Text\xspace`, "Word": ".", "Stop": "word", "ae": "."}
	preamble := `@preamble{"\DeclareRobustCommand{\Word}{distance}\def\Stop{,}\def\Alias{\Word}\def\Loop{\Loop}\def\ae{!}"}`
	for _, tc := range []struct{ next, want string }{
		{`\Word`, "Text distance"}, {`\Stop`, "Text,"}, {`\Alias`, "Text distance"}, {`\ae`, "Text æ"},
	} {
		raw := preamble + `@misc{k,note={\Name` + tc.next + `}}`
		out, report, err := CleanInputs([]Input{{Data: raw}}, Options{All: true, Document: defs})
		if err != nil || report.Converted != 1 || !strings.Contains(out, "note = {"+tc.want+"}") {
			t.Errorf("%s: got %s %+v %v", tc.next, out, report, err)
		}
	}
	_, report, err := CleanInputs([]Input{{Data: preamble + `@misc{k,note={\Name\Loop}}`}}, Options{All: true, Document: defs})
	if err != nil || report.Unconverted != 1 || report.Entries[0].Reasons[0].Kind != "non_plain_macro" {
		t.Errorf("recursive preamble command: %+v %v", report, err)
	}
}
