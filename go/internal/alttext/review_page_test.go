package alttext

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// pictureAsset is an asset whose displayed form is shown while its original is original: two
// assets sharing an original are one picture the author included twice.
func pictureAsset(original, shown []byte) map[string]any {
	source, display := mediamodel.Encoded(original, "image/png"), mediamodel.Encoded(shown, "image/png")
	return map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": source["sha256"],
		"representations": map[string]any{"original": source, "html": display}}
}

// pictureDocument is a document with three figures, two of them the same picture under two names:
// figs/disk.png and figs/disk-copy.png hold the same original, figs/plot.png other bytes.
func pictureDocument() map[string]any {
	first, second := pictureAsset(pngBytes, pngBytes), pictureAsset(pngBytes, append([]byte{}, append(pngBytes, 'o')...))
	plot := pictureAsset(append([]byte{}, append(pngBytes, '2')...), append([]byte{}, append(pngBytes, '2')...))
	image := func(asset, source string) map[string]any {
		return map[string]any{"type": "image", "asset": asset, "source": source, "width_sp": int64(10), "height_sp": int64(10)}
	}
	return map[string]any{
		"language":    map[string]any{"tag": "en"},
		"assets":      map[string]any{"items": map[string]any{"first": first, "second": second, "plot": plot}},
		"block_order": []any{"p1", "p2", "p3"},
		"nodes": map[string]any{
			"p1": map[string]any{"id": "p1", "type": "paragraph", "children": []any{}, "content": []any{
				image("first", "figures/disk.png")}},
			"p2": map[string]any{"id": "p2", "type": "paragraph", "children": []any{}, "content": []any{
				image("second", "figures/disk-copy.png")}},
			"p3": map[string]any{"id": "p3", "type": "paragraph", "children": []any{}, "content": []any{
				image("plot", "figures/plot.png")}},
		},
	}
}

// The page is a local tool for a book's figures: its pictures load as they are scrolled to, its top
// says how many figures are in each state and jumps to the first, and two names for one picture get
// one decision form instead of a second copy of it.
func TestReviewPageJumpsAndSharesOneFormPerPicture(t *testing.T) {
	figures := figdesc.Figures("../../..", pictureDocument())
	if len(figures) != 3 {
		t.Fatalf("figures %+v", figures)
	}
	page := ReviewPage(figures, &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{}})
	if images := strings.Count(page, " loading=\"lazy\" decoding=\"async\">"); images != len(figures) {
		t.Errorf("%d lazy images for %d figures", images, len(figures))
	}
	for _, want := range []string{`<nav class="jump">`, `href="#fig-disk">3 without a description</a>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Count(page, `id="save-review"`) != 1 || strings.Count(page, `href="#save-review"`) != 2 {
		t.Error("each form needs a jump to the same save button")
	}
	if forms := strings.Count(page, `<fieldset class="decision"`); forms != 2 {
		t.Errorf("%d decision forms for 3 figures, one a second name for another's picture", forms)
	}
	for _, want := range []string{`<input type="hidden" autocomplete="off" class="group-key" value="disk-copy">`,
		`Same picture as <a href="#fig-disk">disk</a>`, "covered(f).forEach", "<strong>disk, disk-copy</strong>"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}

func TestReviewPageIncludesEachPlacementInSharedDecisions(t *testing.T) {
	doc := pictureDocument()
	for _, id := range []string{"p1", "p2", "p3"} {
		span(doc, id)["id"] = "figure-" + id
	}
	figures := figdesc.Figures("../../..", doc)
	page := ReviewPage(figures, &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{}})
	for _, f := range figures {
		if id := ReviewID(f, nil); id == "" || !strings.Contains(page, `id="fig-`+f.Key+`" data-review-id="`+id+`"`) {
			t.Errorf("missing review context for %s", f.Key)
		}
	}
}

// Two names for one picture keep two forms when they show different texts, or the same text in
// different states (a draft and the author's text: "Tick every draft" and import treat them apart).
func TestReviewPageKeepsFormsForDifferentTextsOrStates(t *testing.T) {
	figures := figdesc.Figures("../../..", pictureDocument())
	for name, entries := range map[string]map[string]*figdesc.Entry{
		"different text": {
			"disk":      {Key: "disk", Alt: "A disk.", Provenance: figdesc.Model},
			"disk-copy": {Key: "disk-copy", Alt: "Another disk.", Provenance: figdesc.Model}},
		"different completed provenance": {
			"disk":      {Key: "disk", Alt: "A disk.", Provenance: figdesc.Author},
			"disk-copy": {Key: "disk-copy", Alt: "A disk.", Provenance: figdesc.Reviewed}},
		"different state": {
			"disk":      {Key: "disk", Alt: "A disk.", Provenance: figdesc.Model},
			"disk-copy": {Key: "disk-copy", Alt: "A disk.", Provenance: figdesc.Author}},
	} {
		page := ReviewPage(figures, &figdesc.Sidecar{Entries: entries})
		if forms := strings.Count(page, `<fieldset class="decision"`); forms != 3 {
			t.Errorf("%s: %d decision forms for 3 figures", name, forms)
		}
		for _, unwanted := range []string{"Same picture as", `class="group-key"`} {
			if strings.Contains(page, unwanted) {
				t.Errorf("%s: the page has %q", name, unwanted)
			}
		}
	}
}

func TestReviewExplainsUnverifiedFigureViews(t *testing.T) {
	figure := &figdesc.Figure{Key: "plot", File: "figs/plot.svg", SHA256: "same", Page: 2}
	for _, tc := range []struct {
		hash, view, origin, reason, action string
	}{
		{"same", "", figdesc.Model, "original page or crop unknown", "draft withheld"},
		{"same", "whole", figdesc.Model, "recorded page or crop does not match", "draft withheld"},
		{"same#p1", "", figdesc.Reviewed, "recorded page or crop does not match", "description retained for review"},
		{"other", "", figdesc.Model, "earlier version", "draft withheld"},
		{"same#p2", "", figdesc.Reviewed, "reviewed", "done"},
	} {
		entry := &figdesc.Entry{Key: "plot", Alt: "Trend", SHA256: tc.hash, View: tc.view, Provenance: tc.origin}
		page := ReviewPage([]*figdesc.Figure{figure}, &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{"plot": entry}})
		if strings.Contains(page, `<fieldset class="decision"`) != (tc.hash == figure.Identity()) {
			t.Errorf("unexpected decision form for %+v", tc)
		}
		if !strings.Contains(page, tc.reason) || !strings.Contains(page, tc.action) {
			t.Errorf("missing %q or %q for %+v", tc.reason, tc.action, tc)
		}
	}
}

func TestProductReviewOnlyOffersVerifiedPictures(t *testing.T) {
	directory := t.TempDir()
	product := filepath.Join(directory, "selected #1")
	for _, dir := range []string{directory, product} {
		if err := os.MkdirAll(filepath.Join(dir, "figs"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put := func(dir, name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "figs", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The first picture is missing, but a decoy with its name is beside the
	// review page. Only the second, a derivative of the first, is intact.
	put(directory, "disk.png", pngBytes)
	put(product, "disk-copy.png", append(slices.Clone(pngBytes), 'o'))
	put(product, "plot.png", pngBytes)
	figures := figdesc.Figures("../../..", pictureDocument())
	page, unavailable := ProductReviewPage(figures, &figdesc.Sidecar{}, product, directory)
	if !slices.Equal(unavailable, []string{"disk", "plot"}) {
		t.Fatalf("unexpected unavailable figures %v", unavailable)
	}
	if strings.Count(page, "<img ") != 1 || !strings.Contains(page, `src="selected%20%231/figs/disk-copy.png"`) {
		t.Fatal("expected just the verified derivative in the selected product")
	}
	if strings.Count(page, `<fieldset class="decision"`) != 1 || !strings.Contains(page, `data-key="disk-copy"`) ||
		strings.Contains(page, `class="group-key"`) || strings.Count(page, "Picture missing or different") != 2 {
		t.Fatal("unavailable images must be flagged and excluded from individual and shared decisions")
	}
}

func TestReviewDistinctContextsAndDottedKey(t *testing.T) {
	for _, change := range []func(*figdesc.Figure){
		func(f *figdesc.Figure) { f.Caption = "After treatment." },
		func(f *figdesc.Figure) { f.Context = "The other use." },
		func(f *figdesc.Figure) { f.Panel = figdesc.Panel{Index: 2, Count: 2, Subcaption: "(b) After"} },
	} {
		figures := figdesc.Figures("../../..", pictureDocument())
		figures[0].Key = "disk.v2"
		change(figures[1])
		page := ReviewPage(figures, &figdesc.Sidecar{})
		if strings.Contains(page, `class="group-key"`) || strings.Count(page, `class="decision"`) != 3 {
			t.Error("merged forms for different contexts")
		}
		if !strings.Contains(page, `[figs.&#34;disk.v2&#34;]`) {
			t.Error("invalid instructions for dotted key")
		}
	}
}

func TestReviewMakesLaterUseEditable(t *testing.T) {
	for _, provenance := range []string{figdesc.Source, figdesc.SourceMacro} {
		for _, first := range []bool{true, false} {
			doc := figureDocument()
			a, b := span(doc, "p2"), span(doc, "p5")
			b["asset"], b["source"] = a["asset"], a["source"]
			protected, other := a, b
			if !first {
				protected, other = b, a
			}
			protected["alt"], protected["alt_provenance"] = "Printed alternative.", provenance
			group := figdesc.Figures("../../..", doc)[0]
			page := ReviewPage([]*figdesc.Figure{group}, &figdesc.Sidecar{})
			if !strings.Contains(page, `class="decision"`) || !strings.Contains(page, "Printed alternative.") ||
				!strings.Contains(page, "Before the plot.") || !strings.Contains(page, "Figure 1: The disk.") {
				t.Errorf("missing decision or context for first=%v, provenance=%s", first, provenance)
			}
			rows := QualityReview{}.Rank(figdesc.Occurrences("../../..", doc), &figdesc.Sidecar{}).Rows
			if rows[0].Issue != "missing" || rows[0].ReviewID != ReviewID(group, nil) || rows[1].ReviewID == rows[0].ReviewID {
				t.Errorf("wrong review anchor for %s: %+v", other["id"], rows)
			}
		}
	}
}

func TestReviewBindsAllEditableUses(t *testing.T) {
	doc := figureDocument()
	a, b := span(doc, "p2"), span(doc, "p5")
	b["asset"], b["source"] = a["asset"], a["source"]
	group := func() *figdesc.Figure { return figdesc.Figures("../../..", doc)[0] }
	before := ReviewID(group(), nil)
	rows := QualityReview{}.Rank(figdesc.Occurrences("../../..", doc), &figdesc.Sidecar{}).Rows
	if before == "" || rows[0].ReviewID != before || rows[1].ReviewID == before {
		t.Fatal("ambiguous form link", rows)
	}
	b["id"] = "changed-use"
	if before == ReviewID(group(), nil) {
		t.Error("approval survived a changed second context")
	}
	b["id"] = "i2"
	delete(b, "asset")
	b["type"], b["text"] = "text", "No picture."
	if before == ReviewID(group(), nil) {
		t.Error("approval survived removal of the second use")
	}
}

func TestReviewSeparatesDistinctVerifiedDisplays(t *testing.T) {
	dir := t.TempDir()
	var figures []*figdesc.Figure
	for _, key := range []string{"red", "blue"} {
		filename := key + ".svg"
		path := filepath.Join(dir, filename)
		svg := `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><circle cx="10" cy="10" r="8" fill="` + key + `"/></svg>`
		if err := os.WriteFile(path, []byte(svg), 0o600); err != nil {
			t.Fatal(err)
		}
		figures = append(figures, &figdesc.Figure{Key: key, File: filename, SHA256: "same-original", DisplaySHA256: command.FileDigest(path)})
	}
	page, unavailable := ProductReviewPage(figures, &figdesc.Sidecar{}, dir, dir)
	if len(unavailable) > 0 || strings.Count(page, `class="decision"`) != 2 || strings.Contains(page, `class="group-key"`) {
		t.Fatal("different displayed colors shared a decision")
	}
}
