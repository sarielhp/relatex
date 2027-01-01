package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pageverify"
)

// verify reads a finished conversion: a directory with none says how to make one, never passes.
func TestAPanicWhileThePrintIsReadIsItsError(t *testing.T) {
	side := guardedPrintSide(func() printSide { panic("broken") })
	if side.err == nil || side.err.Error() != "internal error: broken" {
		t.Errorf("side %+v", side)
	}
}

func TestVerifyNeedsAFinishedConversion(t *testing.T) {
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	status, stdout, stderr := run(t, "verify", t.TempDir())
	if status != 1 || stdout != "" || !strings.Contains(stderr, "no kept product") || !strings.Contains(stderr, "--verify") {
		t.Errorf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// The files of a product are found beside it, and a product without a page is said to have none.
func TestVerifySourcesOfAStoredProduct(t *testing.T) {
	root := t.TempDir()
	product := filepath.Join(root, "product")
	records := filepath.Join(root, "probe", "external", "output")
	for _, path := range []string{filepath.Join(product, "document.json.gz"), filepath.Join(product, "paper.pdf"),
		filepath.Join(product, "paper-tagged.pdf"), filepath.Join(product, "html", "index.html"),
		filepath.Join(records, "pass-2.jsonl.glyphs.jsonl"), filepath.Join(records, "pass-10.jsonl.glyphs.jsonl")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found := sourcesOf(product, "")
	if filepath.Base(found.pdf) != "paper.pdf" || found.page != filepath.Join(product, "html") || filepath.Base(found.records) != "pass-10.jsonl.glyphs.jsonl" {
		t.Errorf("sources %+v", found)
	}
}

func TestVerifyWordsFindings(t *testing.T) {
	found := verification{Formulas: 3, Findings: []pageverify.Finding{{Page: 2, Formula: 7, Kind: "lost", Text: "«−» is printed and not on the page", Shown: "a−b"}}}
	text := found.text(asText)
	for _, want := range []string{"Printed and not on the page", "page 2, formula 7", "Compared the words and 3 formulas", "1 finding of 1 kind"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q lacks %q", text, want)
		}
	}
	if json := found.text(asJSON); !strings.Contains(json, `"kind": "lost"`) {
		t.Errorf("json %q", json)
	}
}

// Every finding names its issue, and the list of issues stands beside the findings.
func TestVerifyGivesEachFindingItsIssue(t *testing.T) {
	found := verification{Product: "p", Formulas: 3, Findings: []pageverify.Finding{{ID: "m1", Kind: "size", Text: "s"}, {ID: "m2", Kind: "lost", Text: "l"}}}
	var read struct {
		Issues []struct {
			Issue   int
			Harmful bool
			Kind    string
		}
		Findings []struct {
			ID    string
			Issue int
		}
	}
	if err := json.Unmarshal([]byte(found.text(asJSON)), &read); err != nil {
		t.Fatal(err)
	}
	if len(read.Issues) != 2 || !read.Issues[0].Harmful || read.Issues[0].Kind != "lost" || len(read.Findings) != 2 || read.Findings[0].Issue != 2 || read.Findings[1].Issue != 1 {
		t.Errorf("read %+v", read)
	}
	if text := (verification{}).text(asJSON); !strings.Contains(text, `"issues": []`) || !strings.Contains(text, `"findings": []`) {
		t.Errorf("empty lists are not lists: %s", text)
	}
}

func TestVerifyNamesElementsAsThePageDoes(t *testing.T) {
	page := t.TempDir()
	if err := os.WriteFile(filepath.Join(page, "index.html"), []byte(`<math id='n-0123456789'></math><p class="a" id="n-0123499999"></p>`), 0o644); err != nil {
		t.Fatal(err)
	}
	found := verification{Product: "p", Formulas: 1, page: page, Findings: []pageverify.Finding{{ID: "n-0123456789", Kind: "lost", Text: "«a» is lost", TeX: "a+b"}}}
	if text := found.text(asCompact); !strings.Contains(text, "| n-012345 a+b\n") {
		t.Errorf("%s", text)
	}
}

func TestVerifyTakesOneForm(t *testing.T) {
	status, _, stderr := run(t, "verify", "--json", "--llm", t.TempDir())
	if status == 0 || !strings.Contains(stderr, "exclude each other") {
		t.Errorf("status %d, stderr %q", status, stderr)
	}
}
