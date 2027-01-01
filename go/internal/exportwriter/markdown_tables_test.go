package exportwriter

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/semantic"
)

// Markdown's tables keep their TeX lengths in CSS pixels: the scale of decision 076's amendment of
// 2026-12-21 is for HTML and EPUB. The wanted files are what 056796630, the last commit before the
// scale, wrote for the documents of the cases 20261221-table-corner-rules and -table-scale-10pt; since 2026-12-26 the first, a table with all its
// lines, has the form of every other table.
func TestMarkdownTablesKeepTeXPixels(t *testing.T) {
	const root = "../../.."
	for _, name := range []string{"table-corners", "table-10pt"} {
		t.Run(name, func(t *testing.T) {
			writer := &Writer{Root: root}
			got, _, _ := semantic.Render("markdown", testDocument(t, "../browser/testdata/"+name+".json"), t.TempDir(), root, "", writer.borrowed())
			want, err := os.ReadFile("testdata/" + name + ".md")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "<table") || got != string(want) {
				t.Errorf("document.md differs from testdata/%s.md:\n%s", name, got)
			}
		})
	}
}

// testDocument is a saved document model.
func testDocument(t *testing.T, path string) map[string]any {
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

// An image in a table cell is a file beside document.md under the name the text uses, as every other image of the
// Markdown is (decision 068; case 20261222-md-table-images): the page's figs/ is no part of this output.
func TestMarkdownTableImagesStandBesideTheText(t *testing.T) {
	const root = "../../.."
	directory := t.TempDir()
	writer := &Writer{Root: root}
	text, _, _ := semantic.Render("markdown", testDocument(t, "testdata/table-images.json"), directory, root, "", writer.borrowed())
	sources := []string{}
	for _, match := range regexp.MustCompile(`<img [^>]*src="([^"]*)"`).FindAllStringSubmatch(text, -1) {
		sources = append(sources, match[1])
	}
	if !slices.Equal(sources, []string{"fig-a.svg", "fig-b.svg"}) || !strings.Contains(text, "](fig-a.svg)") {
		t.Errorf("the table shows %q, want fig-a.svg (the file of the image outside the table) and fig-b.svg", sources)
	}
	for _, source := range sources {
		if data, err := os.ReadFile(filepath.Join(directory, source)); err != nil || !strings.Contains(string(data), "<svg") {
			t.Errorf("%s is no drawing beside document.md: %v", source, err)
		}
	}
}
