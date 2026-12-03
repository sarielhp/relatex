package browser

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// TestReplay runs the Go check on the HTML browser_ref.rb prepared for Ruby's (html.orig in
// RELATEX_BROWSER_REF/<paper>) and compares the report or failure, and dom.json with its
// directory's path set aside, with Ruby's.
func TestReplay(t *testing.T) {
	reference := os.Getenv("RELATEX_BROWSER_REF")
	if reference == "" {
		t.Skip("RELATEX_BROWSER_REF names browser_ref.rb's output")
	}
	root := repositoryRoot(t)
	papers, err := os.ReadDir(reference)
	if err != nil {
		t.Fatal(err)
	}
	for _, paper := range papers {
		t.Run(paper.Name(), func(t *testing.T) { replayPaper(t, root, filepath.Join(reference, paper.Name())) })
	}
}

func replayPaper(t *testing.T, resourceRoot, directory string) {
	t.Helper()
	html := filepath.Join(directory, "html.go")
	if err := os.RemoveAll(html); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("cp", "-a", filepath.Join(directory, "html.orig"), html).CombinedOutput(); err != nil {
		t.Fatal(string(output))
	}
	document := readJSON(t, filepath.Join(directory, "document.json"))
	started := time.Now()
	report := checkOrFailure(resourceRoot, html, document)
	t.Logf("%.2fs", time.Since(started).Seconds())
	expected, err := os.ReadFile(filepath.Join(directory, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := canonjson.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, expected) {
		t.Errorf("report differs\n ruby: %s\n go:   %s", expected, actual)
	}
	compareDOM(t, filepath.Join(directory, "html", "dom.json"), filepath.Join(html, "dom.json"))
}

func checkOrFailure(resourceRoot, html string, document map[string]any) map[string]any {
	report, _, err := CheckPaper(resourceRoot, html, document)
	if err != nil {
		if fatal, ok := errors.AsType[*Fatal](err); ok {
			var refusal stagefail.Failure
			if !errors.As(fatal, &refusal) || refusal.Lookup {
				panic(fatal.Cause)
			}
		}
		return map[string]any{"failure": err.Error()}
	}
	return report.Record()
}

func compareDOM(t *testing.T, rubyPath, goPath string) {
	t.Helper()
	ruby, rubyErr := os.ReadFile(rubyPath)
	golang, goErr := os.ReadFile(goPath)
	if rubyErr != nil || goErr != nil {
		if (rubyErr == nil) != (goErr == nil) {
			t.Errorf("dom.json written by one side only: %v %v", rubyErr, goErr)
		}
		return
	}
	// Both sides serve the page at Origin: their URLs agree without a directory to set aside.
	normalized := string(golang)
	if normalized != string(ruby) {
		at := 0
		for at < len(ruby) && at < len(normalized) && ruby[at] == normalized[at] {
			at++
		}
		t.Errorf("dom.json differs at %d\n ruby: %q\n go:   %q", at, excerpt(string(ruby), at), excerpt(normalized, at))
	}
}

func excerpt(text string, at int) string {
	return text[max(at-80, 0):min(at+120, len(text))]
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return asMap(value)
}
