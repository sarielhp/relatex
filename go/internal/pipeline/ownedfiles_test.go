package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// An entry is relatex's only while what stands there is what relatex put there.
func TestADeliveryNeverReplacesOrRemovesWhatTheAuthorPutThere(t *testing.T) {
	for name, author := range map[string]func(paper string){
		"a directory of their own": func(paper string) {
			_ = os.RemoveAll(filepath.Join(paper, "html"))
			putFile(t, paper, "html/mine.html", "mine")
		},
		"a file added to relatex's": func(paper string) { putFile(t, paper, "html/mine.html", "mine") },
		"a file of relatex's edited": func(paper string) {
			putFile(t, paper, "html/index.html", "mine")
			putFile(t, paper, "html/mine.html", "mine")
		},
	} {
		paper := t.TempDir()
		c := rootRun(t, paper, paper, "html", "epub")
		c.deliver()
		author(paper)
		before := listing(t, filepath.Join(paper, "html"))
		message := failsWith(c.checkOutputEarly)
		if !strings.Contains(message, "html") || !strings.Contains(message, "-o DIR") {
			t.Errorf("%s: the early check says %q", name, message)
		}
		if failsWith(func() { c.deliver() }) == "" || !slices.Equal(before, listing(t, filepath.Join(paper, "html"))) || !present(paper, "paper.epub") {
			t.Errorf("%s: a second delivery replaced it", name)
		}
		// Another format leaves it, and takes away only what is all relatex's.
		c.options.Formats = []string{"markdown"}
		c.deliver()
		if data, _ := os.ReadFile(filepath.Join(paper, "html/mine.html")); string(data) != "mine" || present(paper, "paper.epub") {
			t.Errorf("%s: another format left %v", name, listing(t, paper))
		}
		if excluded := c.outputExclusions(); slices.Contains(excluded, filepath.Join(paper, "html")) {
			t.Errorf("%s: the author's html/ is left out of the paper: %v", name, excluded)
		}
		// So does a failure.
		c.setAsideOwned("boom")
		if !present(paper, "html/mine.html") || present(paper, "markdown") {
			t.Errorf("%s: a failure left %v", name, listing(t, paper))
		}
	}
}

func TestWhatAFailureSetAsideLeavesTheRecord(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "markdown")
	c.deliver()
	c.setAsideOwned("boom")
	if files := c.ownedState().Files; len(files) != 0 {
		t.Errorf("still on the record: %v", files)
	}
	putFile(t, c.outputRecords(), "_stale/markdown/mine.md", "mine") // a file of the author's among them
	c.deliver()
	kept, _ := filepath.Glob(filepath.Join(c.outputRecords(), "kept-*", "markdown", "mine.md"))
	if len(kept) != 1 || present(c.outputRecords(), staleDirectory) {
		t.Errorf("the author's file in _stale was not kept: %v", listing(t, c.outputRecords()))
	}
}

// A run cut off while it replaces its entries knows both versions as its own.
func TestADeliveryCutOffHalfWayStaysRelatexs(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "html", "markdown")
	c.deliver()
	before := c.ownedState().Files
	putFile(t, c.product, "html/index.html", "second")
	c.deliver()
	c.writeOwnedState(before.with(c.ownedState().Files), nil)
	putFile(t, paper, "markdown/document.md", "first")
	if owned := c.owned(); !slices.Equal(owned, []string{"html", "markdown"}) {
		t.Errorf("owned %v", owned)
	}
	c.deliver()
}

// vimSwap is the first block of a swap file of vim 9.1, with its mark of unsaved words.
func vimSwap(unsaved string) string {
	return "b0VIM 9.1" + strings.Repeat("\x00", 998) + unsaved + strings.Repeat("\x00", 3088)
}

func TestWhatOtherProgramsMakeFromRelatexsFilesIsNoAuthorsFile(t *testing.T) {
	product, paper := t.TempDir(), t.TempDir()
	putFile(t, product, "typst-source/main.typ", "= Title")
	c := &conversion{input: paper, output: paper, product: product, pdf: "/x/paper.pdf",
		options: Options{Formats: []string{"typst-source"}, Records: filepath.Join(t.TempDir(), "outputs")}}
	c.deliver()
	putFile(t, paper, "typst/main.pdf", "%PDF-1.7\n/Creator (Typst 0.15.1)")
	putFile(t, paper, "typst/.main.typ.swp", vimSwap("\x00"))
	c.deliver()
	if got := listing(t, filepath.Join(paper, "typst")); !slices.Equal(got, []string{"main.typ"}) {
		t.Errorf("typst/ holds %v", got)
	}
	for name, content := range map[string]string{"main.pdf": "%PDF-1.7 my scan", "other.pdf": "%PDF-1.7\n/Creator (Typst 0.15.1)", "notes.txt": "mine",
		".main.typ.swp": vimSwap("\x55")} {
		putFile(t, paper, "typst/"+name, content)
		if failsWith(func() { c.deliver() }) == "" {
			t.Errorf("typst/%s was replaced", name)
		}
		_ = os.Remove(filepath.Join(paper, "typst", name))
	}
}

// The same inside a full product (--product DIR): a file the manifest does not list stays.
func TestAFileAddedInsideAProductDirectoryStopsTheNextPublication(t *testing.T) {
	product := t.TempDir()
	putFile(t, product, "manifest.json", listOf("html/index.html", "index.html"))
	putFile(t, product, "index.html", "old")
	putFile(t, product, "html/index.html", "old")
	putFile(t, product, "html/mine.html", "mine")
	if owned := productEntries(product); slices.Contains(owned, "html") {
		t.Errorf("owned %v", owned)
	}
	if message := failsWith(func() { refuseAddedFiles(product) }); !strings.Contains(message, "html/mine.html") {
		t.Errorf("the check says %q", message)
	}
	setAsideProducts(product, "boom")
	if !present(product, "html/mine.html") {
		t.Error("a failed run moved the author's file")
	}
}

func TestAForeignFileInThePlaceOfStaleOrTheNoteStays(t *testing.T) {
	product := t.TempDir()
	putFile(t, product, "manifest.json", listOf("index.html"))
	putFile(t, product, "index.html", "old")
	putFile(t, product, staleDirectory, "my file")
	putFile(t, product, failureNote, "my note")
	setAsideProducts(product, "boom")
	for name, content := range map[string]string{staleDirectory: "my file", failureNote: "my note"} {
		if data, _ := os.ReadFile(filepath.Join(product, name)); string(data) != content {
			t.Errorf("%s now reads %q", name, data)
		}
	}
}

// What cannot be read or moved away stays where it is; nothing takes its place.
func TestAStaleDirectoryThatCannotBeMovedLosesNothing(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "markdown")
	c.deliver()
	records := c.outputRecords()
	stale := filepath.Join(records, staleDirectory)
	putFile(t, stale, "html/mine.html", "mine")
	clearWith := func(locked string, mode os.FileMode) bool {
		if err := os.Chmod(locked, mode); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(locked, 0o755) }()
		return c.clearStale(nil)
	}
	if clearWith(records, 0o500) && os.Geteuid() != 0 || !present(stale, "html/mine.html") {
		t.Error("a _stale that could not be moved was cleared")
	}
	cleared := clearWith(stale, 0)
	kept, _ := filepath.Glob(filepath.Join(records, "kept-*"))
	if !cleared || len(kept) != 1 || os.Chmod(kept[0], 0o755) != nil || !present(kept[0], "html/mine.html") {
		t.Errorf("a _stale that cannot be read: cleared %v, kept %v", cleared, kept)
	}
}

// The older record names html/; the author's own has copies of relatex's files in other places, and an empty file.
func TestAnOlderRecordIsConfirmedOnlyByTheFileAtItsPlace(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "html")
	putFile(t, c.product, "html/empty.css", "")
	putFile(t, c.product, "manifest.json", manifestOf(t, c.product, "html/index.html", "html/figs/a.svg", "html/empty.css"))
	putFile(t, paper, "html/a.svg", "figure")
	putFile(t, paper, "html/empty.css", "")
	putFile(t, c.outputRecords(), ownedRecord, `{"root": "`+paper+`", "entries": ["html"]}`)
	if message := failsWith(c.checkOutputEarly); !strings.Contains(message, "html/a.svg") {
		t.Errorf("the check says %q", message)
	}
	if files := c.ownedState().Files["html"]; len(files) != 0 {
		t.Errorf("taken for relatex's: %v", files)
	}
}

// The product of the last conversion proves the older records of all output directories of the paper: the next
// conversion may go to another one, and replaces that product.
func TestTheRecordsOfOtherOutputDirectoriesAreAdoptedToo(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "html")
	putFile(t, c.product, "manifest.json", manifestOf(t, c.product, "html/index.html", "html/figs/a.svg"))
	c.deliver()
	putFile(t, c.outputRecords(), ownedRecord, `{"root": "`+paper+`", "entries": ["html"]}`)
	other := *c
	other.output = filepath.Join(t.TempDir(), "elsewhere")
	other.checkOutputEarly()
	putFile(t, c.product, "manifest.json", manifestOf(t, c.product))
	if message := failsWith(c.checkOutputEarly); message != "" {
		t.Errorf("relatex's own html/ is refused: %s", message)
	}
}

func TestADirectoryWithoutAnyFileOfRelatexsIsNotRelatexs(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "html", "epub")
	c.deliver()
	for name, format := range map[string]string{"html": "html", "paper.epub": "epub"} {
		if err := os.RemoveAll(filepath.Join(paper, name)); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(paper, name, "drafts"), 0o755); err != nil {
			t.Fatal(err)
		}
		c.options.Formats = []string{format}
		if message := failsWith(func() { c.deliver() }); !strings.Contains(message, name) || !present(paper, name+"/drafts") {
			t.Errorf("%s: %q, and the directory holds %v", name, message, listing(t, paper))
		}
	}
}

// Another paper in the directory has its own EPUB; an unknown main file accuses none.
func TestOnlyTheEPUBOfThisPaperIsChecked(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "epub")
	c.deliver()
	putFile(t, paper, "paper.epub", "the author's")
	for main, refused := range map[string]bool{"paper.tex": true, "other.tex": false, "": false} {
		next := *c
		next.pdf, next.options.Main = "", main
		if message := failsWith(next.checkOutputEarly); (message != "") != refused {
			t.Errorf("main file %q: the check says %q", main, message)
		}
		next.options.OutputChecked = AllChecked
		if message := failsWith(next.checkOutputEarly); message != "" {
			t.Errorf("main file %q: checked twice", main)
		}
	}
	putFile(t, paper, "Paper.TEX", "")
	putFile(t, paper, "prefix.tex", "")
	if main := onlyMain(paper, nil); main != "Paper.TEX" {
		t.Errorf("the main file is %q", main)
	}
	if main := onlyMain(paper, []string{"paper.tex"}); main != "prefix.tex" {
		t.Errorf("with paper.tex ignored the main file is %q", main)
	}
}

// Where the file system takes both spellings for one file the record may have the other. A second link stands for it here.
func TestTheRecordKnowsAnotherSpellingOfTheSameFile(t *testing.T) {
	directory := t.TempDir()
	putFile(t, directory, "paper.epub", "package")
	record := ownership{"paper.epub": {"": {"x"}}}
	if name := record.recordedName(directory, "Paper.epub"); name != "Paper.epub" {
		t.Errorf("a file that is not there is taken for %s", name)
	}
	if err := os.Link(filepath.Join(directory, "paper.epub"), filepath.Join(directory, "Paper.epub")); err != nil {
		t.Skip(err) // the file system takes them for one already, or has no links
	}
	if name := record.recordedName(directory, "Paper.epub"); name != "paper.epub" {
		t.Errorf("the record has %s", name)
	}
	putFile(t, directory, "PAPER.epub", "another file")
	if name := record.recordedName(directory, "PAPER.epub"); name != "PAPER.epub" {
		t.Errorf("another file is taken for %s", name)
	}
}

func TestADeliveryWaitsForTheOneBefore(t *testing.T) {
	paper := t.TempDir()
	c := rootRun(t, paper, paper, "markdown")
	c.deliver()
	release := lockRecords(c.outputRecords())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.deliver()
	}()
	select {
	case <-done:
		t.Error("two deliveries at once")
	case <-time.After(200 * time.Millisecond):
	}
	release()
	<-done
}

func TestThePDFTypstMakesIsKnownWhereverItsNameStands(t *testing.T) {
	directory := t.TempDir()
	putFile(t, directory, "main.typ", "x")
	known := map[string][]string{"main.typ": {digestOf(filepath.Join(directory, "main.typ"))}}
	for _, before := range []int{0, 64<<10 - 3, 64 << 10, 200_000} {
		putFile(t, directory, "main.pdf", "%PDF-1.7"+strings.Repeat("x", before)+"(Typst 0.15.1)")
		if !madeBeside(directory, "main.pdf", known) {
			t.Errorf("not seen after %d bytes", before)
		}
	}
	for name, seen := range map[string]bool{"desktop.INI": true, "thumbs.db": true, ".DS_Store": true, "notes.db": false} {
		putFile(t, directory, name, "x")
		if madeBeside(directory, name, known) != seen {
			t.Errorf("%s: %v", name, !seen)
		}
	}
}

// Everything else that the author can put into a full product, or into what a failed run set aside there.
func TestNothingOfTheAuthorsInAProductDirectoryIsTaken(t *testing.T) {
	for name, author := range map[string]func(product string){
		"a file for a directory": func(product string) { putFile(t, product, "html", "mine") },
		"a link for a directory": func(product string) { _ = os.Symlink(t.TempDir(), filepath.Join(product, "html")) },
		"a directory that cannot be read": func(product string) {
			putFile(t, product, "html/mine/x", "mine")
			_ = os.Chmod(filepath.Join(product, "html/mine"), 0)
			t.Cleanup(func() { _ = os.Chmod(filepath.Join(product, "html/mine"), 0o755) })
		},
	} {
		if strings.HasSuffix(name, "read") && os.Geteuid() == 0 {
			continue
		}
		product := t.TempDir()
		putFile(t, product, "manifest.json", listOf("html/index.html", "index.html"))
		putFile(t, product, "index.html", "old")
		author(product)
		if slices.Contains(productEntries(product), "html") || failsWith(func() { refuseAddedFiles(product) }) == "" {
			t.Errorf("%s is taken for relatex's", name)
		}
	}
	product := t.TempDir()
	putFile(t, product, "pdf-ua2/export.json", `{"tagging": {"pdf": "/x/pdf-ua2/paper.pdf"}}`)
	putFile(t, product, "pdf-ua2/paper.pdf", "tagged")
	if !ownTaggedPDF(filepath.Join(product, taggedPDF)) {
		t.Error("the tagged PDF is not relatex's")
	}
	putFile(t, product, "pdf-ua2/scan.pdf", "mine")
	if ownTaggedPDF(filepath.Join(product, taggedPDF)) {
		t.Error("a PDF of the author's beside the tagged one is taken for relatex's")
	}
}

func TestAFileOfTheAuthorsInASetAsideProductIsKept(t *testing.T) {
	for _, clear := range []func(product string){clearSetAside, func(product string) { setAsideProducts(product, "boom") }} {
		product := t.TempDir()
		putFile(t, product, "manifest.json", listOf("index.html"))
		putFile(t, product, "index.html", "new")
		putFile(t, product, "_stale/manifest.json", listOf("html/index.html"))
		putFile(t, product, "_stale/html/index.html", "old")
		putFile(t, product, "_stale/html/mine.html", "mine")
		clear(product)
		if kept, _ := filepath.Glob(filepath.Join(product, "kept-*", "html", "mine.html")); len(kept) != 1 {
			t.Errorf("the author's file is gone: %v", listing(t, product))
		}
	}
}

func TestANoteThatIsALinkIsNotWrittenThrough(t *testing.T) {
	product, elsewhere := t.TempDir(), t.TempDir()
	putFile(t, elsewhere, "log.txt", failureOpening+"dawn")
	if err := os.Symlink(filepath.Join(elsewhere, "log.txt"), filepath.Join(product, failureNote)); err != nil {
		t.Skip(err)
	}
	setAsideProducts(product, "boom")
	clearNote(product)
	if data, _ := os.ReadFile(filepath.Join(elsewhere, "log.txt")); string(data) != failureOpening+"dawn" || !present(product, failureNote) {
		t.Errorf("the linked file reads %q", data)
	}
}
