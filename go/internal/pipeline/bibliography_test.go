package pipeline

import (
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/bibstyle"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/ojson"
)

func TestBibliographyCacheTracksRecordedTextMacros(t *testing.T) {
	root := t.TempDir()
	putFile(t, root, bibstyle.Library+"/house.typ", "#let style = none")
	putFile(t, root, "probe/external/output/paper.aux", `\bibstyle{house}\bibdata{refs}`)
	putFile(t, root, "probe/external/output/paper.fls", "INPUT ../shared/notation.tex\n")
	putFile(t, root, "probe/input/files/book/refs.bib", `@book{k,title={\Name}}`)
	c := &conversion{options: Options{Formats: []string{"typst-source"}, Root: root}, probe: filepath.Join(root, "probe"),
		pdf: filepath.Join(root, "probe/external/output/paper.pdf"), archive: &input.Archive{Manifest: map[string]any{"main": "book/paper.tex"}}}
	for _, body := range []string{"first", "second"} {
		putFile(t, root, "probe/input/files/shared/notation.tex", `\def\Name{`+body+`}`)
		c.bibliography = nil // a subsequent conversion
		inputs := c.bibliographyInputs().(ojson.Object)
		macros, _ := inputs.Get("macros").(ojson.Object)
		if macros.Get("Name") != body {
			t.Fatalf("source macro %q absent from bibliography inputs: %v", body, inputs)
		}
	}
}
