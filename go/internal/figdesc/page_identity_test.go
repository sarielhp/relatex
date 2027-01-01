package figdesc

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/media"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// threePagePDF is a small valid PDF whose three pages carry a filled square in a different place,
// so a render of one page differs from a render of another.
func threePagePDF(t *testing.T) []byte {
	t.Helper()
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 5 0 R 7 0 R] /Count 3 >>",
	}
	for page := range 3 {
		content := fmt.Sprintf("0 0 1 rg %d 20 40 40 re f", 10+page*50)
		pageObject := len(objects) + 1
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents %d 0 R >>", pageObject+1),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	var out strings.Builder
	out.WriteString("%PDF-1.7\n")
	offsets := []int{}
	for index, object := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", index+1, object)
	}
	start := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return []byte(out.String())
}

// pageDocument is a document whose one asset is a three-page PDF, its three pages included in
// reading order as views of the same file (as Ipe views are).
func pageDocument(t *testing.T) map[string]any {
	t.Helper()
	pdf := threePagePDF(t)
	original := mediamodel.Encoded(pdf, "application/pdf")
	sha := original["sha256"].(string)
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha, "metadata": map[string]any{},
		"placements": map[string]any{}, "representations": map[string]any{"original": original}}
	nodes, order := map[string]any{}, []any{}
	for page := int64(1); page <= 3; page++ {
		size := geometry.BPToSP(200)
		placement := media.Placement(map[string]any{"page": page, "pagebox": "cropbox", "natural_width": size, "natural_height": size},
			map[string]any{"width": size, "height": size, "viewport": []any{0.0, 0.0, 200.0, 200.0}, "clip": false}, []any{})
		id := placement["id"].(string)
		asset["placements"].(map[string]any)[id] = placement
		display := mediamodel.Encoded([]byte(fmt.Sprintf(
			`<svg xmlns="http://www.w3.org/2000/svg"><rect x="%d" y="0" width="10" height="10"/></svg>`, page)), "image/svg+xml")
		display["placement"] = id
		asset["representations"].(map[string]any)["display:"+id] = display
		block := fmt.Sprintf("p%d", page)
		nodes[block] = map[string]any{"id": block, "type": "paragraph", "content": []any{map[string]any{"type": "image",
			"id": fmt.Sprintf("i%d", page), "asset": sha, "source": "figures/views.pdf", "placement": placement}}}
		order = append(order, block)
	}
	return map[string]any{"language": map[string]any{"tag": "en"}, "assets": map[string]any{"items": map[string]any{sha: asset}},
		"nodes": nodes, "block_order": order}
}

func TestFigureIdentityIncludesThePage(t *testing.T) {
	figures := Figures("../../..", pageDocument(t))
	if len(figures) != 3 {
		t.Fatalf("figures %+v", figures)
	}
	identities := map[string]bool{}
	for index, figure := range figures {
		if figure.Page != index+1 {
			t.Errorf("%s on page %d, want %d", figure.Key, figure.Page, index+1)
		}
		identities[figure.Identity()] = true
	}
	if len(identities) != 3 {
		t.Errorf("views share an identity: %v", identities)
	}
	if figures[0].Identity() != figures[0].SHA256 {
		t.Errorf("a whole first page is not the file's hash: %q vs %q", figures[0].Identity(), figures[0].SHA256)
	}
	if figures[1].Identity() != figures[1].SHA256+"#p2" {
		t.Errorf("second page identity %q", figures[1].Identity())
	}
}

func TestBySHAKeepsTheDraftOfAnotherPageOut(t *testing.T) {
	figures := Figures("../../..", pageDocument(t))
	first := &Entry{Key: figures[0].Key, Alt: "page one", Provenance: Model, View: "whole"}
	first.SHA256 = figures[0].Identity()
	sidecar := &Sidecar{Entries: map[string]*Entry{first.Key: first}}
	if other := sidecar.BySHA(figures[0].Identity(), figures[1].Key, nil); other != first {
		t.Errorf("the same page's draft was not reused: %+v", other)
	}
	if other := sidecar.BySHA(figures[1].Identity(), figures[1].Key, nil); other != nil {
		t.Errorf("page 1's draft was reused for page 2: %+v", other)
	}
}

func TestFigureIdentityIncludesTheCropBox(t *testing.T) {
	size := geometry.BPToSP(200)
	placement := media.Placement(map[string]any{"page": int64(1), "pagebox": "cropbox", "natural_width": size, "natural_height": size},
		map[string]any{"width": size, "height": size, "viewport": []any{0.0, 0.0, 100.0, 200.0}, "clip": false}, []any{})
	page, box, pageBox := figurePage(map[string]any{"placement": placement})
	if page != 1 || len(box) != 4 || pageBox != "cropbox" {
		t.Fatalf("page %d box %v in %q", page, box, pageBox)
	}
	figure := &Figure{SHA256: "abc", Page: page, Box: box, PageBox: pageBox}
	for _, page := range []int{1, 2, 3} {
		figure.Page = page
		figure.Box[2] = 100
		want := fmt.Sprintf("abc#p%d#sp1:cropbox:0:0:%d:%d", page, geometry.BPToSP(100), geometry.BPToSP(200))
		if got := figure.Identity(); got != want {
			t.Fatalf("page %d identity %q, want %q", page, got, want)
		}
		figure.Box[2] += 0.0001
		if figure.Identity() == want {
			t.Fatalf("nearby crops on page %d share a key", page)
		}
	}
}

// A draft applies only to the viewport it describes. An old, unqualified draft
// on a cropped placement needs redrafting; the sidecar's human review survives.
func TestFirstPageDraftBelongsToItsCrop(t *testing.T) {
	left := &Figure{Key: "left", IDs: []string{"i1"}, SHA256: "abc", Page: 1, PageBox: "cropbox", Box: []float64{0, 0, 100, 200}}
	right := &Figure{Key: "right", IDs: []string{"i2"}, SHA256: "abc", Page: 1, PageBox: "cropbox", Box: []float64{100, 0, 200, 200}}
	draft := &Entry{Key: "left", SHA256: left.Identity(), Alt: "Left panel", Provenance: Model}
	sidecar := &Sidecar{Entries: map[string]*Entry{"left": draft}}
	if sidecar.BySHA(right.Identity(), "right", nil) != nil {
		t.Error("right panel reused left panel's draft")
	}
	summary, alts := ComputeApplications([]*Figure{left, right}, sidecar)
	if len(summary.Stale) != 0 || len(alts) != 1 || alts["i1"].Alt != draft.Alt {
		t.Errorf("qualified draft should apply to its crop: %+v, %+v", summary, alts)
	}
	draft.SHA256 = "abc"
	whole := &Figure{Key: "whole", SHA256: "abc", Page: 1}
	ambiguous := sidecar.LegacyCropDrafts([]*Figure{whole, left, right})
	if sidecar.BySHA(whole.Identity(), whole.Key, ambiguous) != nil {
		t.Error("whole page reused an unqualified draft of a cropped panel")
	}
	summary, alts = ComputeApplications([]*Figure{left}, sidecar)
	if len(summary.Stale) != 1 || len(alts) != 0 {
		t.Errorf("legacy unqualified draft applied to a crop: %+v", summary)
	}
	draft.Provenance = Reviewed
	summary, alts = ComputeApplications([]*Figure{left}, sidecar)
	if len(summary.Stale) != 1 || alts["i1"].Alt != draft.Alt {
		t.Errorf("legacy review needs both its text and a stale notice: %+v", summary)
	}
}

func TestLegacyWholePageSidecarNeedsPlacementEvidence(t *testing.T) {
	const original = "# Keep this note.\n[figs.whole]\nalt = 'Full diagram'\nprovenance = 'model'\nsha256 = 'abc'\n"
	sidecar, err := Parse(original)
	if err != nil {
		t.Fatal(err)
	}
	whole := &Figure{Key: "whole", IDs: []string{"i"}, SHA256: "abc", Page: 1}
	summary, alts := ComputeApplications([]*Figure{whole}, sidecar)
	if len(summary.Stale) != 1 || len(alts) != 0 || string(sidecar.Bytes()) != original {
		t.Fatalf("unverified legacy draft: %+v, %v, %s", summary, alts, sidecar.Bytes())
	}
	crop := &Figure{Key: "crop", SHA256: "abc", Page: 1, Box: []float64{0, 0, 1, 1}}
	blocked := sidecar.LegacyCropDrafts([]*Figure{whole, crop})
	if sidecar.BySHA("abc", "another", blocked) != nil {
		t.Error("current whole placement treated as historical evidence")
	}
	if _, err := sidecar.Accept("whole", "2026-12-02"); err != nil {
		t.Fatal(err)
	}
	summary, alts = ComputeApplications([]*Figure{whole}, sidecar)
	if len(summary.Stale) != 1 || alts["i"].Alt != "Full diagram" {
		t.Fatalf("author confirmation lost: %+v, %v", summary, alts)
	}
}

func TestSmallTrimIsNotAWholePage(t *testing.T) {
	p := PlacementMeta{Page: 1, PageBox: "cropbox", SourceBoxBP: []float64{0, 0, 100, 100}, ViewportBP: []float64{0, 0, 100, 99.995}}
	_, box, _ := figurePageFromMeta(&p)
	if len(box) != 4 {
		t.Fatal("0.005 bp trim lost")
	}
	p.ViewportBP[3] = 100 + 1e-10
	if _, box, _ = figurePageFromMeta(&p); box != nil {
		t.Fatal("sub-sp roundoff on a whole page created a crop")
	}
}

func TestLegacyRoundedLaterPageCropStaysStale(t *testing.T) {
	const old = "[figs.panel]\nalt = 'Old panel'\nprovenance = 'model'\nsha256 = 'abc#p2#bcropbox:0:0:100:200'\n"
	s, err := Parse(old)
	if err != nil {
		t.Fatal(err)
	}
	f := &Figure{Key: "panel", IDs: []string{"i"}, Page: 2, SHA256: "abc", PageBox: "cropbox", Box: []float64{0, 0, 100, 200}}
	for _, edge := range []float64{100, 100.0001} {
		f.Box[2] = edge
		summary, alts := ComputeApplications([]*Figure{f}, s)
		if len(summary.Stale) != 1 || len(alts) != 0 || string(s.Bytes()) != old || s.BySHA(f.Identity(), "other", nil) != nil {
			t.Fatalf("rounded draft accepted or modified for %v: %+v", edge, summary)
		}
	}
}

func TestWholePageBoxIdentity(t *testing.T) {
	for _, page := range []int{1, 2} {
		f := &Figure{SHA256: "abc", Page: page}
		implicit := f.Identity()
		f.PageBox = "cropbox"
		if f.Identity() != implicit {
			t.Fatal("explicit default changed whole-page identity")
		}
		f.PageBox = "mediabox"
		if f.Identity() == implicit {
			t.Errorf("whole media and crop boxes share page %d identity", page)
		}
	}
}

func TestRemovingCropDoesNotVerifyLegacyReview(t *testing.T) {
	sidecar, err := Parse("[figs.panel]\nalt = 'Left panel'\nprovenance = 'model'\nsha256 = 'abc'\n")
	if err != nil {
		t.Fatal(err)
	}
	f := &Figure{Key: "panel", IDs: []string{"i"}, SHA256: "abc", Page: 1, Box: []float64{0, 0, 10, 10}}
	if _, err := sidecar.Accept(f.Key, "2026-12-02"); err != nil {
		t.Fatal(err)
	}
	f.Box = nil
	figures := []*Figure{f}
	summary, alts := ComputeApplications(figures, sidecar)
	if len(summary.Stale) != 1 || alts["i"].Alt != "Left panel" || sidecar.BySHA(f.Identity(), "renamed", sidecar.LegacyCropDrafts(figures)) != nil {
		t.Fatal("removing the crop verified its legacy review for a whole page")
	}
}

func TestFigureIdentityIncludesRotation(t *testing.T) {
	for _, figure := range []*Figure{
		{SHA256: "abc"},
		{SHA256: "abc", Page: 2, Box: []float64{4, 5, 10, 12}},
	} {
		original := figure.Identity()
		entry := &Entry{Key: "earlier", SHA256: original, View: "whole", Alt: "The arrow points right.", Provenance: Model}
		s := &Sidecar{Entries: map[string]*Entry{entry.Key: entry}}
		for turns := 1; turns <= 3; turns++ {
			figure.Turns = turns
			if fields, _, stale := figure.ReviewText(entry); !stale || fields.Alt != "" || s.BySHA(figure.Identity(), "new", nil) != nil {
				t.Fatalf("applied an earlier direction to turn %d: %+v", turns, fields)
			}
			entry.SHA256 = figure.Identity()
			if fields, _, stale := figure.ReviewText(entry); stale || fields.Alt != entry.Alt {
				t.Errorf("lost matching turn %d", turns)
			}
		}
		figure.Turns = 0
		if figure.Identity() != original || entry.Matches(original) {
			t.Fatal("a return to the original view retained the rotated approval")
		}
	}
}

// A drawn picture cut without the text around it keeps the description written for its cut of the page as printed.
func TestADrawnPictureIsKnownByItsPrintedCut(t *testing.T) {
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "metadata": map[string]any{},
		"representations": map[string]any{"original": map[string]any{"sha256": "cut"}}}
	document := map[string]any{"assets": map[string]any{"items": map[string]any{"cut": asset}}}
	span := map[string]any{"asset": "cut"}
	if got := originalDigest(document, span, "shown"); got != "cut" {
		t.Errorf("an unchanged cut is %q", got)
	}
	asset["metadata"] = map[string]any{mediamodel.PrintedCut: "printed"}
	if got := originalDigest(document, span, "shown"); got != "printed" {
		t.Errorf("a cut without its neighbours is %q, not its printed cut", got)
	}
}
