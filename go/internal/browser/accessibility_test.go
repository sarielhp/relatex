package browser

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestAxeLimitGrowsWithThePage: five minutes cover a page of up to 5000 elements, every 5000 more
// add 30 seconds, and no page gets more than 30 minutes.
func TestAxeLimitGrowsWithThePage(t *testing.T) {
	for _, test := range []struct {
		elements int
		limit    time.Duration
	}{
		{0, 300 * time.Second},
		{5000, 300 * time.Second},
		{5001, 330 * time.Second},
		{10000, 330 * time.Second},
		{10001, 360 * time.Second},
		{1 << 30, 30 * time.Minute},
	} {
		if got := axeLimitFor(test.elements); got != test.limit {
			t.Fatalf("axeLimitFor(%d) = %s, want %s", test.elements, got, test.limit)
		}
	}
}

// axePage runs Accessibility on a page with the given body, on the local Chromium (skipped
// without one, as the browser tests are).
func axePage(t *testing.T, body string) map[string]any {
	t.Helper()
	directory := localPageDirectory(t)
	page := `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Fixture</title>
<style>:root { color: #ddd; background: #111 } :root[data-theme="light"] { color: #222; background: #fff }</style></head>
<body><main><h1>Fixture</h1>` + body + `</main></body></html>`
	if err := os.WriteFile(filepath.Join(directory, "index.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	resourceRoot := repositoryRoot(t)
	result, _, err := withPage(directory, func(browser *connection) Measurement {
		browser.goTo(pageURL("index.html"))
		return (&checker{browser: browser, resourceRoot: resourceRoot}).measureAccessibility()
	})
	if err != nil || result.Reason != nil {
		t.Fatalf("browser: %v, axe: %v", err, result.Record())
	}
	got := result.Record()
	if got["axe"] != AxeVersion {
		t.Fatalf("axe version %v", got["axe"])
	}
	return got
}

func ruleIDs(t *testing.T, result map[string]any, theme string) []string {
	t.Helper()
	ids := []string{}
	for _, violation := range fetchList(fetchMap(result, "themes"), theme) {
		ids = append(ids, fetchString(asMap(violation), "id"))
	}
	return ids
}

// TestAxeReportsAnImageWithoutAlternativeInBothThemes: an <img> without alt is axe's image-alt
// violation, with its selector, in the light and the dark theme.
func TestAxeReportsAnImageWithoutAlternativeInBothThemes(t *testing.T) {
	result := axePage(t, `<p>Text.</p><img id="bare" width="10" height="10" src="data:image/gif;base64,R0lGODlhAQABAAAAACw=">`)
	for _, theme := range []string{"light", "dark"} {
		ids := ruleIDs(t, result, theme)
		if len(ids) != 1 || ids[0] != "image-alt" {
			t.Fatalf("%s theme violations %v, want [image-alt]", theme, ids)
		}
		violation := asMap(fetchList(fetchMap(result, "themes"), theme)[0])
		node := asMap(fetchList(violation, "nodes")[0])
		if target := fetchList(node, "target"); len(target) != 1 || target[0] != "#bare" || fetchInt(violation, "count") != 1 {
			t.Fatalf("%s theme node %v", theme, node)
		}
	}
}

// TestAxeFindsNothingOnACleanPage: a page with a language, a title, a heading and text passes in
// both themes.
func TestAxeFindsNothingOnACleanPage(t *testing.T) {
	result := axePage(t, `<p>Text.</p>`)
	for _, theme := range []string{"light", "dark"} {
		if ids := ruleIDs(t, result, theme); len(ids) != 0 {
			t.Fatalf("%s theme violations %v", theme, ids)
		}
	}
}

// TestAxeSeesTheThemesApart: low contrast in the dark theme only is a dark-theme violation.
func TestAxeSeesTheThemesApart(t *testing.T) {
	result := axePage(t, `<style>:root:not([data-theme="light"]) .faint { color: #333 }</style><p class="faint">Faint text.</p>`)
	if ids := ruleIDs(t, result, "light"); len(ids) != 0 {
		t.Fatalf("light theme violations %v", ids)
	}
	if ids := ruleIDs(t, result, "dark"); len(ids) != 1 || ids[0] != "color-contrast" {
		t.Fatalf("dark theme violations %v, want [color-contrast]", ids)
	}
}

// TestReflowViolationShape checks the axe-compatible record emitted for 320px horizontal overflow.
func TestReflowViolationShape(t *testing.T) {
	violation := reflowViolation(480, 320)
	if violation["id"] != ReflowViolationID || violation["count"] != int64(1) || violation["impact"] != "serious" {
		t.Fatalf("unexpected reflow violation: %v", violation)
	}
	nodes := fetchList(violation, "nodes")
	if len(nodes) != 1 {
		t.Fatalf("nodes = %v, want 1", nodes)
	}
	node := asMap(nodes[0])
	if target := fetchList(node, "target"); len(target) != 1 || target[0] != "html" {
		t.Fatalf("target = %v, want [html]", target)
	}
	if failure, _ := node["failure"].(string); failure != "Document scrollWidth (480px) exceeds viewport innerWidth (320px) at 320px reflow width" {
		t.Fatalf("failure = %q", failure)
	}
}

// TestReflow320pxReportsHorizontalOverflowInBothThemes verifies WCAG 1.4.10 detection in light and dark themes.
func TestReflow320pxReportsHorizontalOverflowInBothThemes(t *testing.T) {
	result := axePage(t, `<div id="wide" style="width:450px;height:10px"></div>`)
	for _, theme := range []string{"light", "dark"} {
		ids := ruleIDs(t, result, theme)
		if len(ids) != 1 || ids[0] != ReflowViolationID {
			t.Fatalf("%s theme violations %v, want [%s]", theme, ids, ReflowViolationID)
		}
	}
}

// TestReflow320pxSeesTheThemesApart verifies horizontal overflow restricted to the dark theme is reported only there.
func TestReflow320pxSeesTheThemesApart(t *testing.T) {
	result := axePage(t, `<style>:root:not([data-theme="light"]) #wide { width: 450px }</style><div id="wide" style="height:10px"></div>`)
	if ids := ruleIDs(t, result, "light"); len(ids) != 0 {
		t.Fatalf("light theme violations %v, want []", ids)
	}
	if ids := ruleIDs(t, result, "dark"); len(ids) != 1 || ids[0] != ReflowViolationID {
		t.Fatalf("dark theme violations %v, want [%s]", ids, ReflowViolationID)
	}
}
