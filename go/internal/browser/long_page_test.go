package browser

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

// longPage evaluates the scripts on a page whose body is a 300,000 px spacer followed by the
// given content: a book's depth, where Chromium's single-float client rects round to 1/32 px.
func longPage(t *testing.T, content string, scripts ...string) []any {
	t.Helper()
	directory := localPageDirectory(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="15" height="15"><rect width="15" height="15"/></svg>`
	page := `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Fixture</title></head>
<body><main><div style="height:300000.3px"></div>` + content + `<div style="height:2000px"></div></main></body></html>`
	for name, text := range map[string]string{"index.html": page, "duck.svg": svg} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	results, _, err := withPage(directory, func(browser *connection) []any {
		browser.goTo(pageURL("index.html"))
		values := []any{}
		for _, script := range scripts {
			values = append(values, ojson.Plain((&checker{browser: browser}).evaluateJSON(script)))
		}
		return values
	})
	if err != nil {
		t.Fatalf("browser: %v", err)
	}
	return results
}

// TestImageGeometryIsExactFarDownALongPage: the 838-page book failed "Browser changed image
// display geometry" for images past 2^18 px, whose client-rect height had rounded to 1/32 px.
// Measured with its top in the viewport, the box is the one the style sets.
func TestImageGeometryIsExactFarDownALongPage(t *testing.T) {
	image := `<div style="height:13.7px"></div><img data-kind="image" src="duck.svg" style="display:block;width:14.628006px;height:15.241956px" alt="Image"/>`
	results := longPage(t, strings.Repeat(image, 16), imagesScript, "[window.scrollX, window.scrollY]")
	images := asListVal(results[0])
	if len(images) != 16 {
		t.Fatalf("images %v", images)
	}
	for _, image := range images {
		measured := asMap(image)
		for dimension, expected := range map[string]float64{"width": 14.628006, "height": 15.241956} {
			observed, _ := numberOf(measured[dimension])
			if math.Abs(observed-expected) >= 1.0/64 {
				t.Errorf("%s %v, style %v", dimension, observed, expected)
			}
		}
	}
	if !equalValues(results[1], []any{int64(0), int64(0)}) {
		t.Errorf("scroll not restored: %v", results[1])
	}
}

// TestTableInventoryMeasuresFarDownALongPage: a table cell's box past 2^18 px is measured as exact
// as one at the top of the page.
func TestTableInventoryMeasuresFarDownALongPage(t *testing.T) {
	table := `<div style="height:13.7px"></div><table style="border-spacing:0"><tbody><tr><td style="padding:0">` +
		`<div style="height:15.241956px"></div></td></tr></tbody></table>`
	for _, table := range asListVal(longPage(t, strings.Repeat(table, 16), script(repositoryRoot(t), "table_inventory.js"))[0]) {
		cell := asMap(asListVal(asMap(asListVal(asMap(table)["rows"])[0])["cells"])[0])
		if observed, _ := numberOf(cell["height"]); math.Abs(observed-15.241956) >= 1.0/64 {
			t.Errorf("cell height %v", observed)
		}
	}
}

func localPageDirectory(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("starts local Chromium; runs in full gate")
	}
	chromium := os.Getenv("RELATEX_CHROMIUM")
	if chromium == "" {
		chromium = DefaultBrowser()
	}
	if _, err := os.Stat(chromium); err != nil {
		t.Skip("no Chromium")
	}
	t.Setenv(EndpointVariable, "")
	cache := t.TempDir()
	shareFontCache(t, cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	return t.TempDir()
}

// shareFontCache links the user's fontconfig cache into cache, which is private for the browser's
// session slots: with an empty one every Chromium launch scans every font again (1.5 s a launch).
func shareFontCache(t *testing.T, cache string) {
	t.Helper()
	user, err := os.UserCacheDir()
	if err == nil {
		err = os.Symlink(filepath.Join(user, "fontconfig"), filepath.Join(cache, "fontconfig"))
	}
	if err != nil {
		t.Log("Chromium scans the fonts at each launch:", err)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}
