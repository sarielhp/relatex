//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// whileTheDocumentLoads makes the conversion's bundle a pipe, so edit runs after the import has read the
// sidecars and before it gets the document.
func whileTheDocumentLoads(t *testing.T, product string, edit func()) {
	t.Helper()
	path := filepath.Join(product, "document.json.gz")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip("no named pipes here: ", err)
	}
	go func() {
		pipe, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			t.Error(err)
			return
		}
		edit()
		if _, err := pipe.Write(data); err != nil {
			t.Error(err)
		}
		if err := pipe.Close(); err != nil {
			t.Error(err)
		}
	}()
}

// An alt text the author saves while an import loads the document stays, and nothing of the import is saved.
func TestImportKeepsAnAltTextSavedMeanwhile(t *testing.T) {
	const drafts = "[figs.a]\nalt = \"Drafted.\"\nprovenance = \"model\"\n"
	const mine = drafts + "[figs.b]\nalt = \"Mine.\"\n"
	accept := "[figs.a]\nalt = \"Drafted.\"\nshown = \"Drafted.\"\n"
	for name, tc := range map[string]struct {
		head      string
		withMeans bool
	}{
		"alone": {head: accept + "[figs.gone]\nalt = \"x\"\nshown = \"\"\nsha256 = \"0\"\n"}, // the sha256 needs the document
		"joint": {head: accept, withMeans: true},
	} {
		t.Run(name, func(t *testing.T) {
			paper, product := mathDraftEnv(t, `{}`, transposeX)
			x := mathDraftOf(transposeX, "transpose", "0")
			path, figures := writeMeaningsFile(t, paper, x), filepath.Join(paper, figdesc.FileName)
			write := func(text string) {
				if err := os.WriteFile(figures, []byte(text), 0o600); err != nil {
					t.Error(err)
				}
			}
			write(drafts)
			var decisions [][2]any
			if tc.withMeans {
				decisions = append(decisions, [2]any{x, meaningfile.VerdictConfirm})
			}
			saved := saveReview(t, paper, tc.head, []meaningfile.Entry{x}, decisions...)
			whileTheDocumentLoads(t, product, func() { write(mine) })
			message := failure(func() { commandResult("alt", "import", saved, "--paper", paper, "--output", product) })
			if !strings.Contains(message, "changed by someone else") || !strings.Contains(message, authordir.Alt) {
				t.Errorf("the import said %q", message)
			}
			if data, err := os.ReadFile(figures); err != nil || string(data) != mine {
				t.Errorf("the author's text is gone: %q %v", data, err)
			}
			if entries, err := meaningfile.Read(path); err != nil || entries[0].Status != meaningfile.StatusDrafted {
				t.Errorf("half of the import was saved: %+v %v", entries, err)
			}
		})
	}
}
