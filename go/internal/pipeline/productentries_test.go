package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/command"
)

// listOf is a manifest.json as a publication writes it: the named files and relatex's own record.
func listOf(names ...string) string {
	rows := make([]string, 0, len(names)+1)
	for _, name := range append(names, "provenance.json") {
		rows = append(rows, `"`+name+`": "`+strings.Repeat("a1", 32)+`"`)
	}
	return "{" + strings.Join(rows, ", ") + "}"
}

// A manifest.json is a common name. None of these says that relatex wrote the directory.
func TestAManifestOfAnotherProgramMakesNothingRelatexs(t *testing.T) {
	for name, manifest := range map[string]string{
		"empty":                            "{}",
		"not JSON":                         "old",
		"a list":                           `["notes.txt"]`,
		"a web app's":                      `{"name": "demo", "icons": []}`,
		"digests without relatex's record": `{"notes.txt": "` + strings.Repeat("a1", 32) + `"}`,
		"relatex's name with other values": `{"provenance.json": {"by": "hand"}, "notes.txt": "x"}`,
	} {
		directory := t.TempDir()
		putFile(t, directory, "manifest.json", manifest)
		putFile(t, directory, "main.tex", "the paper")
		putFile(t, directory, "notes.txt", "mine")
		if owned := productEntries(directory); len(owned) != 0 {
			t.Errorf("%s: %v count as relatex's", name, owned)
		}
		c := rootRun(t, t.TempDir(), directory, "html")
		c.adoptOlderRecords()
		if owned := c.owned(); len(owned) != 0 {
			t.Errorf("%s: an output directory hands over %v", name, owned)
		}
		if !refuses(t, directory) {
			t.Errorf("%s: accepted as a product directory", name)
		}
		setAsideProducts(directory, "boom")
		if !present(directory, "main.tex") || !present(directory, "notes.txt") || !present(directory, "manifest.json") {
			t.Errorf("%s: a failed run moved the author's files", name)
		}
	}
}

// Beside relatex's own manifest, a file it does not list is still the author's.
func TestAPublicationLeavesWhatItsManifestDoesNotList(t *testing.T) {
	parent := t.TempDir()
	output := filepath.Join(parent, "output")
	putFile(t, output, "manifest.json", listOf("index.html", "figs/a.svg"))
	putFile(t, output, "index.html", "old")
	putFile(t, output, "pdf-ua2/paper.pdf", "tagged later")
	putFile(t, output, "pdf-ua2/export.json", `{"tagging": {"pdf": "/x/pdf-ua2/paper.pdf"}}`)
	putFile(t, output, "figs/a.svg", "old")
	putFile(t, output, "notes.txt", "mine")
	if got, want := productEntries(output), []string{"figs", "index.html", "manifest.json", "pdf-ua2"}; !slices.Equal(got, want) {
		t.Errorf("relatex's entries %v, want %v", got, want)
	}
	staged := filepath.Join(parent, "staged")
	putFile(t, staged, "manifest.json", listOf("index.html"))
	putFile(t, staged, "index.html", "new")
	publishInto(staged, output)
	if got, want := listing(t, output), []string{"index.html", "manifest.json", "notes.txt"}; !slices.Equal(got, want) {
		t.Errorf("the directory holds %v, want %v", got, want)
	}

	again := filepath.Join(parent, "again")
	putFile(t, again, "manifest.json", listOf("notes.txt"))
	putFile(t, again, "notes.txt", "relatex's")
	refused := func() (refused bool) {
		defer func() { refused = recover() != nil }()
		publishInto(again, output)
		return false
	}()
	if data, _ := os.ReadFile(filepath.Join(output, "notes.txt")); !refused || string(data) != "mine" {
		t.Errorf("refused %v, the author's file now reads %q", refused, data)
	}
	if !present(output, "index.html") {
		t.Error("a refused publication removed the earlier one")
	}
}

// A directory that the author put in the place of a published file is the author's, with what is in it.
func TestADirectoryInThePlaceOfAPublishedFileStays(t *testing.T) {
	parent := t.TempDir()
	output, staged := filepath.Join(parent, "output"), filepath.Join(parent, "staged")
	putFile(t, output, "manifest.json", listOf("index.html"))
	putFile(t, output, "index.html/notes.txt", "mine")
	putFile(t, staged, "manifest.json", listOf("index.html"))
	putFile(t, staged, "index.html", "new")
	func() {
		defer func() { _ = recover() }()
		publishInto(staged, output)
	}()
	if data, _ := os.ReadFile(filepath.Join(output, "index.html", "notes.txt")); string(data) != "mine" {
		t.Errorf("the author's file now reads %q", data)
	}
}

// Papers of one directory share the product: what one of them published is delivered before another one replaces it.
func TestAPublicationWaitsForTheDeliveryOfAnother(t *testing.T) {
	parent := t.TempDir()
	c := &conversion{product: filepath.Join(parent, "product"), options: Options{Records: filepath.Join(parent, "outputs")}}
	staged := filepath.Join(parent, "staged")
	putFile(t, staged, "index.html", "new")
	release := lockRecords(filepath.Join(c.options.Records, "_product"))
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.publishAndDeliver(staged)
	}()
	time.Sleep(50 * time.Millisecond)
	if present(parent, "product") {
		t.Error("published between the publication and the delivery of another conversion")
	}
	release()
	<-done
	if !present(c.product, "index.html") {
		t.Error("not published")
	}
}

// A paper that fails sets the shared product aside only when no other paper is delivered from it.
func TestAFailureWaitsForTheDeliveryOfAnother(t *testing.T) {
	parent := t.TempDir()
	c := &conversion{product: filepath.Join(parent, "product"), options: Options{Work: filepath.Join(parent, "work")}}
	putFile(t, c.product, "manifest.json", listOf("index.html"))
	putFile(t, c.product, "index.html", "of the other paper")
	release := c.lockProduct()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.withdrawProduct("no such file")
	}()
	time.Sleep(50 * time.Millisecond)
	if !present(c.product, "index.html") {
		t.Error("withdrawn during the delivery of another conversion")
	}
	release()
	<-done
	if present(c.product, "index.html") || !present(c.product, "_stale/index.html") {
		t.Error("not set aside")
	}
	putFile(t, parent, "file", "no directory")
	c.options.Records = filepath.Join(parent, "file")
	c.withdrawProduct("the LaTeX error") // no place for the lock: no panic, or the author would not see the error
}

// An export reads the kept collection; the paper is still the author's directory.
func TestAnExportFromAKeptCollectionKnowsThePaperDirectory(t *testing.T) {
	paper, collection := t.TempDir(), t.TempDir()
	putFile(t, paper, "main.tex", "the paper")
	putFile(t, paper, "manifest.json", listOf("main.tex"))
	putFile(t, paper, "_stale/mine.txt", "mine")
	putFile(t, paper, "paper.zip", "archive")
	c := rootRun(t, collection, paper, "markdown")
	for _, origin := range []string{paper, filepath.Join(paper, "paper.zip")} {
		c.options.Origin = origin
		if !c.holdsInput() {
			t.Errorf("%s: the paper's directory is taken for a separate output directory", origin)
		}
	}
	if owned := c.owned(); len(owned) != 0 {
		t.Errorf("relatex would replace %v of the paper", owned)
	}
	c.deliver()
	if got, want := listing(t, paper), []string{"_stale", "main.tex", "manifest.json", "markdown", "paper.zip"}; !slices.Equal(got, want) {
		t.Errorf("the paper directory holds %v, want %v", got, want)
	}
}

// A failed run sets its own products aside and leaves the author's file; the next run must still be accepted.
func TestARunAfterAFailedOneIsAcceptedBesideAForeignFile(t *testing.T) {
	parent := t.TempDir()
	output := filepath.Join(parent, "output")
	putFile(t, output, "manifest.json", listOf("index.html"))
	putFile(t, output, "index.html", "old")
	putFile(t, output, "pdf-ua2/paper.pdf", "tagged later")
	putFile(t, output, "pdf-ua2/export.json", `{"tagging": {"pdf": "/x/pdf-ua2/paper.pdf"}}`)
	putFile(t, output, "notes.txt", "mine")
	setAsideProducts(output, "boom")
	if got, want := listing(t, output), []string{failureNote, staleDirectory, "notes.txt"}; !slices.Equal(got, want) {
		t.Errorf("after the failure the directory holds %v, want %v", got, want)
	}
	if refuses(t, output) {
		t.Error("the run after a failed one is refused")
	}
}

// A publication cut off at any step leaves a manifest, so the next run knows the directory.
func TestAPublicationReplacesItsManifestBeforeItsFiles(t *testing.T) {
	parent := t.TempDir()
	output, staged := filepath.Join(parent, "output"), filepath.Join(parent, "staged")
	putFile(t, output, "manifest.json", listOf("index.html"))
	putFile(t, output, "index.html", "old")
	putFile(t, staged, "manifest.json", listOf("index.html", "blocked"))
	putFile(t, staged, "index.html", "new")
	putFile(t, staged, "blocked/x", "new")
	blocked := filepath.Join(staged, "blocked") // a write-protected directory cannot move: the publication stops there
	if err := os.Chmod(blocked, 0o500); err != nil {
		t.Fatal(err)
	}
	cut := func() (cut bool) {
		defer func() { cut = recover() != nil }()
		publishInto(staged, output)
		return false
	}()
	if err := os.Chmod(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	if !cut || present(output, "index.html") {
		t.Skip("the publication was not cut off (run as root?)")
	}
	if refuses(t, output) {
		t.Error("the run after an interrupted publication is refused")
	}
	publishInto(staged, output)
	if got, want := listing(t, output), []string{"blocked", "index.html", "manifest.json"}; !slices.Equal(got, want) {
		t.Errorf("the directory holds %v, want %v", got, want)
	}
}

func TestAPaperNamedLikeARelatexDirectoryPublishesTwice(t *testing.T) {
	parent := t.TempDir()
	output := filepath.Join(parent, "output")
	for _, words := range []string{"first", "second"} {
		staged := filepath.Join(parent, words)
		putFile(t, staged, "manifest.json", listOf("run-1.pdf", "_main.epub"))
		putFile(t, staged, "run-1.pdf", words)
		putFile(t, staged, "_main.epub", words)
		checkOutput(output)
		publishInto(staged, output)
	}
	if data, _ := os.ReadFile(filepath.Join(output, "run-1.pdf")); string(data) != "second" {
		t.Errorf("run-1.pdf = %q", data)
	}
}

// A _stale/ or a note in a directory the user names is relatex's only when it looks like it.
func TestAForeignStaleDirectoryAndNoteStay(t *testing.T) {
	parent := t.TempDir()
	output := filepath.Join(parent, "output")
	putFile(t, output, "manifest.json", listOf("index.html"))
	putFile(t, output, "index.html", "old")
	putFile(t, output, "_stale/mine.txt", "mine")
	putFile(t, output, failureNote, "my own note")
	setAsideProducts(output, "boom")
	if !present(output, "_stale/mine.txt") {
		t.Fatal("a failed run removed the author's _stale/")
	}
	putFile(t, output, failureNote, "my own note")
	staged := filepath.Join(parent, "staged")
	putFile(t, staged, "manifest.json", listOf("index.html"))
	publishInto(staged, output)
	if !present(output, "_stale/mine.txt") || !present(output, failureNote) {
		t.Errorf("the publication left %v", listing(t, output))
	}
}

// The export stage leaves service directories beside its products: with a browser of this computer, its profile in _scratch. None of them is
// published, or the next conversion finds an entry in the product it does not know and stops.
func TestServiceDirectoriesOfTheExportAreNotPublished(t *testing.T) {
	workspace := t.TempDir()
	previous := command.SetWorkspace(workspace)
	defer command.SetWorkspace(previous)
	if err := os.RemoveAll(command.Scratch("profile-")); err != nil {
		t.Fatal(err)
	}
	_ = command.Environment(nil)
	entries, err := os.ReadDir(workspace)
	if err != nil || len(entries) == 0 {
		t.Fatalf("entries %v, %v", entries, err)
	}
	for _, entry := range entries {
		if publishable(entry.Name()) {
			t.Errorf("%s would be published", entry.Name())
		}
	}
	for name, want := range map[string]bool{"html": true, "index.html": true, "stage.json": false, ".lock": false} {
		if publishable(name) != want {
			t.Errorf("publishable(%s) = %v", name, !want)
		}
	}
}
