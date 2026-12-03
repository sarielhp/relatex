package split

import (
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// chapter is a section whose first heading prints text.
func chapter(t *testing.T, text string) *piece {
	t.Helper()
	heading := &pagetree.Node{Name: "h2", Attrs: []pagetree.Attribute{{Name: "id", Value: "h"}}}
	if text != "" {
		heading.Children = []*pagetree.Node{{Text: text}}
	}
	section := &pagetree.Node{Name: "section", Children: []*pagetree.Node{heading}}
	return &piece{kind: "chapter", content: []*pagetree.Node{section}}
}

// TestChapterNamesEdges: duplicate, empty, unicode, numbered and lettered headings get distinct,
// stable names, and an index title never shadows the contents page.
func TestChapterNamesEdges(t *testing.T) {
	namer := newNamer(nil)
	for _, row := range []struct {
		text, name, title string
	}{
		{"Shared", "shared.html", "Shared"},
		{"Shared", "shared-2.html", "Shared"},
		{"", "untitled.html", "Untitled"},
		{"∑", "section.html", "∑"},
		{"Chapter 1", "chapter-01.html", "Chapter 1"},
		{"Appendix A", "appendix-a.html", "Appendix A"},
		{"Index", "book-index.html", "Index"},
	} {
		name, title := namer.name(chapter(t, row.text))
		if name != row.name || title != row.title {
			t.Errorf("%q = %q, %q, want %q, %q", row.text, name, title, row.name, row.title)
		}
	}
	if got := slug(""); got != "section" {
		t.Errorf("slug of nothing = %q", got)
	}
}

// TestNamesAndSplitConcurrently: naming state is per namer and the split is built from its own
// tree, so concurrent chapters and books do not share a name or a file.
func TestNamesAndSplitConcurrently(t *testing.T) {
	pieces := []*piece{chapter(t, "Shared"), chapter(t, "Shared"), chapter(t, ""), chapter(t, "Chapter 1")}
	want := []string{"shared.html", "shared-2.html", "untitled.html", "chapter-01.html"}

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 20 {
				namer := newNamer(nil)
				for index, piece := range pieces {
					if name, _ := namer.name(piece); name != want[index] {
						errs <- errSplit("chapter name changed")
						return
					}
				}
				if name := namer.unique("index"); name != "index-2.html" {
					errs <- errSplit("unique changed")
					return
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	names := "index.html front.html preface.html part-1.html chapter-01.html chapter-02.html bibliography.html"
	errs = make(chan error, 4)
	for range 4 {
		wait.Go(func() {
			for range 3 {
				files, reason := Write(bookDocument(bookCounters), bookPage)
				got := make([]string, len(files))
				for index, file := range files {
					got[index] = file.Name
				}
				if reason != "" || strings.Join(got, " ") != names {
					errs <- errSplit("book split changed: " + reason)
					return
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

type errSplit string

func (e errSplit) Error() string { return string(e) }
