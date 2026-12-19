package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figures"
)

// imageHTML is the page's markup for the first figure of document.
func imageHTML(document map[string]any) string {
	displayed, _ := figures.Plan("../../..", document)
	p := testPaper(document, nil)
	p.figures = displayed
	return p.imageSpan(p.doc.Nodes["n-0"].Content[0])
}

// paragraphHTML is the page's markup for the first figure's block, as a paragraph.
func paragraphHTML(document map[string]any) string {
	asMap(fetchMap(document, "nodes")["n-0"])["type"] = "paragraph"
	displayed, _ := figures.Plan("../../..", document)
	p := testPaper(document, fetchMap(document, "nodes"))
	p.figures = displayed
	return p.RenderNode("n-0")
}

// TestImageSpanWritesDecorativeAndLongDescriptions: a decorative image (decision 096) has an
// empty alternative with role="presentation"; a long description (decision 110) is a disclosure
// after the image's block, which the image names with aria-details, its text with aria-describedby.
func TestImageSpanWritesDecorativeAndLongDescriptions(t *testing.T) {
	plain := imageHTML(figurePaper(figure("figs/plot.pdf", "10")))
	if !strings.HasSuffix(plain, ` alt="Undescribed image" data-undescribed="true"/>`) || strings.Contains(plain, "role=") {
		t.Errorf("plain image %s", plain)
	}
	decorative := figure("figs/rule.pdf", "10")
	decorative.span["decorative"], decorative.span["alt_provenance"] = true, "source"
	if got := imageHTML(figurePaper(decorative)); !strings.HasSuffix(got, ` alt="" role="presentation"/>`) {
		t.Errorf("decorative image %s", got)
	}
	described := figure("figs/plot.pdf", "10")
	described.span["alt"], described.span["alt_provenance"] = "A plot.", "source"
	described.span["long_description"] = "The error falls <fast>."
	document := figurePaper(described)
	got := imageHTML(document)
	want := `alt="A plot." aria-describedby="n-0-image-description" aria-details="n-0-image-details"/>`
	if !strings.HasPrefix(got, `<img id="n-0-image"`) || !strings.HasSuffix(got, want) {
		t.Errorf("described image %s", got)
	}
	disclosure := `</p><details id="n-0-image-details" data-kind="long-description" class="long-description">` +
		`<summary id="n-0-image-summary" aria-labelledby="n-0-image-summary n-0-image">Description of the figure</summary><p id="n-0-image-description">The error falls &lt;fast&gt;.</p></details>`
	if page := paragraphHTML(document); !strings.HasSuffix(page, disclosure) {
		t.Errorf("described paragraph %s", page)
	}
	document["language"] = map[string]any{"tag": "de"}
	if german := paragraphHTML(document); !strings.Contains(german, `<summary lang="en" id="n-0-image-summary" aria-labelledby="n-0-image-summary n-0-image">`) {
		t.Errorf("a German page's disclosure label %s", german)
	}
}

// TestImageDetailsAreADisclosureInsideTheDescription: a figure's details (decision 125) are their own
// disclosure, "More about this figure", inside the description's after the short text; the image
// names the short text only, and a page in another language marks both labels English.
func TestImageDetailsAreADisclosureInsideTheDescription(t *testing.T) {
	described := figure("figs/plot.pdf", "10")
	described.span["alt"], described.span["alt_provenance"] = "A plot.", "reviewed"
	described.span["long_description"] = "The error falls."
	described.span["description_details"] = "Step 1 halves it; step 2 <again>."
	document := figurePaper(described)
	want := `</p><details id="n-0-image-details" data-kind="long-description" class="long-description">` +
		`<summary id="n-0-image-summary" aria-labelledby="n-0-image-summary n-0-image">Description of the figure</summary><p id="n-0-image-description">The error falls.</p>` +
		`<details class="figure-details"><summary id="n-0-image-more" aria-labelledby="n-0-image-more n-0-image">More about this figure</summary><p>Step 1 halves it; step 2 &lt;again&gt;.</p></details></details>`
	if page := paragraphHTML(document); !strings.HasSuffix(page, want) {
		t.Errorf("paragraph with details %s", page)
	}
	if got := imageHTML(document); !strings.Contains(got, `aria-describedby="n-0-image-description" aria-details="n-0-image-details"`) {
		t.Errorf("image %s", got)
	}
	document["language"] = map[string]any{"tag": "de"}
	if german := paragraphHTML(document); !strings.Contains(german, `<summary lang="en" id="n-0-image-summary" aria-labelledby="n-0-image-summary n-0-image">`) ||
		!strings.Contains(german, `<summary lang="en" id="n-0-image-more" aria-labelledby="n-0-image-more n-0-image">`) {
		t.Errorf("a German page's labels %s", german)
	}
}

// TestRelatexAltWritesTheSameDisclosures: a description from \relatexalt (provenance source_macro,
// decision 125 amendment 2) is written exactly as the sidecar's: the alt, the short description's
// disclosure and the details nested in it.
func TestRelatexAltWritesTheSameDisclosures(t *testing.T) {
	markup := func(provenance string) (string, string) {
		described := figure("figs/plot.pdf", "10")
		described.span["alt"], described.span["alt_provenance"] = "A plot.", provenance
		described.span["long_description"] = "The error falls."
		described.span["description_details"] = "Step 1 halves it."
		document := figurePaper(described)
		return imageHTML(document), paragraphHTML(document)
	}
	image, page := markup("source_macro")
	sidecarImage, sidecarPage := markup("reviewed")
	if image != sidecarImage || page != sidecarPage {
		t.Errorf("source_macro differs from the sidecar's markup:\n%s\n%s", page, sidecarPage)
	}
	if !strings.Contains(page, `<details class="figure-details"><summary id="n-0-image-more" aria-labelledby="n-0-image-more n-0-image">More about this figure</summary><p>Step 1 halves it.</p></details></details>`) {
		t.Errorf("details %s", page)
	}
}

// TestImageInACaptionedFloatIsNamedByItsCaption: an undescribed image inside a captioned float
// takes the caption's label as its alt and takes it as its label.
func TestImageInACaptionedFloatIsNamedByItsCaption(t *testing.T) {
	document := figurePaper(figure("figs/plot.pdf", "10"))
	nodes := fetchMap(document, "nodes")
	asMap(nodes["n-0"])["type"] = "paragraph"
	caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"cap-text"}}
	nodes["cap"] = caption
	nodes["cap-text"] = map[string]any{"id": "cap-text", "type": "paragraph", "children": []any{},
		"content": []any{map[string]any{"type": "text", "text": "Figure 3: A plot."}}}
	nodes["f"] = map[string]any{"id": "f", "type": "figure_float", "children": []any{"cap", "n-0"}}
	displayed, _ := figures.Plan("../../..", document)
	p := testPaper(document, nodes)
	p.figures = displayed
	page := p.RenderNode("f")
	for _, want := range []string{`alt="Figure 3"`, ` data-undescribed="true"`,
		`<figcaption id="cap" data-structure="float_caption">`} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in %s", want, page)
		}
	}
	// The figcaption names the figure natively: nothing points at the caption again (decision 183).
	for _, unwanted := range []string{"aria-describedby", "aria-labelledby"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("%s repeats the caption: %s", unwanted, page)
		}
	}
}

func TestAdjacentDescriptionsIdentifyBothPictures(t *testing.T) {
	a, b := figure("figs/one.pdf", "10"), figure("figs/two.pdf", "11")
	a.span["alt"], a.span["long_description"], a.span["description_details"] = "Plot", "Falls", "One step"
	b.span["alt"], b.span["long_description"], b.span["description_details"] = "Plot", "Rises", "Two steps"
	doc := figurePaper(a, b)
	nodes := fetchMap(doc, "nodes")
	first := asMap(nodes["n-0"])
	first["content"] = append(fetchList(first, "content"), fetchList(asMap(nodes["n-1"]), "content")[0])
	delete(nodes, "n-1")
	doc["block_order"] = []any{"n-0"}
	page := paragraphHTML(doc)
	for _, want := range []string{
		`aria-labelledby="n-0-image-summary n-0-image">Description of the figure (1 of 2)</summary><p id="n-0-image-description">Falls`,
		`aria-labelledby="n-0-image-more n-0-image">More about this figure (1 of 2)</summary><p>One step`,
		`aria-labelledby="n-1-image-summary n-1-image">Description of the figure (2 of 2)</summary><p id="n-1-image-description">Rises`,
		`aria-labelledby="n-1-image-more n-1-image">More about this figure (2 of 2)</summary><p>Two steps`,
	} {
		if strings.Count(page, want) != 1 {
			t.Errorf("expected one %q in %s", want, page)
		}
	}
}

func TestMultipleCaptionsNameOnlyTheirPictures(t *testing.T) {
	for _, order := range [][]any{
		{"ca", "n-0", "cb", "n-1"}, {"n-0", "ca", "n-1", "cb"}, {"n-0", "n-1", "ca", "cb"},
	} {
		doc := figurePaper(figure("a.pdf", "10"), figure("b.pdf", "11"))
		nodes := fetchMap(doc, "nodes")
		for _, id := range []string{"n-0", "n-1"} {
			asMap(nodes[id])["type"] = "paragraph"
		}
		for id, name := range map[string]string{"ca": "Figure 3", "cb": "Figure 4"} {
			nodes[id] = map[string]any{"type": "float_caption", "id": id, "children": []any{id + "-text"}}
			nodes[id+"-text"] = map[string]any{"type": "paragraph", "id": id + "-text", "children": []any{},
				"content": []any{map[string]any{"type": "text", "text": name + ": A comparison."}}}
		}
		nodes["f"] = map[string]any{"id": "f", "type": "figure_float", "children": order}
		p := testPaper(doc, nodes)
		p.figures, _ = figures.Plan("../../..", doc)
		page := p.RenderNode("f")
		if strings.Count(page, `data-undescribed="true"`) != 2 {
			t.Errorf("a caption cannot replace a description: %s", page)
		}
		if order[1] == "n-1" {
			if strings.Count(page, `alt="Undescribed image"`) != 2 {
				t.Errorf("assumed caption pairing: %s", page)
			}
		} else if strings.Count(page, `alt="Figure 3"`) != 1 || strings.Count(page, `alt="Figure 4"`) != 1 ||
			strings.Index(page, `alt="Figure 3"`) > strings.Index(page, `alt="Figure 4"`) {
			t.Errorf("wrong names for %v: %s", order, page)
		}
	}
}
