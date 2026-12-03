package alttext

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/media"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// pagePDF is a small valid PDF whose three pages carry a filled square in a different place, so a
// render of one page differs from a render of another.
func pagePDF(t *testing.T) []byte {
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
	var data strings.Builder
	data.WriteString("%PDF-1.7\n")
	offsets := []int{}
	for index, object := range objects {
		offsets = append(offsets, data.Len())
		data.WriteString(fmt.Sprintf("%d 0 obj\n%s\nendobj\n", index+1, object))
	}
	start := data.Len()
	data.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objects)+1))
	for _, offset := range offsets {
		data.WriteString(fmt.Sprintf("%010d 00000 n \n", offset))
	}
	data.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start))
	return []byte(data.String())
}

// pageFigureDocument is a document whose one asset is a three-page PDF, its three pages included in
// reading order as views of the same file (as Ipe views are).
func pageFigureDocument(t *testing.T) map[string]any {
	t.Helper()
	whole := []any{0.0, 0.0, 200.0, 200.0}
	return pdfViewsDocument(t, []pdfView{{1, whole}, {2, whole}, {3, whole}})
}

type pdfView struct {
	page     int64
	viewport []any
}

func pdfViewsDocument(t *testing.T, views []pdfView) map[string]any {
	t.Helper()
	original := mediamodel.Encoded(pagePDF(t), "application/pdf")
	sha := original["sha256"].(string)
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha, "metadata": map[string]any{},
		"placements": map[string]any{}, "representations": map[string]any{"original": original}}
	nodes, order := map[string]any{}, []any{}
	for index, view := range views {
		size := geometry.BPToSP(200)
		placement := media.Placement(map[string]any{"page": view.page, "pagebox": "cropbox", "natural_width": size, "natural_height": size},
			map[string]any{"width": size, "height": size, "viewport": view.viewport, "clip": false}, []any{})
		id := placement["id"].(string)
		asset["placements"].(map[string]any)[id] = placement
		display := mediamodel.Encoded([]byte(fmt.Sprintf(
			`<svg xmlns="http://www.w3.org/2000/svg"><rect x="%d" y="0" width="10" height="10"/></svg>`, index+1)), "image/svg+xml")
		display["placement"] = id
		asset["representations"].(map[string]any)["display:"+id] = display
		block := fmt.Sprintf("p%d", index+1)
		nodes[block] = map[string]any{"id": block, "type": "paragraph", "content": []any{map[string]any{"type": "image",
			"id": fmt.Sprintf("i%d", index+1), "asset": sha, "source": "figures/views.pdf", "placement": placement}}}
		order = append(order, block)
	}
	return map[string]any{"language": map[string]any{"tag": "en"}, "assets": map[string]any{"items": map[string]any{sha: asset}},
		"nodes": nodes, "block_order": order}
}

func TestWriteImageRendersTheFiguresOwnPage(t *testing.T) {
	tool := command.Resolve("pdftocairo")
	if tool == "" {
		t.Skip("pdftocairo not installed")
	}
	document := pageFigureDocument(t)
	figures := figdesc.Figures("../../..", document)
	first, _, err := writeImage(document, figures[0], t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second, mime, err := writeImage(document, figures[1], t.TempDir())
	if err != nil || mime != "image/png" {
		t.Fatalf("page 2: %q %v", mime, err)
	}
	data, _ := figures[1].Image(document)
	directory := t.TempDir()
	pdf, target := filepath.Join(directory, "views.pdf"), filepath.Join(directory, "figure")
	if err = os.WriteFile(pdf, data, 0o600); err != nil {
		t.Fatal(err)
	}
	direct := exec.Command(tool, "-png", "-singlefile", "-r", "200", "-f", "2", "-l", "2", pdf, target)
	output, runErr := direct.CombinedOutput()
	if runErr != nil {
		t.Fatalf("pdftocairo page 2: %v: %s", runErr, output)
	}
	want, err := os.ReadFile(target + ".png")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("page 2 was not rendered from page 2 (%d bytes, want %d)", len(got), len(want))
	}
	firstPNG, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(firstPNG, got) {
		t.Errorf("pages 1 and 2 rendered the same picture")
	}
}

// A full-width includegraphics can have a poster-sized source PDF (papers3/0707).
// The picture handed to the describer must fit even when the placement selects an offset view.
func TestWriteImageBoundsLargePDFViews(t *testing.T) {
	if command.Resolve("pdftocairo") == "" {
		t.Skip("pdftocairo not installed")
	}
	original := mediamodel.Encoded(cropPDF(1800, 900), "application/pdf")
	sha := original["sha256"].(string)
	display := mediamodel.Encoded([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "image/svg+xml")
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha,
		"representations": map[string]any{"original": original, "html": display}}
	span := map[string]any{"type": "image", "id": "image", "asset": sha, "source": "large.pdf"}
	document := map[string]any{"assets": map[string]any{"items": map[string]any{sha: asset}}, "block_order": []any{"p"},
		"nodes": map[string]any{"p": map[string]any{"type": "paragraph", "content": []any{span}}}}
	figures := figdesc.Figures("../../..", document)
	if len(figures) != 1 || figures[0].Key != "large" {
		t.Fatalf("draft candidates: %v", figures)
	}
	for _, tc := range []struct {
		name         string
		box          []float64
		blueX, blueY int // centre of the blue square at (170, 170) PDF points
	}{
		{"page", nil, 189, 811},
		{"offset view", []float64{100, 200, 1300, 800}, 117, 883},
	} {
		t.Run(tc.name, func(t *testing.T) {
			figure := *figures[0]
			figure.PageBox, figure.Box = "cropbox", tc.box
			path, mime, err := writeImage(document, &figure, t.TempDir())
			if err != nil || mime != "image/png" {
				t.Fatalf("draft image: %q, %v", mime, err)
			}
			picture := decodePNG(t, path)
			size := picture.Bounds().Size()
			if size.X != 2000 || size.Y != 1000 || !blue(picture.At(tc.blueX, tc.blueY)) {
				t.Errorf("got %v, want 2000×1000 with blue at (%d,%d)", size, tc.blueX, tc.blueY)
			}
		})
	}
}

// croppedFigureDocument is a document whose one figure is a view of the second page of the same
// three-page PDF: the placement's viewport covers the part of the page the figure shows.
func croppedFigureDocument(t *testing.T) map[string]any {
	t.Helper()
	original := mediamodel.Encoded(pagePDF(t), "application/pdf")
	sha := original["sha256"].(string)
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha, "metadata": map[string]any{},
		"placements": map[string]any{}, "representations": map[string]any{"original": original}}
	size := geometry.BPToSP(200)
	placement := media.Placement(map[string]any{"page": int64(2), "pagebox": "cropbox", "natural_width": size, "natural_height": size},
		map[string]any{"width": size, "height": size, "viewport": []any{24.0, 0.0, 120.0, 96.0}, "clip": false}, []any{})
	id := placement["id"].(string)
	asset["placements"].(map[string]any)[id] = placement
	display := mediamodel.Encoded([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect x="2" y="0" width="10" height="10"/></svg>`), "image/svg+xml")
	display["placement"] = id
	asset["representations"].(map[string]any)["display:"+id] = display
	nodes := map[string]any{"p": map[string]any{"id": "p", "type": "paragraph", "content": []any{map[string]any{"type": "image",
		"id": "i", "asset": sha, "source": "figures/views.pdf", "placement": placement}}}}
	return map[string]any{"language": map[string]any{"tag": "en"}, "assets": map[string]any{"items": map[string]any{sha: asset}},
		"nodes": nodes, "block_order": []any{"p"}}
}

// A view is rendered from its own page and cropped to the placement's box, not the whole page.
func TestWriteImageCropsAViewOfItsPage(t *testing.T) {
	tool := command.Resolve("pdftocairo")
	if tool == "" {
		t.Skip("pdftocairo not installed")
	}
	document := croppedFigureDocument(t)
	figures := figdesc.Figures("../../..", document)
	if len(figures) != 1 || figures[0].Page != 2 || len(figures[0].Box) != 4 {
		t.Fatalf("figures %+v", figures)
	}
	got, mime, err := writeImage(document, figures[0], t.TempDir())
	if err != nil || mime != "image/png" {
		t.Fatalf("view: %q %v", mime, err)
	}
	file, err := os.Open(got)
	if err != nil {
		t.Fatal(err)
	}
	config, err := png.DecodeConfig(file)
	_ = file.Close()
	if err != nil || config.Width != 266 || config.Height != 267 {
		t.Errorf("crop %dx%d (%v), want 266x267 (96 bp at 200 dpi)", config.Width, config.Height, err)
	}
	data, _ := figures[0].Image(document)
	directory := t.TempDir()
	pdf, target := filepath.Join(directory, "views.pdf"), filepath.Join(directory, "figure")
	if err = os.WriteFile(pdf, data, 0o600); err != nil {
		t.Fatal(err)
	}
	direct := exec.Command(tool, "-png", "-singlefile", "-r", "200", "-f", "2", "-l", "2", "-cropbox",
		"-x", "67", "-y", "289", "-W", "266", "-H", "267", pdf, target)
	output, runErr := direct.CombinedOutput()
	if runErr != nil {
		t.Fatalf("pdftocairo crop of page 2: %v: %s", runErr, output)
	}
	want, err := os.ReadFile(target + ".png")
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rendered, want) {
		t.Errorf("the view was not cropped from page 2 (%d bytes, want %d)", len(rendered), len(want))
	}
}

func TestCropPixelsMapsPointsToRenderPixels(t *testing.T) {
	x, y, width, height := cropPixels([]float64{0, 0, 100, 200}, 200)
	if x != 0 || y != 0 || width != 278 || height != 556 {
		t.Errorf("crop %d,%d %dx%d, want 0,0 278x556", x, y, width, height)
	}
}

// A whole page renders in its crop box (decision 123 amendment 3: the media box may hold leftovers
// the paper never prints), uncut; only a view is cropped, and then from the box the geometry was
// measured in.
func TestRasterArgsCropOnlyAView(t *testing.T) {
	whole := rasterArgs(&figdesc.Figure{Page: 2, PageBox: "cropbox"}, "in.pdf", "out")
	if !slices.Contains(whole, "-cropbox") || slices.Contains(whole, "-x") {
		t.Errorf("a whole page is not its crop box: %v", whole)
	}
	if unnamed := rasterArgs(&figdesc.Figure{Page: 1}, "in.pdf", "out"); !slices.Contains(unnamed, "-cropbox") {
		t.Errorf("a whole page with no box named (graphicx's default, the crop box): %v", unnamed)
	}
	if named := rasterArgs(&figdesc.Figure{Page: 1, PageBox: "mediabox"}, "in.pdf", "out"); slices.Contains(named, "-cropbox") {
		t.Errorf("a media-box page rendered in its crop box: %v", named)
	}
	view := rasterArgs(&figdesc.Figure{Page: 2, PageBox: "cropbox", Box: []float64{0, 0, 100, 200}}, "in.pdf", "out")
	for _, flag := range []string{"-cropbox", "-x", "-y", "-W", "-H"} {
		if !slices.Contains(view, flag) {
			t.Errorf("a view lacks %s: %v", flag, view)
		}
	}
	media := rasterArgs(&figdesc.Figure{Page: 2, PageBox: "mediabox", Box: []float64{0, 0, 100, 200}}, "in.pdf", "out")
	if slices.Contains(media, "-cropbox") {
		t.Errorf("a media-box view selected the crop box: %v", media)
	}
	trim := rasterArgs(&figdesc.Figure{Page: 2, PageBox: "trimbox", Box: []float64{0, 0, 100, 200}}, "in.pdf", "out")
	if slices.Contains(trim, "-x") {
		t.Errorf("a trim-box view was cropped in another box: %v", trim)
	}
}

func TestDrafterDraftsEachViewAndRedraftsCopiedDrafts(t *testing.T) {
	script, count := stub(t, `echo "drafted $RELATEX_FIGURE_NAME"`)
	document := pageFigureDocument(t)
	figures := figdesc.Figures("../../..", document)
	if len(figures) != 3 {
		t.Fatalf("figures %+v", figures)
	}
	// A sidecar as drafting before decision 123 left it: page 1's draft, copied to the other views.
	var sidecarText strings.Builder
	for _, figure := range figures {
		sidecarText.WriteString(fmt.Sprintf("[figs.%s]\nalt = \"first view\"\nsha256 = \"%s\"\nprovenance = \"model\"\n\n",
			figure.Key, figures[0].SHA256))
	}
	path := filepath.Join(t.TempDir(), figdesc.FileName)
	if err := authordir.Ensure(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(sidecarText.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	sidecar, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	drafter := &Drafter{Command: shellCommand(t, script), Model: "stub", Timeout: 10 * time.Second, Today: "2026-11-11"}
	outcome, err := drafter.Run(document, sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if len(outcome.Cached) != 0 || len(outcome.Drafted) != 3 || len(outcome.Reused) != 0 || runs(t, count) != 3 {
		t.Fatalf("first run %+v, %d runs", outcome, runs(t, count))
	}
	if entry := sidecar.Entries[figures[1].Key]; entry == nil || entry.SHA256 != figures[1].Identity() {
		t.Errorf("page 2's draft: %+v", entry)
	}
	outcome, err = drafter.Run(document, sidecar)
	if err != nil || len(outcome.Cached) != 3 || len(outcome.Drafted) != 0 || runs(t, count) != 3 {
		t.Errorf("second run %+v, %d runs", outcome, runs(t, count))
	}
}

func TestDrafterPreservesReviewedCropAndRedraftsLegacyModelText(t *testing.T) {
	document := pdfViewsDocument(t, []pdfView{
		{1, []any{0.0, 0.0, 200.0, 200.0}},
		{1, []any{0.0, 0.0, 100.0, 200.0}},
		{1, []any{100.0, 0.0, 200.0, 200.0}},
	})
	figs := figdesc.Figures("../../..", document)
	if len(figs) != 3 {
		t.Fatalf("got %d views", len(figs))
	}
	sha := figs[0].SHA256
	reviewed := fmt.Sprintf("# Reviewed by the author.\n[figs.%s]\nalt = 'Left panel'\nprovenance = 'reviewed'\nsha256 = '%s'\n", figs[1].Key, sha)
	model := fmt.Sprintf("\n[figs.%s]\nalt = 'Old panel'\nprovenance = 'model'\nsha256 = '%s'\n", figs[2].Key, sha)
	path := filepath.Join(t.TempDir(), figdesc.FileName)
	if err := authordir.Ensure(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(reviewed+model), 0o644); err != nil {
		t.Fatal(err)
	}
	sidecar, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	script, count := stub(t, `echo "drafted $RELATEX_FIGURE_NAME"`)
	d := Drafter{Command: shellCommand(t, script), Model: "stub", Timeout: 10 * time.Second}
	out, err := d.Run(document, sidecar)
	if err != nil || !slices.Equal(out.Drafted, []string{figs[0].Key, figs[2].Key}) || len(out.Reused) != 0 || runs(t, count) != 2 ||
		!slices.Equal(out.Stale, []string{figs[1].Key}) {
		t.Fatalf("first run %+v, %v", out, err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(saved, []byte(reviewed)) || sidecar.Entries[figs[2].Key].SHA256 != figs[2].Identity() {
		t.Fatalf("saved sidecar: %s, %v", saved, err)
	}
	out, err = d.Run(document, sidecar)
	if err != nil || len(out.Cached) != 2 || runs(t, count) != 2 {
		t.Fatalf("second run %+v, %v", out, err)
	}
}

func TestRemovingSoleCropDoesNotVerifyItsLegacyDraft(t *testing.T) {
	crop := figdesc.Figures("../../..", pdfViewsDocument(t, []pdfView{{1, []any{0.0, 0.0, 100.0, 200.0}}}))[0]
	whole := pdfViewsDocument(t, []pdfView{{1, []any{0.0, 0.0, 200.0, 200.0}}})
	f := figdesc.Figures("../../..", whole)[0]
	if crop.Key != f.Key || crop.SHA256 != f.Identity() {
		t.Fatal("test needs one stable key and a bare whole-page hash")
	}
	s, err := figdesc.Parse(fmt.Sprintf("[figs.%s]\nalt = 'Left panel'\nprovenance = 'model'\nsha256 = '%s'\n", crop.Key, crop.SHA256))
	if err != nil {
		t.Fatal(err)
	}
	s.Path = filepath.Join(t.TempDir(), figdesc.FileName)
	script, count := stub(t, `echo "Both panels"`)
	d := Drafter{Command: shellCommand(t, script), Timeout: 10 * time.Second}
	out, err := d.Run(whole, s)
	if err != nil || !slices.Equal(out.Drafted, []string{f.Key}) || s.Entries[f.Key].Alt != "Both panels" {
		t.Fatalf("redraft %+v, %v", out, err)
	}
	s, err = figdesc.Read(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	out, err = d.Run(whole, s)
	if err != nil || !slices.Equal(out.Cached, []string{f.Key}) || runs(t, count) != 1 {
		t.Fatalf("verified draft %+v, %v", out, err)
	}
}
