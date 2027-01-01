package pipeline

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/papersource"
)

func TestProductFilesAreBesideTheMainFile(t *testing.T) {
	got := productFiles("/papers/a", "sub/paper.tex")
	want := []string{"/papers/a/sub/paper.pdf", "/papers/a/sub/paper.synctex.gz", "/papers/a/sub/paper.bbl"}
	for index := range want {
		if filepath.ToSlash(got[index]) != want[index] {
			t.Fatalf("product %d is %q, want %q", index, got[index], want[index])
		}
	}
}

// A build pinned to another date prints another \today: the date is part of the engine stage's
// identity (cohort papers 15 and 42 reused a smoke build made on the run date).
func TestSourceDateIsPartOfTheBuildIdentity(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "1792357709")
	t.Setenv("FORCE_SOURCE_DATE", "1")
	pinned := sourceDate()
	if len(pinned) != 2 || pinned.Get("SOURCE_DATE_EPOCH") != "1792357709" || pinned.Get("FORCE_SOURCE_DATE") != "1" {
		t.Fatalf("pinned date is %v", pinned)
	}
	t.Setenv("SOURCE_DATE_EPOCH", "1793232000")
	if digest(sourceDate()) == digest(pinned) {
		t.Fatal("two build dates share an identity")
	}
}

// The date a caller pins is new for every build: it is no part of what the kept files are reused by, else no build would reuse any.
func TestSourceDateIsNoPartOfTheCompatibilityKey(t *testing.T) {
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	directory := t.TempDir()
	write(t, filepath.Join(directory, "paper.tex"), "\\begin{document}\n")
	c := productSnapshot(t, directory)
	c.options.Engine = papersource.DefaultEngine()
	if _, err := exec.LookPath(c.options.Engine); err != nil {
		t.Skip("no engine installed")
	}
	t.Setenv("SOURCE_DATE_EPOCH", "1792357709")
	key := c.rlxCompatibilityKey()
	if key == "" {
		t.Skip("the search tree cannot be identified here")
	}
	t.Setenv("SOURCE_DATE_EPOCH", "1793232000")
	if c.rlxCompatibilityKey() != key {
		t.Fatal("a new build date drops the kept files")
	}
}

func TestProductsStampChecksShippedBibliographyAndCompatibilityEnvironment(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	t.Setenv("SOURCE_DATE_EPOCH", "1792357709")
	t.Setenv("FORCE_SOURCE_DATE", "1")
	files := []any{map[string]any{"path": "paper.tex", "sha256": "source"}, map[string]any{"path": "paper.bbl", "sha256": "shipped"}}
	c := &conversion{input: directory, compatibilityKey: "toolchain", archive: &input.Archive{Manifest: map[string]any{"main": "paper.tex", "files": files}}}
	pdf := filepath.Join(directory, "paper.pdf")
	write(t, pdf, "PDF")
	c.recordProducts(map[string]any{"paper.pdf": command.FileDigest(pdf)})
	if !c.productsUpToDate() {
		t.Fatal("matching products missed")
	}
	c.forced = []string{"engine"}
	if c.productsUpToDate() {
		t.Fatal("--force engine ran nothing")
	}
	c.forced = nil
	c.searchHintOnly = true
	if c.productsUpToDate() {
		t.Fatal("a partial search fingerprint skipped TeX")
	}
	c.searchHintOnly = false
	files[1].(map[string]any)["sha256"] = "amended"
	if c.productsUpToDate() {
		t.Fatal("edited shipped bibliography accepted")
	}
	files[1].(map[string]any)["sha256"] = "shipped"
	c.compatibilityKey = "changed"
	if c.productsUpToDate() {
		t.Fatal("previous toolchain's products accepted")
	}
	c.compatibilityKey = "toolchain"
	for name, other := range map[string]string{"SOURCE_DATE_EPOCH": "1793232000", "FORCE_SOURCE_DATE": "0"} {
		pinned := os.Getenv(name)
		t.Setenv(name, other)
		if c.productsUpToDate() {
			t.Fatalf("products of another %s accepted", name)
		}
		t.Setenv(name, pinned)
	}
	if !c.productsUpToDate() {
		t.Fatal("the products of the same date missed")
	}
	c.compatibilityKey = ""
	if c.productsUpToDate() {
		t.Fatal("unidentifiable build accepted")
	}
}

func productSnapshot(t *testing.T, directory string) *conversion {
	t.Helper()
	options := Defaults()
	options.Root = absolutePath("../../..")
	options.Input, options.Work, options.Cache = directory, t.TempDir(), "off"
	options.ProductsOnly = true
	c := newConversion(options)
	c.inputStage()
	return c
}

func TestPublishedProductsLeaveSnapshotIntact(t *testing.T) {
	directory, output := t.TempDir(), t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	write(t, filepath.Join(directory, "sub/paper.tex"), "\\begin{document}\n")
	write(t, filepath.Join(directory, "figures/paper.pdf"), "figure")
	first := productSnapshot(t, directory)
	first.pdf = filepath.Join(output, "paper.pdf")
	write(t, first.pdf, "pdf")
	write(t, filepath.Join(output, "paper.synctex.gz"), "sync")
	first.publishProducts(output)
	second := productSnapshot(t, directory)
	if first.archive.Manifest["zip_sha256"] != second.archive.Manifest["zip_sha256"] {
		t.Fatal("publishing PDF and SyncTeX changed the build snapshot")
	}
	write(t, filepath.Join(directory, "sub/paper.pdf"), "author's replacement")
	edited := productSnapshot(t, directory)
	if edited.sourceDigests()["sub/paper.pdf"] == "" || edited.sourceDigests()["figures/paper.pdf"] == "" {
		t.Fatal("author's PDF excluded from build")
	}
}

func TestPublishProductsFollowsDestinationSymlinks(t *testing.T) {
	directory, output := t.TempDir(), t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	write(t, filepath.Join(directory, "paper.tex"), "\\begin{document}\n")
	targetDir := t.TempDir()
	for _, product := range []string{"paper.pdf", "paper.synctex.gz"} {
		path := filepath.Join(targetDir, product+".target")
		// The PDF target exists. The SyncTeX target is created on publication.
		if product == "paper.pdf" {
			write(t, path, "old")
		}
		link := filepath.Join(targetDir, product+".link")
		if err := os.Symlink(filepath.Base(path), link); err != nil {
			t.Skip(err)
		}
		if err := os.Symlink(link, filepath.Join(directory, product)); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(output, product), product)
	}
	c := productSnapshot(t, directory)
	c.pdf = filepath.Join(output, "paper.pdf")
	c.publishProducts(output)
	for _, product := range []string{"paper.pdf", "paper.synctex.gz"} {
		if !symlink(filepath.Join(directory, product)) || !symlink(filepath.Join(targetDir, product+".link")) {
			t.Fatalf("publication replaced a symlink for %s", product)
		}
		if data, err := os.ReadFile(filepath.Join(targetDir, product+".target")); err != nil || string(data) != product {
			t.Fatalf("published %s target = %q, %v", product, data, err)
		}
	}
}

func TestRepublishingThroughInTreeLinksKeepsStampCurrent(t *testing.T) {
	directory, output := t.TempDir(), t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	write(t, filepath.Join(directory, "paper.tex"), "\\begin{document}\n")
	target := filepath.Join(directory, "figs", "result")
	write(t, target, "first PDF")
	write(t, filepath.Join(directory, "figs", "authored"), "first PDF")
	if err := os.Symlink("result", filepath.Join(directory, "figs", "current")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(filepath.Join("figs", "current"), filepath.Join(directory, "paper.pdf")); err != nil {
		t.Fatal(err)
	}
	publish := func(c *conversion, contents string) {
		c.pdf = filepath.Join(output, "paper.pdf")
		write(t, c.pdf, contents)
		c.compatibilityKey = "toolchain"
		c.publishProducts(output)
	}
	publish(productSnapshot(t, directory), "first PDF")
	rebuild := productSnapshot(t, directory)
	if digests := rebuild.sourceDigests(); len(digests) != 2 || digests["figs/authored"] == "" || digests["paper.tex"] == "" {
		t.Fatalf("unexpected build sources %v", digests)
	}
	if !slices.Contains(rebuild.verified, target) {
		t.Fatalf("search tree would include the verified target %s", target)
	}
	publish(rebuild, "replacement PDF")
	next := productSnapshot(t, directory)
	next.compatibilityKey = "toolchain"
	if !next.productsUpToDate() {
		t.Fatal("replacing the linked PDF invalidated its new stamp")
	}
	write(t, target, "author edit")
	edited := productSnapshot(t, directory)
	edited.compatibilityKey = "toolchain"
	if edited.productsUpToDate() || edited.sourceDigests()["figs/result"] == "" {
		t.Fatal("author edit to the linked target was treated as published")
	}
}

func TestGeneratedBibliographyOwnershipSurvivesStampMiss(t *testing.T) {
	directory, output := t.TempDir(), t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	write(t, filepath.Join(directory, "paper.tex"), "\\begin{document}\n")
	database := filepath.Join(directory, "refs.bib")
	write(t, database, "@misc{old}")
	first := productSnapshot(t, directory)
	first.pdf = filepath.Join(output, "paper.pdf")
	write(t, first.pdf, "pdf")
	write(t, filepath.Join(output, "paper.bbl"), "old bibliography")
	// Even a build without a reusable toolchain identity owns what it publishes.
	first.publishProducts(output)
	write(t, database, "@misc{new}")
	second := productSnapshot(t, directory)
	bbl := filepath.Join(directory, "paper.bbl")
	if second.sourceDigests()["paper.bbl"] != "" || first.sourceDigests()["refs.bib"] == second.sourceDigests()["refs.bib"] {
		t.Fatal("new bibliography inputs did not reach the build alone")
	}
	if data, err := os.ReadFile(bbl); err != nil || string(data) != "old bibliography" {
		t.Fatal("published bibliography was removed before its replacement succeeded")
	}
	second.pdf = first.pdf
	write(t, filepath.Join(output, "paper.bbl"), "new bibliography")
	second.publishProducts(output)
	if data, err := os.ReadFile(bbl); err != nil || string(data) != "new bibliography" {
		t.Fatal("freshly built bibliography was not published")
	}
	write(t, bbl, "author bibliography")
	if productSnapshot(t, directory).sourceDigests()["paper.bbl"] == "" {
		t.Fatal("hand-edited bibliography was treated as generated")
	}
}
