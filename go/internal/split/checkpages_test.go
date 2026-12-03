package split

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// TestCheckPagesAreThePageInParts: the frame is the page with an empty main; each unit's page holds
// its part of main up to the document element (a continued copy marked, headings at the page's levels,
// links read as the page's, no navigation or previews); the notes come last. Joined in order, the parts
// are the page's main, and outside main every check page is the page itself, its title included.
func TestCheckPagesAreThePageInParts(t *testing.T) {
	files, _ := Write(bookDocument(bookCounters), bookPage)
	pages, err := CheckPages(bookPage, files)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, page := range pages {
		names = append(names, page.Name)
	}
	want := "relatex-check-frame.html relatex-check-front.html relatex-check-preface.html relatex-check-part-1.html " +
		"relatex-check-chapter-01.html relatex-check-chapter-02.html relatex-check-bibliography.html relatex-check-notes.html"
	if strings.Join(names, " ") != want {
		t.Fatalf("check pages: %v", names)
	}
	whole, err := readPage(bookPage)
	if err != nil {
		t.Fatal(err)
	}
	var joined *pagetree.Node
	for index, page := range pages {
		p, err := readPage(page.HTML)
		if err != nil {
			t.Fatal(err)
		}
		if withMain(p, nil) != withMain(whole, nil) {
			t.Errorf("%s: outside main it differs from the page", page.Name)
		}
		for _, absent := range []string{NavigationAttribute, PreviewsAttribute, LevelsAttribute, ".html#"} {
			if strings.Contains(page.HTML, absent) {
				t.Errorf("%s holds %s", page.Name, absent)
			}
		}
		switch {
		case index == 0:
			if len(p.main.Children) != 0 {
				t.Errorf("the frame's main holds %s", pagetree.HTML(p.main))
			}
		case joined == nil:
			joined = p.main
		default:
			if err := merge(joined, p.main); err != nil {
				t.Fatalf("%s: %v", page.Name, err)
			}
		}
	}
	if pagetree.HTML(joined) != pagetree.HTML(whole.main) {
		t.Errorf("the parts joined differ from the page's main:\n%s\n%s", pagetree.HTML(joined), pagetree.HTML(whole.main))
	}
	chapter2 := pages[5].HTML
	for _, expected := range []string{`data-split-continued="d"`, `data-split-continued="s1"`, `<h2 id="h3b">Packing</h2>`,
		`href="#h2b"`, `<title>A Book</title>`} {
		if !strings.Contains(chapter2, expected) {
			t.Errorf("chapter 2's check page lacks %s", expected)
		}
	}
	if !strings.Contains(pages[7].HTML, `<main id="main"><aside id="n1"`) {
		t.Errorf("the notes page: %s", pages[7].HTML)
	}
}

// TestCheckRefusesAnUnfaithfulPreview: a preview that shows other text than its target in the page,
// or names an id the page lacks, makes the split unfaithful; so does a unit's main with other
// attributes than the page's.
func TestCheckRefusesAnUnfaithfulPreview(t *testing.T) {
	for name, change := range map[string][2]string{
		"preview text":    {`<h2>Grids</h2><p>See`, `<h2>Grids!</h2><p>See`},
		"preview target":  {`data-preview-for="h2b"`, `data-preview-for="nowhere"`},
		"main attributes": {`<main id="main">`, `<main id="main" class="x">`},
	} {
		files, _ := Write(bookDocument(bookCounters), bookPage)
		if !strings.Contains(files[5].HTML, change[0]) {
			t.Fatalf("%s: the fixture lacks %s", name, change[0])
		}
		files[5].HTML = strings.Replace(files[5].HTML, change[0], change[1], 1)
		if err := Check(bookPage, files); err == nil {
			t.Errorf("%s: the changed split passed", name)
		}
		if _, err := CheckPages(bookPage, files); err == nil {
			t.Errorf("%s: check pages were made of an unfaithful split", name)
		}
	}
}
