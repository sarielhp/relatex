package htmlkit

import (
	"maps"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
)

// labelledPicture is a picture as decision 137 leaves it: MuPDF's drawing (a nested svg, a glyph
// outline in defs, a clip path) with its labels as SVG text.
const labelledPicture = `<svg height='20pt' viewBox='0 0 30 20' width='30pt' xmlns:xlink='http://www.w3.org/1999/xlink' xmlns='http://www.w3.org/2000/svg'>` +
	`<g transform='matrix(1 0 0 1 0 0)'><svg height='20' preserveAspectRatio='none' viewBox='0 0 30 20' width='30'>
<defs><path d='M0 0H1V1Z' id='font_1_1'/><clipPath id='clip_1'><path d='M0 0H30V20H0Z'/></clipPath></defs>
<g clip-path='url(#clip_1)'><path d='M1 1H29' stroke='#000000'/><use xlink:href='#font_1_1' fill='#000000'/></g>
<text font-family='"LM Roman 10", serif' font-size='10' xml:space='preserve' y='15'><tspan x='2'>a</tspan><tspan x='7'> </tspan><tspan x='9'>&amp;</tspan></text>
</svg></g></svg>`

func TestInlineSVGPrefixesIdsAndReferences(t *testing.T) {
	picture, err := inlineSVG([]byte(labelledPicture), "n-1-")
	if err != nil {
		t.Fatal(err)
	}
	if got := picture.PictureAttributes(); got != ` viewBox="0 0 30 20" xmlns:xlink="http://www.w3.org/1999/xlink" xmlns="http://www.w3.org/2000/svg"` {
		t.Errorf("root attributes %s", got)
	}
	for _, want := range []string{`id="n-1-font_1_1"`, `id="n-1-clip_1"`, `clip-path="url(#n-1-clip_1)"`, `xlink:href="#n-1-font_1_1"`,
		`<path d="M0 0H1V1Z" id="n-1-font_1_1"/>`, `<tspan x="9">&amp;</tspan>`, `xml:space="preserve"`, `font-family="&quot;LM Roman 10&quot;, serif"`} {
		if !strings.Contains(picture.Content, want) {
			t.Errorf("content lacks %s:\n%s", want, picture.Content)
		}
	}
	if strings.Contains(picture.Content, `"#font_1_1"`) || strings.Contains(picture.Content, "url(#clip") {
		t.Errorf("an unprefixed reference is left:\n%s", picture.Content)
	}
}

// TestInlineSVGWritesAttributeValuesAsXMLReadsThem: MuPDF breaks an embedded image's data URI over
// lines; XML reads each line break in a value as a space, an HTML parser would keep it (papers/0191).
func TestInlineSVGWritesAttributeValuesAsXMLReadsThem(t *testing.T) {
	svg := strings.Replace(labelledPicture, "<defs>", "<image xlink:href='data:image/png;base64,\nAB\r\nCD&#10;EF'/><defs>", 1)
	picture, err := inlineSVG([]byte(svg), "n-1-")
	if err != nil {
		t.Fatal(err)
	}
	if want := `<image xlink:href="data:image/png;base64, AB CD&#10;EF"/>`; !strings.Contains(picture.Content, want) {
		t.Errorf("content lacks %s:\n%s", want, picture.Content)
	}
}

// A citation carried in a drawing names the page (its bibliography entry), so inlining the
// picture must not prefix its href as it prefixes the figure's own ids.
func TestInlineSVGAHrefNamesThePage(t *testing.T) {
	svg := strings.Replace(labelledPicture, "<text ", "<a href='#n-bib'><text ", 1)
	svg = strings.Replace(svg, "</text>", "</text></a>", 1)
	picture, err := inlineSVG([]byte(svg), "n-1-")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(picture.Content, `<a href="#n-bib">`) {
		t.Errorf("the drawing's link was rewritten:\n%s", picture.Content)
	}
	if !strings.Contains(picture.Content, `xlink:href="#n-1-font_1_1"`) {
		t.Errorf("the figure's own ids lost their prefix:\n%s", picture.Content)
	}
}

func TestInlineSVGNeedsTextAndNoForbiddenElement(t *testing.T) {
	for name, svg := range map[string]string{
		"no text":        strings.NewReplacer("<text", "<desc", "</text>", "</desc>").Replace(labelledPicture),
		"style":          strings.Replace(labelledPicture, "<defs>", "<style>path{fill:red}</style><defs>", 1),
		"script":         strings.Replace(labelledPicture, "<defs>", "<script>alert(1)</script><defs>", 1),
		"foreign":        strings.Replace(labelledPicture, "<defs>", "<foreignObject/><defs>", 1),
		"not svg":        `<html xmlns='http://www.w3.org/2000/svg'><text>a</text></html>`,
		"svg namespace?": `<svg><text>a</text></svg>`,
	} {
		if _, err := inlineSVG([]byte(svg), "p-"); err == nil {
			t.Errorf("%s: inlined", name)
		}
	}
}

// pictureDocument is one image span showing svg, its source a crop (a picture TeX drew) or a file.
func pictureDocument(svg, source string) (map[string]any, map[string]any) {
	original := mediamodel.Encoded([]byte("%PDF crop"), "application/pdf")
	shown := mediamodel.Encoded([]byte(svg), "image/svg+xml")
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": original["sha256"],
		"representations": map[string]any{"original": original, "html": shown}}
	span := map[string]any{"id": "n-1", "type": "image", "asset": asset["sha256"], "source": source, "width_sp": int64(1_966_080),
		"height_sp": int64(1_310_720)}
	document := map[string]any{"block_order": []any{"b"}, "nodes": map[string]any{"b": map[string]any{"id": "b", "content": []any{span}}},
		"assets": map[string]any{"items": map[string]any{ojson.ToS(asset["sha256"]): asset}}}
	return document, span
}

func TestInlinePictureIsAPictureTeXDrewWithLabels(t *testing.T) {
	document, span := pictureDocument(labelledPicture, "rendered/abc.pdf")
	if _, inline := InlinePicture(document, span); !inline {
		t.Fatal("a cropped picture with labels is not inline")
	}
	for name, change := range map[string]func(map[string]any){
		"author file": func(s map[string]any) { s["source"] = "figs/plot.pdf" },
		"decorative":  func(s map[string]any) { s["decorative"] = true },
		"linked":      func(s map[string]any) { s["external_link"] = "x" },
	} {
		changed := map[string]any{}
		maps.Copy(changed, span)
		change(changed)
		if _, inline := InlinePicture(document, changed); inline {
			t.Errorf("%s: inline", name)
		}
	}
	outlines, span := pictureDocument(strings.NewReplacer("<text", "<desc", "</text>", "</desc>").Replace(labelledPicture), "rendered/abc.pdf")
	if _, inline := InlinePicture(outlines, span); inline {
		t.Error("a picture whose labels stayed outlines is inline")
	}
}

func TestInlinePictureAccessibilityMetadataAndHelpers(t *testing.T) {
	document, span := pictureDocument(labelledPicture, "rendered/abc.pdf")
	span["alt"] = "Diagram of a & b"
	picture, ok := InlinePicture(document, span)
	if !ok {
		t.Fatal("expected inline picture")
	}
	if picture.HasLinks || picture.HasTitle || picture.Role() != "img" {
		t.Fatalf("unexpected flags: links=%v title=%v role=%q", picture.HasLinks, picture.HasTitle, picture.Role())
	}
	if picture.Title != "Diagram of a & b" || picture.TitleID != "n-1-title" {
		t.Fatalf("unexpected title metadata: Title=%q TitleID=%q", picture.Title, picture.TitleID)
	}
	if got := picture.LabelAttributes("Diagram of a & b"); got != `role="img" aria-labelledby="n-1-title"` {
		t.Errorf("LabelAttributes = %q", got)
	}
	if content := picture.AccessibleContent(""); !strings.HasPrefix(content, `<title id="n-1-title">Diagram of a &amp; b</title>`) {
		t.Errorf("AccessibleContent missing title: %s", content)
	}
	if strings.Contains(picture.Content, "<title") {
		t.Errorf("raw picture.Content must stay unchanged for browser check: %s", picture.Content)
	}

	linkedSVG := strings.Replace(labelledPicture, "<text ", "<a href='#n-bib'><text ", 1)
	linkedSVG = strings.Replace(linkedSVG, "</text>", "</text></a>", 1)
	linkedDoc, linkedSpan := pictureDocument(linkedSVG, "rendered/abc.pdf")
	linkedSpan["alt"] = "Linked diagram"
	linked, ok := InlinePicture(linkedDoc, linkedSpan)
	if !ok || !linked.HasLinks || linked.Role() != "graphics-document" {
		t.Fatalf("expected linked inline picture with graphics-document role, got ok=%v links=%v role=%q", ok, linked.HasLinks, linked.Role())
	}
	if got := linked.LabelAttributes("Linked diagram"); got != `role="graphics-document" aria-label="Linked diagram"` {
		t.Errorf("linked LabelAttributes = %q", got)
	}

	titledSVG := strings.Replace(labelledPicture, "<g transform=", "<title>Existing</title><g transform=", 1)
	titled, err := inlineSVG([]byte(titledSVG), "n-2-")
	if err != nil {
		t.Fatal(err)
	}
	if !titled.HasTitle {
		t.Error("expected HasTitle=true when root SVG has <title>")
	}
	if got := titled.AccessibleContent("Fallback"); strings.HasPrefix(got, "<title>Fallback</title>") {
		t.Errorf("AccessibleContent duplicated existing title: %s", got)
	}
}
