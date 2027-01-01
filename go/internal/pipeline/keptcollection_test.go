package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/collectbundle"
)

func TestUnreadNames(t *testing.T) {
	for name, unread := range map[string]bool{
		".git/index": true, "figs/.DS_Store": true, "main.tex~": true, "#main.tex#": true, "other.log": true, "main.synctex(busy)": true,
		"relatex/config.jsonc": true, "sub/relatex/lint.toml": true, "alt-review.html": true, "relatex/alt-review-earlier-1.toml": true, "out/alt-rank.html": true,
		"main.synctex.gz(busy)": true, "main.tex.orig": true, "main.glg": true, "auto/main.el": true, "main.el": false,
		".git/gitHeadInfo.gin": false, "relatex/hints.json": false, "refs.bib": false, "main.bbl": false, "fig.eps": false, "notes.txt": false,
	} {
		if unreadName(name) != unread {
			t.Errorf("unreadName(%q) = %v", name, !unread)
		}
	}
}

func TestAsideNames(t *testing.T) {
	aside := asideNames("sub/main.tex")
	for name, want := range map[string]bool{
		"sub/main.pdf": true, "sub/main.aux": true,
		"main.pdf": false, "sub/other.aux": false, "sub/main.bbl": false, "sub/figure.pdf": false,
	} {
		if aside(name) != want {
			t.Errorf("aside(%q) = %v", name, !want)
		}
	}
}

// The PDF and the auxiliary files of another document in the folder change with every build of it. Their coming and
// going counts: TeX looks for a figure and for the labels of another document by name.
func TestAnotherDocumentsProducts(t *testing.T) {
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	directory := t.TempDir()
	files := map[string]string{"main.tex": "main", "slides.tex": "slides", "slides.pdf": "one", "plot.pdf": "one"}
	write := func() *PaperState {
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		state, err := ReadPaperState(Options{Input: directory})
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	kept := &collectbundle.Kept{Sources: write().sources}
	for index, stamp := range kept.Sources {
		sum := sha256.Sum256([]byte(files[stamp.Path]))
		kept.Sources[index].SHA256 = hex.EncodeToString(sum[:])
	}
	files["slides.pdf"] = "two!"
	if reason := write().sourcesChanged(kept, "main.tex"); reason != "" {
		t.Fatalf("another document's PDF: %s", reason)
	}
	files["slides.aux"] = "labels"
	if reason := write().sourcesChanged(kept, "main.tex"); reason != "source file added: slides.aux" {
		t.Fatalf("a new .aux: %q", reason)
	}
	delete(files, "slides.aux")
	removeFile(filepath.Join(directory, "slides.aux"))
	files["plot.pdf"] = "two!"
	if reason := write().sourcesChanged(kept, "main.tex"); reason != "source file changed: plot.pdf" {
		t.Fatalf("a figure: %q", reason)
	}
}

func TestTheBibliographyOfAnotherDocument(t *testing.T) {
	state := &PaperState{sources: []collectbundle.FileStamp{{Path: "slides.TEX"}, {Path: "main.tex"}}}
	for name, elsewhere := range map[string]bool{"slides.bbl": true, "slides.xdv": true, "main.bbl": false, "refs.bbl": false} {
		if state.builtElsewhere(name, "main.tex") != elsewhere {
			t.Errorf("builtElsewhere(%q) = %v", name, !elsewhere)
		}
	}
}

// LaTeX writes the file of a filecontents environment, with the day in it. The author's own of that name is another.
func TestAFileInThePlaceOfOneThatLaTeXWrote(t *testing.T) {
	made, paper := t.TempDir(), t.TempDir()
	putFile(t, made, "refs.bib", "%% LaTeX2e file `refs.bib'\n%% generated on 2026/12/24.\n@book{k}\n")
	written := []collectbundle.FileStamp{{Path: "refs.bib", SHA256: bodyDigest(filepath.Join(made, "refs.bib"))}, {Path: "chapters/one.aux"}}
	putFile(t, paper, "chapters/one.aux", "anything")
	putFile(t, paper, "refs.bib", "%% LaTeX2e file `refs.bib'\n%% generated on 2026/12/25.\n@book{k}\n")
	for _, name := range []string{"refs.bib", "chapters/one.aux"} {
		if !writtenAgain(paper, name, written) {
			t.Errorf("%s is not LaTeX's own", name)
		}
	}
	putFile(t, paper, "refs.bib", "@book{k, title={Mine}}\n")
	if writtenAgain(paper, "refs.bib", written) || writtenAgain(paper, "new.bib", written) {
		t.Error("the author's file is taken for LaTeX's")
	}
}
