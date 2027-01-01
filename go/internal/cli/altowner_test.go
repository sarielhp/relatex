package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/figdesc"
)

// Paper A has the approval to send its figures; the product named is that of paper B: nothing may be sent, and B's figures are not A's.
func TestTheApprovalOfOnePaperSendsNoOther(t *testing.T) {
	quietMessages(t)
	projects := t.TempDir()
	t.Setenv("RELATEX_PROJECTS_DIR", projects)
	a, product := writeMathProduct(t, transposeY)
	b := t.TempDir()
	if err := os.WriteFile(filepath.Join(b, "main.tex"), []byte("Another paper.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	place := func(paper string) altPlace {
		return altPlace{root: repositoryRoot(t), directory: paper, output: product}
	}
	refused := func(read func() map[string]any) (message string) {
		return failure(func() { read() })
	}
	if place(a).documentToSend() == nil || place(b).document() == nil {
		t.Error("the paper's own product, and one nobody is known to have made, are read")
	}
	if got := refused(place(b).documentToSend); !strings.Contains(got, "approval") {
		t.Errorf("a product of unknown origin: %q", got)
	}
	record := func(paper string) {
		attempt := filepath.Join(projects, "x", "w", "c-1")
		data, err := json.Marshal(map[string]any{"product": realpath(product), "input": realpath(paper)})
		if err == nil {
			err = os.MkdirAll(attempt, 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(attempt, "run.json"), data, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	record(a)
	// Records of other runs that are gone, or being written, are passed over.
	for name, text := range map[string]string{"c-gone": "", "c-half": "{\"product\": "} {
		attempt := filepath.Join(projects, "y", "w", name)
		if err := os.MkdirAll(attempt, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(attempt, "run.json")
		err := os.Symlink(filepath.Join(attempt, "nothing"), target)
		if text != "" {
			err = errors.Join(os.Remove(target), os.WriteFile(target, []byte(text), 0o644))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := refused(place(b).document); !strings.Contains(got, "is a conversion of") {
		t.Errorf("a product of another paper: %q", got)
	}
	// A paper edited since its conversion is still the one that was converted.
	if err := os.WriteFile(filepath.Join(a, "main.tex"), []byte("Edited.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if place(a).documentToSend() == nil {
		t.Error("the edited paper's own product")
	}
}

// Each command that sends asks for it.
func TestTheSendingCommandsRefuseAnotherPaper(t *testing.T) {
	quietMessages(t)
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	clearMathDescribeEnv(t)
	t.Setenv("LITELLM_KEY", "test-key")
	setMathGlobalConfig(t, `{"alt_text": {"command": ["false"], "uploads": true, "endpoint": "http://127.0.0.1:1", "models": ["m"]}, "math_meanings": {"endpoint": "http://127.0.0.1:1"}}`)
	paper, product := t.TempDir(), t.TempDir()
	bundle.Write(repositoryRoot(t), filepath.Join(product, "document.json.gz"),
		map[string]any{"document": mathDocumentFixture(t, transposeY), "source_map": map[string]any{"source_files": map[string]any{"main.tex": strings.Repeat("0", 64)}}})
	texDigest(t, paper, "Another paper.\n")
	sidecar := "[approval]\nupload = true\napproved = \"2026-12-20\"\ncommand = \"false\"\n[approval.math]\nupload = true\napproved = \"2026-12-20\"\ncommand = \"math draft\"\n"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(paper, figdesc.FileName)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paper, figdesc.FileName), []byte(sidecar), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, arguments := range [][]string{{"alt", "draft"}, {"alt", "rank", "--allow-upload"}, {"math", "draft"}} {
		status, _, message := run(t, append(arguments, paper, "--output", product)...)
		if status == 0 || !strings.Contains(message, "approval to send") {
			t.Errorf("%v: status %d, %q", arguments, status, message)
		}
	}
}
