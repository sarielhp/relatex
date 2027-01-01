package a11ylint

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

func paperOf(t *testing.T, directory string) Paper {
	t.Helper()
	files, err := Load(directory, "main.tex")
	if err != nil {
		t.Fatal(err)
	}
	return Paper{Files: files, Sidecar: &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{}}, Directory: directory}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A paper that shares its preamble by a link, to the file or to its directory: the review copy wrote its marks into the shared file.
func TestTheReviewCopyWritesThroughNoLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links")
	}
	root := t.TempDir()
	const preamble = "\\documentclass{article}\n"
	put(t, filepath.Join(root, "shared", "prefix.tex"), preamble)
	put(t, filepath.Join(root, "shared", "other.tex"), "Other.\n")
	put(t, filepath.Join(root, "notes.md"), "Mine.\n")
	for name, form := range map[string]struct{ link, target, input string }{
		"file":      {"prefix.tex", "../shared/prefix.tex", "prefix"},
		"directory": {"common", "../shared", "common/prefix"},
	} {
		paper, copied := filepath.Join(root, name), filepath.Join(root, "far", "away", name)
		put(t, filepath.Join(paper, "main.tex"), "\\input{"+form.input+"}\n\\begin{document}\nHello.\n\\end{document}\n")
		for link, target := range map[string]string{form.link: form.target, ReviewFile: "../notes.md"} {
			if err := os.Symlink(target, filepath.Join(paper, link)); err != nil {
				t.Fatal(err)
			}
		}
		items := Lint(paperOf(t, paper), Options{Root: "../../.."})
		if _, err := Annotate(paperOf(t, paper), items, paper, copied, nil); err != nil {
			t.Fatal(err)
		}
		if got := read(t, filepath.Join(root, "shared", "prefix.tex")); got != preamble {
			t.Errorf("%s: the shared file became %q", name, got)
		}
		if got := read(t, filepath.Join(root, "notes.md")); got != "Mine.\n" {
			t.Errorf("%s: a file of the author became %q", name, got)
		}
		if got := read(t, filepath.Join(copied, form.input+".tex")); !strings.Contains(got, MarkPrefix) {
			t.Errorf("%s: no mark in the copy: %q", name, got)
		}
	}
	if got := read(t, filepath.Join(root, "far", "away", "directory", "common", "other.tex")); got != "Other.\n" {
		t.Errorf("a file beside the marked one is not in the copy: %q", got)
	}
}

// What else stands on the line of the package, or below it, stays.
func TestTheLanguageIsAddedToTheLine(t *testing.T) {
	const body = "\n\\begin{document}\nThe text of the paper is in the language of the author and of the readers.\n\\end{document}\n"
	for preamble, want := range map[string]string{
		"\\documentclass{article}\n\\usepackage{babel}\\newcommand{\\answer}{42} % mine":    `\usepackage[english]{babel}\newcommand{\answer}{42} % mine`,
		"\\documentclass{article}\n\\usepackage[shorthands=off]{babel}":                     `\usepackage[shorthands=off,english]{babel}`,
		"\\DocumentMetadata{\n  pdfstandard=ua-2,\n  tagging=on}\n\\documentclass{article}": `\DocumentMetadata{lang=en,`,
		"\\DocumentMetadata{}\n\\documentclass{article}\n":                                  `\DocumentMetadata{lang=en}`,
	} {
		file := newFile("main.tex", preamble+body)
		items := languageItems([]*File{file})
		if len(items) != 1 || items[0].Suggestion != want {
			t.Errorf("%q: %+v, want %q", preamble, items, want)
			continue
		}
		patch, err := Patch(Paper{Files: []*File{file}}, items)
		if err != nil || !strings.Contains(patch, "\n+"+want+"\n") || strings.Count(patch, "\n-") != 1 {
			t.Errorf("%q: patch %q %v", preamble, patch, err)
		}
	}
}

// A placeholder given to a command with options of its own replaced them: the picture changed its size.
func TestAPlaceholderKeepsTheOptionsOfTheCommand(t *testing.T) {
	const source = "\\newcommand{\\pic}[2][width=12mm]{%\n  \\includegraphics[#1]{#2}}\n\\begin{document}\n\\pic{a.pdf}\n\\pic[height=1cm]{a.pdf}\n\\end{document}\n"
	file := newFile("main.tex", source)
	context := annotation{sidecar: &figdesc.Sidecar{}, keys: true, commands: graphicCommands(macros([]*File{file})), presets: macros([]*File{file})}
	for call, want := range map[string]string{`\pic{a.pdf}`: "[width=12mm, alt={TODO: describe a.pdf}]", `\pic[height`: ", alt={TODO: describe a.pdf}"} {
		change, ok := placeholderEdit(file, &Mark{Item: Item{Kind: "figure", Target: "a.pdf", Offset: strings.Index(source, call)}}, context)
		if !ok || change.text != want {
			t.Errorf("%s: %q %v, want %q", call, change.text, ok, want)
		}
	}
}

// A \relatexalt in a subfigure describes that subfigure, one outside of them the whole figure; a hint for the figure's label describes it too.
func TestWhatDescribesTheSubfigures(t *testing.T) {
	const alt = `\relatexalt{A letter.}{}`
	figure := func(first, second, outside string) string {
		return "\\begin{document}\n\\begin{figure}\n\\begin{subfigure}{3cm}\n\\includegraphics{a.pdf}\n" + first + "\n\\end{subfigure}\n\\subfloat[b]{\\includegraphics{b.pdf}" +
			second + "}\n" + outside + "\n\\label{fig:l}\n\\end{figure}\n\\end{document}\n"
	}
	for name, form := range map[string]struct {
		source  string
		missing []string
	}{
		"none":        {figure("", "", ""), []string{"a.pdf", "b.pdf"}},
		"the first":   {figure(alt, "", ""), []string{"b.pdf"}},
		"the second":  {figure("", alt, ""), []string{"a.pdf"}},
		"both":        {figure(alt, alt, ""), nil},
		"the figure":  {figure("", "", alt), nil},
		"a hint":      {"%% relatex alt: fig:l = \"Two letters.\"\n" + figure("", "", ""), nil},
		"other label": {"%% relatex alt: fig:m = \"Two letters.\"\n" + figure("", "", ""), []string{"a.pdf", "b.pdf"}},
	} {
		directory := t.TempDir()
		put(t, filepath.Join(directory, "main.tex"), form.source)
		var missing []string
		for _, item := range Lint(paperOf(t, directory), Options{Root: "../../.."}) {
			if item.Kind == "figure" {
				missing = append(missing, item.Target)
			}
		}
		if strings.Join(missing, " ") != strings.Join(form.missing, " ") {
			t.Errorf("%s: without description %v, want %v", name, missing, form.missing)
		}
	}
}
