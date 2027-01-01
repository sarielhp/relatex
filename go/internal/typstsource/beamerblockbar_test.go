package typstsource

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

const titleSizeSP = int64(12 * 65536)

func imageSpan(id string, width, height int64, source string) map[string]any {
	return map[string]any{"id": id, "type": "image", "width_sp": width * 65536, "height_sp": height * 65536,
		"depth_sp": int64(0), "source": source, "asset": "bar", "placement": map[string]any{"id": "pl"}}
}

func titleTextOf(value string) map[string]any {
	return map[string]any{"type": "text", "text": value, "style": map[string]any{"size_sp": titleSizeSP}}
}

func beamerBlockDocument(titleText string, bar map[string]any) map[string]any {
	block := map[string]any{"id": "t", "type": "theorem", "children": []any{"p1", "p2", "p3"},
		"semantics": map[string]any{"kind": "theorem", "environment": "block", "beamer_block": "block", "numbered": false}}
	title := map[string]any{"id": "p1", "type": "paragraph", "content": []any{titleTextOf(titleText)}}
	barNode := map[string]any{"id": "p2", "type": "paragraph", "content": []any{bar}}
	body := map[string]any{"id": "p3", "type": "paragraph", "content": []any{text("Body words.")}}
	return testDocument([]map[string]any{block}, []map[string]any{title, barNode, body}, nil)
}

func withSVG(document map[string]any, inner string) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg">` + inner + `</svg>`
	directive := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	document["assets"] = map[string]any{
		"status": "source_verified",
		"items": map[string]any{
			"bar": map[string]any{
				"schema_version": "media-1",
				"sha256":         "bar",
				"representations": map[string]any{
					"display:pl": map[string]any{"mime_type": "image/svg+xml", "data_uri": directive},
				},
			},
		},
	}
}

func withTitleBarSVG(document map[string]any, text string) {
	withSVG(document, `<text>`+text+`</text>`)
}

func renderWithFigureAsset(t *testing.T, document map[string]any, name string) string {
	t.Helper()
	output, _ := renderAndReport(t, document, name)
	return output
}

func renderAndReport(t *testing.T, document map[string]any, name string) (string, map[string]any) {
	t.Helper()
	doc := paperdoc.FromMap(document)
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
	indexDocument(e.ctx)
	e.ctx.Page.Printed = printedPages(filepath.Join("testdata", "beamer-block-bar"))
	if e.ctx.Page.Printed == nil {
		t.Fatal("testdata/beamer-block-bar holds no glyph owners")
	}
	key, err := canonjson.Marshal([]any{"bar", map[string]any{"id": "pl"}})
	if err != nil {
		t.Fatal(err)
	}
	e.ctx.Assets.Record(string(key), name)
	output := renderDocument(e.ctx)
	return output, reportToMap(buildReport(e.ctx))
}

// The case's beamer block structure: the title paragraph is printed as the head and the
// directly following title-bar picture, whose recorded box holds the title paragraph's glyphs,
// is not printed again, so the title is printed exactly once.
func TestBeamerBlockTitleBarIsNotPrinted(t *testing.T) {
	document := beamerBlockDocument("Alpha topic", imageSpan("bar", 436, 7, "rendered/bar.pdf"))
	withTitleBarSVG(document, "Alpha topic")
	output := renderWithFigureAsset(t, document, "bar")
	if got := strings.Count(output, "Alpha topic"); got != 1 {
		t.Errorf("title printed %d times, want 1:\n%s", got, output)
	}
	if got := strings.Count(output, "#image("); got != 0 {
		t.Errorf("block keeps %d title-bar pictures, want 0:\n%s", got, output)
	}
}

// The export's report names the title bar it left out, once however often it was rendered, and names nothing when a
// picture stays; the images check reads it (lib/relatex/typst_title_bars.rb).
func TestBeamerBlockTitleBarLeftOutIsReported(t *testing.T) {
	_, report := renderAndReport(t, beamerBlockDocument("Alpha topic", imageSpan("bar", 436, 7, "rendered/bar.pdf")), "bar")
	if bars, _ := report["title_bars"].([]any); len(bars) != 1 || bars[0] != "bar" {
		t.Errorf("title_bars = %v, want the bar's image", report["title_bars"])
	}
	_, report = renderAndReport(t, beamerBlockDocument("Alpha topic", imageSpan("content", 400, 20, "rendered/content.pdf")), "fig-real")
	if _, reported := report["title_bars"]; reported {
		t.Errorf("title_bars = %v for a picture that stays", report["title_bars"])
	}
}

// A title bar whose SVG splits the title across tspans (E-s-e-m-p-i-o) is still dropped from the
// glyph owners; its SVG text plays no role.
func TestBeamerBlockTspanSplitSVGTitleBarIsNotPrinted(t *testing.T) {
	document := beamerBlockDocument("Esempio", imageSpan("bar", 436, 7, "rendered/bar.pdf"))
	withSVG(document, `<text><tspan>E</tspan><tspan>s</tspan><tspan>e</tspan><tspan>m</tspan><tspan>p</tspan><tspan>i</tspan><tspan>o</tspan></text>`)
	output := renderWithFigureAsset(t, document, "bar")
	if got := strings.Count(output, "Esempio"); got != 1 {
		t.Errorf("title printed %d times, want 1:\n%s", got, output)
	}
	if got := strings.Count(output, "#image("); got != 0 {
		t.Errorf("block keeps %d tspan-split title-bar pictures, want 0:\n%s", got, output)
	}
}

// A wide picture right after the title whose SVG repeats the title word, but whose recorded box
// holds none of the title paragraph's glyphs, is content and stays; this holds whether it is not
// described as decorative or explicitly non-decorative.
func TestBeamerBlockContentImageWithTitleWordsInSVGIsKept(t *testing.T) {
	for _, test := range []struct {
		name       string
		decorative any
	}{
		{"absent decorative", nil},
		{"explicit not decorative", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			image := imageSpan("content", 400, 20, "rendered/content.pdf")
			if test.decorative != nil {
				image["decorative"] = test.decorative
			}
			document := beamerBlockDocument("Alpha topic", image)
			withTitleBarSVG(document, "Alpha topic")
			output := renderWithFigureAsset(t, document, "fig-real")
			if got := strings.Count(output, "Alpha topic"); got != 1 {
				t.Errorf("title printed %d times, want 1:\n%s", got, output)
			}
			if got := strings.Count(output, `#image("fig-real"`); got != 1 {
				t.Errorf("block keeps %d content images with title words in their SVG, want 1:\n%s", got, output)
			}
		})
	}
}

// A decorative picture directly after the title whose recorded box holds no title glyphs is
// content and stays.
func TestBeamerBlockDecorativeContentImageIsKept(t *testing.T) {
	image := imageSpan("content", 400, 20, "rendered/content.pdf")
	image["decorative"] = true
	document := beamerBlockDocument("Alpha topic", image)
	withTitleBarSVG(document, "Alpha topic")
	output := renderWithFigureAsset(t, document, "fig-real")
	if got := strings.Count(output, "Alpha topic"); got != 1 {
		t.Errorf("title printed %d times, want 1:\n%s", got, output)
	}
	if got := strings.Count(output, `#image("fig-real"`); got != 1 {
		t.Errorf("block keeps %d decorative content images, want 1:\n%s", got, output)
	}
}

// An image explicitly marked not decorative stays even when the title paragraph's glyphs fall in
// its recorded box.
func TestBeamerBlockExplicitNonDecorativeTitleGlyphsImageIsKept(t *testing.T) {
	image := imageSpan("bar", 436, 7, "rendered/bar.pdf")
	image["decorative"] = false
	document := beamerBlockDocument("Alpha topic", image)
	withTitleBarSVG(document, "Alpha topic")
	output := renderWithFigureAsset(t, document, "fig-real")
	if got := strings.Count(output, `#image("fig-real"`); got != 1 {
		t.Errorf("block keeps %d explicitly non-decorative images, want 1:\n%s", got, output)
	}
}

// A picture directly after the title that is decorative and whose recorded box holds title
// paragraph glyphs is the title bar and is dropped.
func TestBeamerBlockDecorativeTitleBarIsNotPrinted(t *testing.T) {
	image := imageSpan("bar", 436, 7, "rendered/bar.pdf")
	image["decorative"] = true
	document := beamerBlockDocument("Alpha topic", image)
	output := renderWithFigureAsset(t, document, "bar")
	if got := strings.Count(output, "#image("); got != 0 {
		t.Errorf("block keeps %d decorative title-bar pictures, want 0:\n%s", got, output)
	}
}

// A beamer theorem's title bar picture directly after its title/head paragraph is dropped too
// (slides/0029).
func TestBeamerTheoremTitleBarIsNotPrinted(t *testing.T) {
	theorem := map[string]any{"id": "t", "type": "theorem", "children": []any{"tp1", "tbar", "tp3"},
		"semantics": map[string]any{"kind": "theorem", "environment": "example", "title": "Example", "numbered": false}}
	title := map[string]any{"id": "tp1", "type": "paragraph", "content": []any{titleTextOf("Esempio")}}
	barNode := map[string]any{"id": "tbar", "type": "paragraph", "content": []any{imageSpan("theorem-bar", 436, 7, "rendered/bar.pdf")}}
	body := map[string]any{"id": "tp3", "type": "paragraph", "content": []any{text("Parole del corpo.")}}
	document := testDocument([]map[string]any{theorem}, []map[string]any{title, barNode, body}, nil)
	withTitleBarSVG(document, "Esempio")
	output := renderWithFigureAsset(t, document, "bar")
	if got := strings.Count(output, "Esempio"); got != 1 {
		t.Errorf("title printed %d times, want 1:\n%s", got, output)
	}
	if got := strings.Count(output, "Parole del corpo."); got != 1 {
		t.Errorf("body printed %d times, want 1:\n%s", got, output)
	}
	if got := strings.Count(output, "#image("); got != 0 {
		t.Errorf("theorem keeps %d title-bar pictures, want 0:\n%s", got, output)
	}
}

// A decorative picture inside a theorem whose recorded box holds no title glyphs is body content
// and stays.
func TestBeamerTheoremDecorativeContentImageIsKept(t *testing.T) {
	theorem := map[string]any{"id": "t", "type": "theorem", "children": []any{"tp1", "tcontent", "tp3"},
		"semantics": map[string]any{"kind": "theorem", "environment": "example", "title": "Example", "numbered": false}}
	title := map[string]any{"id": "tp1", "type": "paragraph", "content": []any{titleTextOf("Esempio")}}
	bar := imageSpan("theorem-content", 436, 7, "rendered/bar.pdf")
	bar["decorative"] = true
	barNode := map[string]any{"id": "tcontent", "type": "paragraph", "content": []any{bar}}
	body := map[string]any{"id": "tp3", "type": "paragraph", "content": []any{text("Parole del corpo.")}}
	document := testDocument([]map[string]any{theorem}, []map[string]any{title, barNode, body}, nil)
	withTitleBarSVG(document, "a decorative rule")
	output := renderWithFigureAsset(t, document, "fig-real")
	if got := strings.Count(output, "Esempio"); got != 1 {
		t.Errorf("title printed %d times, want 1:\n%s", got, output)
	}
	if got := strings.Count(output, `#image("fig-real"`); got != 1 {
		t.Errorf("theorem keeps %d decorative content images, want 1:\n%s", got, output)
	}
}

// For a theorem, a title bar follows the recorded title/head node alone: a first paragraph that
// also carries body text is not a title paragraph, so an image directly after it stays even when
// the paragraph's glyphs fall in the image's box.
func TestBeamerTheoremHeadWithBodyKeepsFollowingImage(t *testing.T) {
	theorem := map[string]any{"id": "t", "type": "theorem", "children": []any{"p1", "p2"},
		"semantics": map[string]any{"kind": "theorem", "environment": "example", "title": "Example", "numbered": false}}
	head := map[string]any{"id": "p1", "type": "paragraph", "content": []any{titleTextOf("Example. Body words.")}}
	image := imageSpan("bar", 436, 7, "rendered/bar.pdf")
	imageNode := map[string]any{"id": "p2", "type": "paragraph", "content": []any{image}}
	document := testDocument([]map[string]any{theorem}, []map[string]any{head, imageNode}, nil)
	withTitleBarSVG(document, "Example")
	output := renderWithFigureAsset(t, document, "fig-real")
	if got := strings.Count(output, `#image("fig-real"`); got != 1 {
		t.Errorf("theorem keeps %d images after a head-plus-body paragraph, want 1:\n%s", got, output)
	}
}
