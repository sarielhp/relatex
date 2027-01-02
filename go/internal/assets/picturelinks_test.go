package assets

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// wrapLinksIn runs the picture-link wrapping over one display SVG and reads it back.
func wrapLinksIn(t *testing.T, svg string, links []pictureCitationLink) string {
	t.Helper()
	root := parseREXML(svg)
	count := 0
	wrapLinkedChildren(root, links, &count, identityAffine)
	var out strings.Builder
	root.write(&out)
	return out.String()
}

func TestLinkedTextIsSplitAtTheAnnotation(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="60pt" height="20pt" viewBox="0 0 60 20">` +
		`<text font-size='10' y='15'><tspan x='2'>L</tspan><tspan x='7'>a</tspan>` +
		`<tspan x='12'>[</tspan><tspan x='15'>2</tspan><tspan x='18'>]</tspan></text></svg>`
	links := []pictureCitationLink{{key: "pickey", target: "n-bib2", rect: [4]float64{11, 5, 22, 17}}}
	got := wrapLinksIn(t, svg, links)
	if strings.Count(got, "<a ") != 1 {
		t.Fatalf("want one link, got:\n%s", got)
	}
	for _, want := range []string{
		`<a href='#n-bib2' style='text-decoration:none'><text font-size='10' y='15'><tspan x='12'>[</tspan><tspan x='15'>2</tspan><tspan x='18'>]</tspan></text></a>`,
		`<text font-size='10' y='15'><tspan x='2'>L</tspan><tspan x='7'>a</tspan></text>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
}

func TestLinkedGlyphOutlinesBecomeOneLink(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="60pt" height="20pt" viewBox="0 0 60 20">` +
		`<use data-text="L" transform="matrix(7,0,0,-7,2,15)"/>` +
		`<use data-text="[" transform="matrix(7,0,0,-7,12,15)"/>` +
		`<use data-text="2" transform="matrix(7,0,0,-7,15,15)"/>` +
		`<use data-text="]" transform="matrix(7,0,0,-7,18,15)"/></svg>`
	links := []pictureCitationLink{{key: "pickey", target: "n-bib2", rect: [4]float64{11, 5, 22, 17}}}
	got := wrapLinksIn(t, svg, links)
	if strings.Count(got, "<a ") != 1 {
		t.Fatalf("want one link, got:\n%s", got)
	}
	linked := got[strings.Index(got, "<a "):]
	if !strings.Contains(linked, `data-text='2'`) || !strings.Contains(linked, `data-text=']'`) {
		t.Errorf("the linked glyphs are not in the link:\n%s", got)
	}
	if strings.Contains(got[strings.Index(got, "<a "):], `data-text='L'`) {
		t.Errorf("an unlinked glyph is in the link:\n%s", got)
	}
}

// The words of a link are texts and its spaces outlines: one link, which says both.
func TestPiecesOfOneLinkAreJoined(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="60pt" height="20pt" viewBox="0 0 60 20">` +
		`<text font-size='10' y='15'><tspan x='2'>C</tspan></text>` + "\n" + `<use data-text=" " transform="matrix(7,0,0,-7,9,15)"/>` + "\n" +
		`<text font-size='10' y='15'><tspan x='13'>2</tspan></text>` +
		`<text font-size='10' y='15'><tspan x='40'>C</tspan></text></svg>`
	got := wrapLinksIn(t, svg, []pictureCitationLink{{key: "chapter.2", target: "n-two", rect: [4]float64{1, 5, 22, 17}},
		{key: "chapter.3", target: "n-three", rect: [4]float64{38, 5, 50, 17}}})
	if strings.Count(got, "<a ") != 2 || !strings.Contains(got, `aria-label='C 2'`) || strings.Count(got, "aria-label") != 1 {
		t.Errorf("want one link named \"C 2\" and another one: %s", got)
	}
}

func TestCitationAnnotationsReadFromQpdfJSON(t *testing.T) {
	data := []byte(`{"pages":[{"object":"3 0 R","pageposfrom1":1}],` +
		`"qpdf":["0",{"obj:3 0 R":{"value":{"/Annots":["5 0 R"],"/MediaBox":[0,0,612,792]}},` +
		`"obj:5 0 R":{"value":{"/Subtype":"/Link","/Rect":[268.518,628.344,275.492,636.971],` +
		`"/A":{"/S":"/GoTo","/D":"u:cite.pickey"}}},"trailer":{"value":{}}}]}`)
	got, err := parseCitationAnnotations(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want one annotation, got %v", got)
	}
	want := [4]float64{268.518, 792 - 636.971, 275.492, 792 - 628.344}
	if got[0].page != 1 || got[0].key != "cite.pickey" {
		t.Fatalf("want page 1 cite.pickey, got %+v", got[0])
	}
	for index := range want {
		if math.Abs(got[0].rect[index]-want[index]) > 1e-9 {
			t.Errorf("rect[%d] = %v, want %v", index, got[0].rect[index], want[index])
		}
	}
}

func TestCitationEntryTargetsSkipAKeyTwoEntriesAnchor(t *testing.T) {
	document := map[string]any{"citations": map[string]any{"entries": []any{
		map[string]any{"key": "once", "blocks": []any{"n-1"}},
		map[string]any{"key": "twice", "blocks": []any{"n-2"}},
		map[string]any{"key": "twice", "blocks": []any{"n-3"}},
	}}}
	targets := citationEntryTargets(document)
	if targets["cite.once"] != "n-1" {
		t.Errorf("once: %q", targets["cite.once"])
	}
	if _, found := targets["cite.twice"]; found {
		t.Errorf("twice (two entries) got target %q", targets["cite.twice"])
	}
}

// A glyph outline under transformed <g> ancestors is placed by the accumulated transform:
// the glyph at local (2,15) under a 10pt shift lies in the link at x=12, not at x=2.
func TestGlyphLinkAccumulatesParentTransforms(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="60pt" height="20pt" viewBox="0 0 60 20">` +
		`<g transform="matrix(1 0 0 1 10 0)"><g transform="matrix(1 0 0 1 1 0)">` +
		`<use data-text="L" transform="matrix(7,0,0,-7,-9,15)"/>` +
		`<use data-text="2" transform="matrix(7,0,0,-7,1,15)"/></g></g></svg>`
	links := []pictureCitationLink{{key: "pickey", target: "n-bib2", rect: [4]float64{11, 5, 22, 17}}}
	got := wrapLinksIn(t, svg, links)
	if strings.Count(got, "<a ") != 1 || !strings.Contains(got, `data-text='2'`) {
		t.Fatalf("want the shifted glyph linked, got:\n%s", got)
	}
	if linked := got[strings.Index(got, "<a "):]; strings.Contains(linked, `data-text='L'`) {
		t.Errorf("the unlinked glyph is in the link:\n%s", got)
	}
}

// A text label under a transformed <g> is split at its place in the display, not its local x.
func TestLinkedTextAccumulatesParentTransforms(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="60pt" height="20pt" viewBox="0 0 60 20">` +
		`<g transform="matrix(1 0 0 1 10 0)"><text font-size='10' y='15'>` +
		`<tspan x='2'>[</tspan><tspan x='5'>2</tspan><tspan x='8'>]</tspan></text></g></svg>`
	links := []pictureCitationLink{{key: "pickey", target: "n-bib2", rect: [4]float64{11, 5, 22, 17}}}
	got := wrapLinksIn(t, svg, links)
	if strings.Count(got, "<a ") != 1 || !strings.Contains(got, "<tspan x='5'>2</tspan>") {
		t.Fatalf("want the shifted text linked, got:\n%s", got)
	}
}

func TestNegativeRotationNormalizes(t *testing.T) {
	if got := normalizeRotation(-90); got != 270 {
		t.Errorf("normalizeRotation(-90) = %d, want 270", got)
	}
	data := []byte(`{"pages":[{"object":"3 0 R","pageposfrom1":1}],` +
		`"qpdf":["0",{"obj:3 0 R":{"value":{"/Annots":["5 0 R"],"/MediaBox":[0,0,612,792],"/Rotate":-90}},` +
		`"obj:5 0 R":{"value":{"/Subtype":"/Link","/Rect":[268.518,628.344,275.492,636.971],` +
		`"/A":{"/S":"/GoTo","/D":"u:cite.pickey"}}},"trailer":{"value":{}}}]}`)
	got, err := parseCitationAnnotations(data)
	if err != nil {
		t.Fatal(err)
	}
	want := [4]float64{792 - 636.971, 612 - 275.492, 792 - 628.344, 612 - 268.518}
	if len(got) != 1 {
		t.Fatalf("want one annotation, got %v", got)
	}
	for index := range want {
		if math.Abs(got[0].rect[index]-want[index]) > 1e-9 {
			t.Errorf("rect[%d] = %v, want %v", index, got[0].rect[index], want[index])
		}
	}
}

func TestCitationAnnotationsReportBadJSON(t *testing.T) {
	if _, err := parseCitationAnnotations([]byte("{")); err == nil || !strings.Contains(err.Error(), "qpdf JSON") {
		t.Fatalf("want a qpdf JSON error, got %v", err)
	}
}

// pictureAssetForTest is an asset whose displays, keyed by placement id, hold the given SVGs.
func pictureAssetForTest(displays map[string]string) map[string]any {
	representations := map[string]any{"original": mediamodel.Encoded([]byte("%PDF-crop"), "application/pdf")}
	for placement, svg := range displays {
		representation := mediamodel.Encoded([]byte(svg), "image/svg+xml")
		representation["placement"] = placement
		representations["display:"+placement] = representation
	}
	return map[string]any{"representations": representations}
}

const linkedDisplaySVG = `<svg xmlns="http://www.w3.org/2000/svg" width="60pt" height="20pt" viewBox="0 0 60 20">` +
	`<text font-size='10' y='15'><tspan x='2'>L</tspan><tspan x='12'>[</tspan><tspan x='15'>2</tspan><tspan x='18'>]</tspan></text></svg>`

// An asset placed twice: each display is linked only with its own placement's annotation,
// although both annotations cover the same glyphs in crop coordinates.
func TestPictureLinksMatchPerPlacement(t *testing.T) {
	sha := hexDigest([]byte("crop"))
	ref := pictureAssetRef{sha: sha, raw: pictureAssetForTest(map[string]string{"p1": linkedDisplaySVG, "p2": linkedDisplaySVG})}
	pictures := map[string][]DrawnPicture{"rendered/" + sha + ".pdf": {
		{Page: 1, Box: [4]float64{0, 0, 60, 20}, PlacementID: "p1"},
		{Page: 1, Box: [4]float64{100, 0, 160, 20}, PlacementID: "p2"},
	}}
	annotations := []pdfCitation{
		{page: 1, key: "pickey", rect: [4]float64{11, 5, 22, 17}},
		{page: 1, key: "otherkey", rect: [4]float64{111, 5, 122, 17}},
	}
	targets := map[string]string{"pickey": "n-pick", "otherkey": "n-other"}
	byPlacement := pictureLinksByPlacement(sha, pictures, annotations, targets)
	if len(byPlacement["p1"]) != 1 || byPlacement["p1"][0].key != "pickey" {
		t.Fatalf("p1 links = %+v", byPlacement["p1"])
	}
	if len(byPlacement["p2"]) != 1 || byPlacement["p2"][0].key != "otherkey" {
		t.Fatalf("p2 links = %+v", byPlacement["p2"])
	}
	if failure := wrapPictureAssetLinks(ref, byPlacement, &pageWords{}); failure != "" {
		t.Fatalf("wrap failed: %s", failure)
	}
	_, displays := ref.readDisplays()
	byID := map[string]string{}
	for _, display := range displays {
		byID[displayPlacementID(display)] = string(display.svg)
	}
	if !strings.Contains(byID["p1"], "href='#n-pick'") || strings.Contains(byID["p1"], "n-other") {
		t.Errorf("p1 display links wrongly:\n%s", byID["p1"])
	}
	if !strings.Contains(byID["p2"], "href='#n-other'") || strings.Contains(byID["p2"], "n-pick") {
		t.Errorf("p2 display links wrongly:\n%s", byID["p2"])
	}
}

func pictureLinkDiagnostics(t *testing.T) *diagnostics.Diagnostics {
	t.Helper()
	profile, err := diagnostics.LoadProfile(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	return diagnostics.New(profile, nil, false)
}

// An annotation whose glyphs no display holds is declared, not swallowed.
func TestPictureLinkLossWarnsWhenNoGlyphMatches(t *testing.T) {
	sha := hexDigest([]byte("crop"))
	far := `<svg xmlns="http://www.w3.org/2000/svg" width="60pt" height="20pt" viewBox="0 0 60 20">` +
		`<text font-size='10' y='15'><tspan x='2'>L</tspan></text></svg>`
	ref := pictureAssetRef{sha: sha, raw: pictureAssetForTest(map[string]string{"p1": far})}
	byPlacement := map[string][]pictureCitationLink{"p1": {{key: "pickey", target: "n-pick", rect: [4]float64{11, 5, 22, 17}}}}
	failure := wrapPictureAssetLinks(ref, byPlacement, &pageWords{})
	if !strings.Contains(failure, "no glyph") {
		t.Fatalf("want a no-glyph failure, got %q", failure)
	}
	diags := pictureLinkDiagnostics(t)
	warnPictureLinkLoss(diags, []string{sha[:12] + ": " + failure})
	entries := diags.Entries()
	if len(entries) != 1 {
		t.Fatalf("want one diagnostic, got %v", entries)
	}
	entry := entries[0].(map[string]any)
	if entry["code"] != "figure.citation_link_lost" || entry["level"] != "warning" {
		t.Fatalf("want a warning figure.citation_link_lost, got %v", entry)
	}
	if message := entry["message"].(string); !strings.Contains(message, "plain text in the drawing") {
		t.Fatalf("diagnostic does not name the loss: %s", message)
	}
}

// A PDF whose annotations cannot be read (here: no such file for qpdf) declares the loss.
func TestPictureLinkLossWarnsWhenAnnotationsUnreadable(t *testing.T) {
	crop := []byte("%PDF-crop")
	sha := hexDigest(crop)
	document := map[string]any{
		"citations": map[string]any{"entries": []any{map[string]any{"key": "pickey", "blocks": []any{"n-pick"}}}},
		"assets":    map[string]any{"items": map[string]any{sha: pictureAssetForTest(map[string]string{"p1": linkedDisplaySVG})}},
	}
	pictures := map[string][]DrawnPicture{"rendered/" + sha + ".pdf": {{Page: 1, Box: [4]float64{0, 0, 60, 20}, PlacementID: "p1"}}}
	diags := pictureLinkDiagnostics(t)
	addPictureLinks(PrintedLinks{PDF: filepath.Join(t.TempDir(), "missing.pdf")}, document,
		map[string][]byte{"rendered/" + sha + ".pdf": crop}, pictures, diags)
	entries := diags.Entries()
	if len(entries) != 1 {
		t.Fatalf("want one diagnostic, got %v", entries)
	}
	message := entries[0].(map[string]any)["message"].(string)
	if !strings.Contains(message, "could not be read") || !strings.Contains(message, "qpdf") {
		t.Fatalf("diagnostic does not name the unreadable PDF: %s", message)
	}
}

// A place of another file is none of this document, whatever its name.
func TestALinkToAnotherFileHasNoDestinationHere(t *testing.T) {
	same := func(value any) any { return value }
	for kind, want := range map[string]bool{"/GoTo": true, "/GoToR": false} {
		if got, ok := linkDestination(map[string]any{"/A": map[string]any{"/S": kind, "/D": "u:section.1"}}, same); ok != want {
			t.Errorf("%s: %q %v", kind, got, ok)
		}
	}
}
