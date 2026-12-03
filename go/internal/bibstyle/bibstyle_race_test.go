package bibstyle

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// writeStyle puts a Typst style file in the resource library under root.
func writeStyle(t *testing.T, root, name, body string) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(Library))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".typ"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// findStyle is Find with the boolean turned into a test failure.
func findStyle(t *testing.T, search Search, names []string) Style {
	t.Helper()
	style, _, ok := search.Find(names)
	if !ok {
		t.Fatalf("Find(%v) found no style", names)
	}
	return style
}

// TestFindConcurrentLibraryLookups: many readers share one library, and an absent, empty or
// malformed search finds nothing instead of guessing.
func TestFindConcurrentLibraryLookups(t *testing.T) {
	root := t.TempDir()
	writeStyle(t, root, "plain", "@book{plain}")
	writeStyle(t, root, "alphabetic", "@book{alphabetic}")
	search := Search{Root: root}

	if style := findStyle(t, search, []string{"missing", "plain"}); style.Name != "plain" || style.Origin != OriginLibrary ||
		len(style.SHA256) != 64 || !strings.HasSuffix(style.Path, filepath.FromSlash("plain.typ")) {
		t.Fatalf("plain style %+v", style)
	}

	for _, names := range [][]string{{}, {""}, {"."}, {".."}, {"../plain"}, {`..\plain`}, {"dir/plain"}} {
		if style, _, ok := search.Find(names); ok {
			t.Errorf("Find(%v) = %+v, want nothing", names, style)
		}
	}
	if style, _, ok := (Search{Root: filepath.Join(root, "absent")}).Find([]string{"plain"}); ok {
		t.Errorf("a missing library found %+v", style)
	}
	if style, _, ok := (Search{Root: t.TempDir()}).Find([]string{"plain"}); ok {
		t.Errorf("an empty library found %+v", style)
	}

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				if style, _, ok := search.Find([]string{"alphabetic"}); !ok || style.Name != "alphabetic" ||
					style.Origin != OriginLibrary || len(style.SHA256) != 64 {
					errs <- os.ErrInvalid
					return
				}
				if _, _, ok := search.Find([]string{"", "..", "a/b"}); ok {
					errs <- os.ErrInvalid
					return
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent Find: %v", err)
	}
}

// TestReadRequestConcurrentAndMalformed: reading a build's request is pure input parsing, so
// concurrent readers of absent and malformed files agree, and no request is a zero Request.
func TestReadRequestConcurrentAndMalformed(t *testing.T) {
	output := t.TempDir()
	if request := ReadRequest(output, "paper"); request.Processor != "" || len(request.Styles) != 0 || len(request.Databases) != 0 {
		t.Errorf("absent request %+v", request)
	}

	malformed := filepath.Join(output, "broken.aux")
	if err := os.WriteFile(malformed, []byte(`\bibstyle{plain}`), 0o600); err != nil {
		t.Fatal(err)
	}
	style := filepath.Join(output, "healthy.aux")
	if err := os.WriteFile(style, []byte(`\bibstyle{ plain }`+"\n"+`\bibdata{one, two}`), 0o600); err != nil {
		t.Fatal(err)
	}

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				broken := ReadRequest(output, "broken")
				if broken.Processor != "" {
					errs <- os.ErrInvalid
					return
				}
				healthy := ReadRequest(output, "healthy")
				if healthy.Processor != BibTeX || len(healthy.Styles) != 1 || healthy.Styles[0] != "plain" ||
					len(healthy.Databases) != 2 || healthy.Databases[0] != "one" || healthy.Databases[1] != "two" {
					errs <- os.ErrInvalid
					return
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent ReadRequest: %v", err)
	}
}
