package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// rlx builds no product: its run's roots, which the source snapshot excludes, must not hold the paper's
// directory (an empty product expanded to the current directory, and rlx paper.tex found no .tex file).
func TestProductsOnlyRootsLeaveThePaperOut(t *testing.T) {
	paper := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	saved, _ := os.Getwd()
	t.Chdir(paper)
	places := conversionPlaces(&convertOptions{workMode: new("cache"), output: new("output")}, paper, true)
	resolved, _ := filepath.EvalSymlinks(paper)
	for _, root := range places.roots {
		if root == "" || root == paper || root == resolved || slices.Contains([]string{".", saved}, root) {
			t.Fatalf("roots %v hold the paper's directory %s", places.roots, paper)
		}
	}
}

// With "work": "output" rlx has no output directory to work in: it works in the cache and makes nothing beside the paper.
func TestProductsOnlyWorksInTheCache(t *testing.T) {
	paper := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Chdir(paper)
	places := conversionPlaces(&convertOptions{workMode: new("output")}, paper, true)
	if !places.cached || places.scratch == "" || slices.Contains(places.roots, "") {
		t.Errorf("places %+v", places)
	}
}

// rlx throws its own attempt away; those of full conversions stay for `relatex replay`.
func TestDiscardedAttempt(t *testing.T) {
	work := t.TempDir()
	own, earlier := filepath.Join(work, "c-own"), filepath.Join(work, "c-full")
	for _, directory := range []string{own, earlier} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	discardAttempt(work, own)
	discardAttempt(filepath.Join(work, "other"), earlier)
	if _, err := os.Stat(own); err == nil {
		t.Error("the attempt stays")
	}
	if _, err := os.Stat(earlier); err != nil {
		t.Error("another attempt went")
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

func TestAnOutputThatIsNotWrittenIsAFailure(t *testing.T) {
	status := -1
	func() {
		defer finish(fullDisk{}, os.Stderr, false, &status)
		panic(&exitRequest{stdout: "@article{k}\n"})
	}()
	if status != 1 {
		t.Errorf("status %d", status)
	}
}

// The default output root is the paper's directory: it is never a workspace, "work": "output" cannot put
// _product there, and the product stays in the project cache. An output directory elsewhere keeps its
// _product.
func TestPaperDirectoryOutputIsNotAWorkspace(t *testing.T) {
	paper := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	resolved, _ := filepath.EvalSymlinks(paper)
	places := conversionPlaces(&convertOptions{workMode: new("output"), output: new(paper)}, paper, false)
	if !places.cached || places.scratch == "" || slices.Contains(places.roots, resolved) || slices.Contains(places.roots, paper) {
		t.Errorf("the paper directory is a workspace: %+v", places)
	}
	if got := defaultProduct(paper, places.scratch); filepath.Dir(got) != places.scratch {
		t.Errorf("product %s is not in the project cache %s", got, places.scratch)
	}
	elsewhere := filepath.Join(t.TempDir(), "reading")
	other := conversionPlaces(&convertOptions{workMode: new("output"), output: new(elsewhere)}, paper, false)
	if other.cached || !slices.Contains(other.roots, other.workspace) {
		t.Errorf("an explicit output directory lost its workspace: %+v", other)
	}
}

func TestOutputHoldsInput(t *testing.T) {
	paper := t.TempDir()
	if !outputHoldsInput(paper, paper) || !outputHoldsInput(filepath.Dir(paper), paper) {
		t.Error("the paper's directory and its parents hold the paper")
	}
	if outputHoldsInput(filepath.Join(paper, "html"), paper) || outputHoldsInput(t.TempDir(), paper) {
		t.Error("a directory below or beside the paper holds it")
	}
}

// -o . names the paper's directory as the default does: a relative root is resolved before it is compared.
func TestRelativeOutputRootHoldsThePaper(t *testing.T) {
	paper := t.TempDir()
	t.Chdir(paper)
	if !outputHoldsInput(".", paper) {
		t.Error(`-o . is not the paper's directory`)
	}
	if outputHoldsInput("elsewhere", paper) {
		t.Error("a new subdirectory holds the paper")
	}
}
