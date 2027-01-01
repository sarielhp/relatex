package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

func TestDeliveriesNameEachRequestedFormat(t *testing.T) {
	c := &conversion{pdf: "/x/paper.pdf", options: Options{Formats: []string{"typst-source", "html", "epub", "pdf-ua", "typst"}},
		exports: ojson.Object{{"typst-source", 1}, {"html", 1}, {"epub", 1}, {"pdf-ua", 1}}}
	names := []string{}
	for _, item := range c.deliveries("/p") {
		names = append(names, item.name)
	}
	if want := []string{"typst", "html", "paper.epub", "paper-tagged.pdf"}; !slices.Equal(names, want) {
		t.Errorf("deliveries %v, want %v (a format that was not written is left out)", names, want)
	}
}

// The browser check's dom.json stays in the product but is not delivered to the author's html/.
func TestCopyDeliverableLeavesDomJSONInTheProduct(t *testing.T) {
	source := t.TempDir()
	putFile(t, source, "index.html", "<p>x</p>")
	putFile(t, source, "dom.json", "{}")
	putFile(t, source, "stage.json", "{}")
	putFile(t, source, "figs/plot.svg", "<svg/>")
	putFile(t, source, "figs/dom.json", "{}")
	destination := filepath.Join(t.TempDir(), "html")
	copyDeliverable(source, destination, true)
	if !stageRecord("dom.json") {
		t.Error("dom.json is not a product-only record")
	}
	for _, kept := range []string{"index.html", "figs/plot.svg", "figs/dom.json"} {
		if !present(destination, kept) {
			t.Errorf("delivered html/ lacks %q", kept)
		}
	}
	for _, left := range []string{"dom.json", "stage.json"} {
		if present(destination, left) {
			t.Errorf("delivered html/ holds the product-only %q", left)
		}
	}
}

// The records before 0.3.115 had names alone, those of the earliest layouts lay in the output root: a name counts
// only where the content is that of the last product, or of the root's own manifest.
func TestAnOlderRecordCountsOnlyWhereTheContentIsRelatexs(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "html", "markdown")
	putFile(t, c.product, "manifest.json", manifestOf(t, c.product, "html/index.html", "html/figs/a.svg", "markdown/document.md"))
	c.deliver()
	older := filepath.Join(c.outputRecords(), ownedRecord)
	putFile(t, c.outputRecords(), ownedRecord, `{"root": "`+paper+`", "entries": ["html", "markdown", "typst", ".."]}`)
	putFile(t, paper, "markdown/document.md", "the author's")
	putFile(t, paper, "typst/main.typ", "the author's")
	c.adoptOlderRecords()
	if owned := c.owned(); !slices.Equal(owned, []string{"html"}) {
		data, _ := os.ReadFile(older)
		t.Errorf("owned %v, want html alone; the record: %s", owned, data)
	}
	// It says that this comes once, after the update; a record with digests never does.
	const once = "removing it is enough"
	if message := failsWith(c.checkOutputEarly); !strings.Contains(message, "markdown/document.md") || !strings.Contains(message, once) {
		t.Errorf("the refusal says %q", message)
	}
	if err := os.RemoveAll(filepath.Join(paper, "markdown")); err != nil {
		t.Fatal(err)
	}
	c.deliver()
	putFile(t, paper, "markdown/document.md", "the author's")
	if message := failsWith(c.checkOutputEarly); message == "" || strings.Contains(message, once) {
		t.Errorf("the refusal of a new record says %q", message)
	}
}

func TestAnOutputRootOfAnEarlierLayoutIsKnownByItsManifest(t *testing.T) {
	earlier := filepath.Join(t.TempDir(), "output")
	c := rootRun(t, t.TempDir(), earlier, "html")
	putFile(t, earlier, "index.html", "old")
	putFile(t, earlier, "changed.html", "old")
	putFile(t, earlier, "manifest.json", manifestOf(t, earlier, "index.html", "changed.html"))
	putFile(t, earlier, "changed.html", "edited")
	putFile(t, earlier, "_work/x", "x")
	c.adoptOlderRecords()
	if owned := c.owned(); !slices.Equal(owned, []string{"index.html", "manifest.json"}) {
		t.Errorf("an earlier layout owns %v", owned)
	}
}

// manifestOf is the manifest.json of a publication of these files.
func manifestOf(t *testing.T, directory string, names ...string) string {
	t.Helper()
	rows := []string{`"provenance.json": "` + strings.Repeat("a1", 32) + `"`}
	for _, name := range names {
		rows = append(rows, `"`+name+`": "`+digestOf(filepath.Join(directory, name))+`"`)
	}
	return "{" + strings.Join(rows, ", ") + "}"
}
