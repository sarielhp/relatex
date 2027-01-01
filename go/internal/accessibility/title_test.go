package accessibility

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
)

func documentTitleRow(t *testing.T, document map[string]any, html string, accessible bool) map[string]any {
	t.Helper()
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "index.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := Structural("../../..", document, nil, directory, accessible)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range rows {
		row := value.(map[string]any)
		if row["check"] == "document_title" {
			return row
		}
	}
	t.Fatal("missing document_title row")
	return nil
}

func TestDocumentTitleGatesAccessibleClaim(t *testing.T) {
	noFront := map[string]any{
		"language":    map[string]any{"tag": "en", "source": "babel", "name": "english"},
		"block_order": []any{},
		"nodes":       map[string]any{},
	}
	cases := []struct {
		name        string
		doc         map[string]any
		html        string
		accessible  bool
		wantStatus  string
		wantProblem string
		wantTitle   string
	}{
		{"missing title on accessible", noFront, `<!DOCTYPE html><html lang="en"><head></head><body></body></html>`, true, "gap", "missing", ""},
		{"empty title on accessible", noFront, `<html lang="en"><head><title>  </title></head></html>`, true, "gap", "empty", ""},
		{"invisible title matching the source", map[string]any{
			"language":    map[string]any{"tag": "en", "source": "babel", "name": "english"},
			"frontmatter": map[string]any{"title": "\u200b\u2800"},
			"block_order": []any{},
			"nodes":       map[string]any{},
		}, `<html lang="en"><head><title>&#8203;&#x2800;</title></head></html>`, true, "gap", "empty", ""},
		{"fallback Reading copy", noFront, `<html lang="en"><head><title>Reading copy</title></head></html>`, true, "gap", "fallback", "Reading copy"},
		{"fallback entity encoded", noFront, `<html lang="en"><head><title>Reading&#x20;copy</title></head></html>`, true, "gap", "fallback", "Reading copy"},
		{"fallback Untitled document", noFront, `<html lang="en"><head><title>Untitled document</title></head></html>`, true, "gap", "fallback", "Untitled document"},
		{"real title passes", noFront, `<html lang="en"><head><title>Player Modeling via Bandits</title></head></html>`, true, "pass", "", ""},
		{"matching frontmatter Reading copy passes", map[string]any{
			"language":    map[string]any{"tag": "en", "source": "babel", "name": "english"},
			"frontmatter": map[string]any{"title": "Reading copy"},
			"block_order": []any{},
			"nodes":       map[string]any{},
		}, `<html lang="en"><head><title>Reading copy</title></head></html>`, true, "pass", "", ""},
		{"entity and whitespace match frontmatter", map[string]any{
			"language":    map[string]any{"tag": "en", "source": "babel", "name": "english"},
			"frontmatter": map[string]any{"title": "Reading  copy"},
			"block_order": []any{},
			"nodes":       map[string]any{},
		}, `<html lang="en"><head><title>Reading copy</title></head></html>`, true, "pass", "", ""},
		{"standard conversion flags fallback title", noFront, `<html lang="en"><head><title>Reading copy</title></head></html>`, false, "gap", "fallback", "Reading copy"},
		{"standard conversion flags missing title", noFront, `<html lang="en"><head></head></html>`, false, "gap", "missing", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := documentTitleRow(t, tc.doc, tc.html, tc.accessible)
			if row["criterion"] != "2.4.2" || row["status"] != tc.wantStatus {
				t.Fatalf("row = %v, want criterion 2.4.2 status %s", row, tc.wantStatus)
			}
			items := row["items"].([]any)
			if tc.wantProblem == "" {
				if row["count"] != int64(0) || len(items) != 0 {
					t.Fatalf("unexpected items: %v", items)
				}
				return
			}
			if row["count"] != int64(1) || len(items) != 1 {
				t.Fatalf("items = %v, want 1", items)
			}
			item := items[0].(map[string]any)
			if item["problem"] != tc.wantProblem {
				t.Errorf("problem = %v, want %s", item["problem"], tc.wantProblem)
			}
			if tc.wantTitle != "" && item["title"] != tc.wantTitle {
				t.Errorf("title = %v, want %q", item["title"], tc.wantTitle)
			}
		})
	}
	clean := map[string]any{"axe": "4.14.0", "tags": []any{}, "themes": map[string]any{"light": []any{}, "dark": []any{}}}
	row := documentTitleRow(t, noFront, `<html lang="en"><head><title>Reading copy</title></head></html>`, true)
	report := reportRecord(t, "measured", "", clean, []any{row})
	if report["claim"] != nil {
		t.Fatalf("fallback title claimed %v, want nil", report["claim"])
	}
	open := report["open_items"].([]any)
	if len(open) != 1 || open[0].(map[string]any)["id"] != "document_title" || open[0].(map[string]any)["criterion"] != "2.4.2" {
		t.Fatalf("open_items = %v", open)
	}
	passing := documentTitleRow(t, noFront, `<html lang="en"><head><title>A Real Title</title></head></html>`, true)
	if claim := reportRecord(t, "measured", "", clean, []any{passing})["claim"]; claim != htmlkit.WCAGClaim {
		t.Fatalf("real title claimed %v, want %q", claim, htmlkit.WCAGClaim)
	}
}
