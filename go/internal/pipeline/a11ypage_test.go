package pipeline

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/a11yreport"
	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// A document without a title block has no frontmatter key: the title falls back to the file name
// (it used to fail with `key not found: "frontmatter"`).
func TestDocumentTitleWithoutTitleBlock(t *testing.T) {
	cases := []struct {
		name     string
		document map[string]any
		want     string
	}{
		{"no frontmatter", map[string]any{}, "hw_01.tex"},
		{"empty title", map[string]any{"frontmatter": map[string]any{"title": "  "}}, "hw_01.tex"},
		{"title", map[string]any{"frontmatter": map[string]any{"title": " Sums "}}, "Sums"},
	}
	for _, tc := range cases {
		c := &conversion{document: tc.document}
		if got := c.documentTitle("dir/hw_01.tex"); got != tc.want {
			t.Errorf("%s: title %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Conversions without html or pdf-ua (such as markdown-only) do not write accessibility.html.
func TestAccessibilityPageRequiresHTMLOrPDFUA(t *testing.T) {
	root := t.TempDir()
	c := &conversion{archive: &input.Archive{Manifest: map[string]any{"main": "paper.tex"}}, options: Options{Root: t.TempDir()}}
	c.writeAccessibilityPage(root, ojson.Object{{"markdown", ojson.Object{}}})
	if isFile(filepath.Join(root, a11yreport.FileName)) {
		t.Fatalf("%s was written without html or pdf-ua", a11yreport.FileName)
	}
}

// Exports with html or pdf-ua carry the report page (decision 112): missing web measurement,
// EPUB, or tagged PDF gives honest reasons rather than failing on the nil document and lint.
func TestAccessibilityPageForHTMLOrPDFUA(t *testing.T) {
	for _, format := range []string{"html", "pdf-ua"} {
		root := t.TempDir()
		c := &conversion{archive: &input.Archive{Manifest: map[string]any{"main": "paper.tex"}}, options: Options{Root: t.TempDir()}}
		c.writeAccessibilityPage(root, ojson.Object{{format, ojson.Object{}}})
		data, err := os.ReadFile(filepath.Join(root, a11yreport.FileName))
		if err != nil {
			t.Fatalf("%s: the export has no %s: %v", format, a11yreport.FileName, err)
		}
		page := string(data)
		for _, want := range []string{"the page was not measured", "no EPUB was written"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: page lacks %q", format, want)
			}
		}
		if format == "html" && !strings.Contains(page, "no tagged PDF was built") {
			t.Errorf("%s: page lacks %q", format, "no tagged PDF was built")
		}
		if strings.Contains(page, "<script") {
			t.Errorf("%s: the report page holds a script", format)
		}
	}
}

// A lint that cannot read the source is a note on the page, returned as a reason, never a panic
// that fails the conversion.
func TestSourceLintReportsAnUnreadableSource(t *testing.T) {
	c := &conversion{input: t.TempDir()}
	items, note, _ := c.sourceLint("missing.tex", nil)
	if len(items) != 0 || !strings.Contains(note, "The source could not be read for the lint") {
		t.Errorf("lint of a missing source: %d items, note %q", len(items), note)
	}
}

// accessibility.html is a sibling file in the export root, so the manifest lists it with its digest.
func TestOutputInventoryListsTheAccessibilityPage(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, a11yreport.FileName)
	if err := os.WriteFile(path, []byte("<html>report</html>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	inventory := outputInventory(root)
	if got, want := toS(inventory[a11yreport.FileName]), command.FileDigest(path); got != want {
		t.Errorf("manifest %s = %q, want %q", a11yreport.FileName, got, want)
	}
}

// Structural refusals remain diagnostics, even when a later malformed axe violation fails the export.
func TestAccessibilityMeasurementRefusalOrder(t *testing.T) {
	profile, err := diagnostics.LoadProfile("../../..")
	if err != nil {
		t.Fatal(err)
	}
	malformed := map[string][]any{"other": {false}}
	for _, tc := range []struct {
		name        string
		unavailable error
		status      string
		fatal       bool
	}{
		{"unavailable", errors.New("no browser"), "unverified", false}, {"unmeasured", nil, "unmeasured", false}, {"measured", nil, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &conversion{diagnostics: diagnostics.New(profile, nil, false)}
			root := t.TempDir()
			measured := browser.Measurement{Themes: malformed}
			if tc.status == "unmeasured" {
				reason := "offline"
				measured.Reason = &reason
			}
			run := func() (failure error) {
				defer recovered(&failure)
				c.writeAccessibility(root, measured, tc.unavailable)
				return nil
			}
			failure := run()
			entries := c.diagnostics.Entries()
			if len(entries) == 0 {
				t.Fatal("missing structural diagnostic")
			}
			entry := entries[0].(map[string]any)
			if entry["message"] != `structural checks: key not found: "nodes"` || entry["level"] != "whatever" || entry["code"] != "accessibility.unmeasured" {
				t.Fatal(entry)
			}
			path := filepath.Join(root, "accessibility.json")
			if tc.fatal {
				var rejection stagefail.Failure
				if !errors.As(failure, &rejection) || rejection.Lookup || rejection.Message != "expected an object, got bool" || isFile(path) {
					t.Fatalf("fatal axe refusal %#v", failure)
				}
				return
			}
			doc, ok := readJSONMap(path)
			if failure != nil || !ok || doc["status"] != tc.status || doc["claim"] != nil || !reflect.DeepEqual(doc["structural"], []any{}) {
				t.Fatalf("report %v, error %v", doc, failure)
			}
		})
	}
}

func TestAccessibilityPageMatchesOpenChecksToPrintedSourceItems(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "paper.tex"), []byte("\\documentclass{article}\n\\includegraphics{plot}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	web := `{"status":"measured","structural":[{"check":"language_declared","status":"gap","count":1,"items":[{"problem":"undeclared"}]}],"open_items":[{"source":"structural","id":"language_declared","count":1},{"source":"structural","id":"image_alternatives","count":1},{"source":"axe","id":"color-contrast","count":2}]}`
	if err := os.WriteFile(filepath.Join(root, "accessibility.json"), []byte(web), 0o600); err != nil {
		t.Fatal(err)
	}
	document := map[string]any{"nodes": map[string]any{}, "block_order": []any{}, "assets": map[string]any{"items": map[string]any{}}}
	c := &conversion{input: root, document: document, archive: &input.Archive{Manifest: map[string]any{"main": "paper.tex"}}, options: Options{Root: root}}
	c.writeAccessibilityPage(root, ojson.Object{{"html", ojson.Object{}}})
	data, err := os.ReadFile(filepath.Join(root, a11yreport.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"paper.tex:1", "paper.tex:2", "also open, with no source item here: image_alternatives (1), color-contrast (2)."} {
		if !strings.Contains(string(data), want) {
			t.Errorf("HTML report missing %q", want)
		}
	}
}
