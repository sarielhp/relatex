package figures

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

// extraDigest is the hex SHA-256 of bytes, the identity every media representation carries.
func extraDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// extraAsset builds a media-1 asset from the original PDF source bytes and the SVG the page shows.
func extraAsset(source, shown []byte) map[string]any {
	original := mediamodel.Encoded(source, "application/pdf")
	display := mediamodel.Encoded(shown, "image/svg+xml")
	return map[string]any{
		"schema_version": mediamodel.MediaVersion,
		"sha256":         original["sha256"],
		"representations": map[string]any{
			"original": original, "html": display, "markdown": display, "typst": display,
		},
	}
}

// extraSpan is one image occurrence of an asset, optionally with the LaTeX source it came from.
func extraSpan(asset map[string]any, source string) map[string]any {
	span := map[string]any{"type": "image", "asset": asset["sha256"]}
	if source != "" {
		span["source"] = source
	}
	return span
}

// extraDocument places each span in its own block node, reading them in the given order.
func extraDocument(assets []map[string]any, spans ...map[string]any) map[string]any {
	nodes, items, order := map[string]any{}, map[string]any{}, []any{}
	for _, asset := range assets {
		items[asset["sha256"].(string)] = asset
	}
	for index, span := range spans {
		id := "n-" + string(rune('a'+index))
		nodes[id] = map[string]any{"id": id, "content": []any{span}}
		order = append(order, id)
	}
	return map[string]any{"block_order": order, "nodes": nodes, "assets": map[string]any{"items": items}}
}

// expectPanic runs fn and reports whether it panicked.
func expectPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected a failure, got none", what)
		}
	}()
	fn()
}

func TestOccurrencesReadsImagesAndQEDMarks(t *testing.T) {
	asset := extraAsset([]byte("source"), []byte("<svg/>"))
	mark := map[string]any{"type": "symbol", "text": "QED", "image": map[string]any{"asset": "mark"}}
	document := extraDocument([]map[string]any{asset}, extraSpan(asset, "figs/plot.pdf"), mark)

	images := Occurrences("../../..", document)
	if len(images) != 2 {
		t.Fatalf("Occurrences = %d images, want the image and the QED mark", len(images))
	}
	if images[0]["type"] != "image" || images[1]["asset"] != "mark" {
		t.Errorf("Occurrences = %v, want the image then the symbol's image", images)
	}
	marks := SymbolImages("../../..", document)
	if len(marks) != 1 || marks[0]["asset"] != "mark" {
		t.Errorf("SymbolImages = %v, want only the QED mark", marks)
	}
}

func TestOccurrencesRejectsASpanWithoutType(t *testing.T) {
	document := map[string]any{
		"block_order": []any{"n"},
		"nodes":       map[string]any{"n": map[string]any{"content": []any{map[string]any{"text": "no type"}}}},
		"assets":      map[string]any{"items": map[string]any{}},
	}
	expectPanic(t, "span without a type", func() { Occurrences("../../..", document) })
}

func TestStemsNamesFiguresInReadingOrder(t *testing.T) {
	authored := extraAsset([]byte("a"), []byte("<svg/>"))
	drawn := extraAsset([]byte("b"), []byte("<svg/>"))
	document := extraDocument([]map[string]any{authored, drawn},
		extraSpan(authored, "figs/plot.pdf"), extraSpan(drawn, "rendered/"+strings.Repeat("0", 64)+".pdf"))

	names := Stems("../../..", document)
	if got := names.StemOf(authored["sha256"].(string), ""); got != "plot" {
		t.Errorf("authored stem = %q, want plot", got)
	}
	if got := names.StemOf(drawn["sha256"].(string), ""); got != "fig-1" {
		t.Errorf("drawn stem = %q, want fig-1", got)
	}
}

func TestStemIgnoresANonStringSource(t *testing.T) {
	names := New()
	if got := names.Stem("x", map[string]any{"source": int64(7)}); got != "fig-1" {
		t.Errorf("stem with a non-string source = %q, want fig-1", got)
	}
}

func TestSourceStemNeedsAStringSource(t *testing.T) {
	if _, ok := SourceStem(map[string]any{"source": int64(7)}); ok {
		t.Error("a non-string source is not a source name")
	}
}

func TestIdentityIsTheShownForm(t *testing.T) {
	shown := []byte("<svg>identity</svg>")
	asset := extraAsset([]byte("source"), shown)
	document := extraDocument([]map[string]any{asset}, extraSpan(asset, "figs/plot.pdf"))

	digest, extension := Identity(document, extraSpan(asset, "figs/plot.pdf"))
	if digest != extraDigest(shown) || extension != "svg" {
		t.Errorf("Identity = %q, %q, want the HTML form's digest and svg", digest, extension)
	}
}

func TestIdentityRejectsAMissingAsset(t *testing.T) {
	document := map[string]any{"assets": map[string]any{"items": map[string]any{}}}
	expectPanic(t, "identity of a missing asset", func() {
		Identity(document, map[string]any{"asset": "absent"})
	})
}

func TestPlanNamesDisplayedFormsAndOriginals(t *testing.T) {
	source := []byte("plot source")
	shown := []byte("<svg>plan</svg>")
	asset := extraAsset(source, shown)
	document := extraDocument([]map[string]any{asset}, extraSpan(asset, "figs/plot.pdf"))

	displayed, originals := Plan("../../..", document)
	if got := displayed[extraDigest(shown)]; got != "figs/plot.svg" {
		t.Errorf("displayed = %q, want figs/plot.svg", got)
	}
	if got := originals[extraDigest(source)]; got != "figs/plot.pdf" {
		t.Errorf("original = %q, want figs/plot.pdf", got)
	}
}

func TestPlanNumbersAFigureWithoutASourceName(t *testing.T) {
	shown := []byte("<svg>drawn</svg>")
	asset := extraAsset([]byte("drawn source"), shown)
	document := extraDocument([]map[string]any{asset}, extraSpan(asset, "rendered/"+strings.Repeat("1", 64)+".pdf"))

	displayed, originals := Plan("../../..", document)
	if got := displayed[extraDigest(shown)]; got != "figs/fig-1.svg" {
		t.Errorf("displayed = %q, want figs/fig-1.svg", got)
	}
	if got := originals[extraDigest([]byte("drawn source"))]; got != "figs/fig-1.pdf" {
		t.Errorf("original = %q, want figs/fig-1.pdf", got)
	}
}

func TestOriginalsSkipsOtherSchemasAndToleratesNoItems(t *testing.T) {
	if got := Originals(map[string]any{"assets": map[string]any{"status": "unverified"}}); got != nil {
		t.Errorf("Originals without items = %v, want nil", got)
	}
	document := map[string]any{"assets": map[string]any{"items": map[string]any{
		"old": map[string]any{"schema_version": "legacy-png-0"},
	}}}
	if got := Originals(document); len(got) != 0 {
		t.Errorf("Originals = %v, want the other schema skipped", got)
	}
}

func TestOriginalsRejectsANonObjectAsset(t *testing.T) {
	document := map[string]any{"assets": map[string]any{"items": map[string]any{"bad": "text"}}}
	expectPanic(t, "originals of a non-object asset", func() { Originals(document) })
}

func TestDisplayedIsTheShownForm(t *testing.T) {
	shown := []byte("<svg>shown</svg>")
	asset := extraAsset([]byte("source"), shown)
	document := extraDocument([]map[string]any{asset}, extraSpan(asset, ""))

	bytes, mimeType := Displayed(document, extraSpan(asset, ""))
	if string(bytes) != string(shown) || mimeType != "image/svg+xml" {
		t.Errorf("Displayed = %q, %q, want the shown SVG", bytes, mimeType)
	}
}

func TestDisplayedRejectsAMissingAsset(t *testing.T) {
	document := map[string]any{"assets": map[string]any{"items": map[string]any{}}}
	expectPanic(t, "displayed bytes of a missing asset", func() {
		Displayed(document, map[string]any{"asset": "absent"})
	})
}

func legacyPNGAsset(t *testing.T) (map[string]any, []byte) {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, 1, 1))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, canvas); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	data := encoded.Bytes()
	descriptor := mediamodel.PNGFromBytes(data, nil).Descriptor()
	descriptor["sha256"] = extraDigest(data)
	return descriptor, data
}

func TestDisplayedReadsALegacyPNGAsset(t *testing.T) {
	asset, data := legacyPNGAsset(t)
	document := map[string]any{"assets": map[string]any{"items": map[string]any{
		extraDigest(data): asset,
	}}}
	shown, mimeType := Displayed(document, map[string]any{"asset": extraDigest(data)})
	if !bytes.Equal(shown, data) || mimeType != "image/png" {
		t.Errorf("Displayed(legacy) = %d bytes, %q, want the PNG", len(shown), mimeType)
	}
}

func TestCaseTwinsReportsAuthorFilesDifferingInCase(t *testing.T) {
	upper := extraAsset([]byte("upper"), []byte("<svg/>"))
	lower := extraAsset([]byte("lower"), []byte("<svg/>"))
	document := extraDocument([]map[string]any{upper, lower},
		extraSpan(upper, "figs/Plot.pdf"), extraSpan(lower, "figs/plot.pdf"))

	twins := CaseTwins("../../..", document)
	if len(twins) != 1 {
		t.Fatalf("CaseTwins = %v, want one twin pair", twins)
	}
	twin := twins[0]
	if twin.First != "figs/Plot.pdf" || twin.Second != "figs/plot.pdf" || twin.Identical {
		t.Errorf("twin = %+v, want different files named Plot.pdf and plot.pdf", twin)
	}
	if twin.FirstAsset != upper["sha256"] || twin.SecondAsset != lower["sha256"] {
		t.Errorf("twin assets = %q, %q", twin.FirstAsset, twin.SecondAsset)
	}
}

func TestCaseTwinsMarksIdenticalAssets(t *testing.T) {
	asset := extraAsset([]byte("one"), []byte("<svg/>"))
	document := extraDocument([]map[string]any{asset},
		extraSpan(asset, "figs/Plot.pdf"), extraSpan(asset, "figs/plot.pdf"))

	twins := CaseTwins("../../..", document)
	if len(twins) != 1 || !twins[0].Identical {
		t.Errorf("CaseTwins = %v, want one twin holding the same asset", twins)
	}
}

func TestCaseTwinsTypedSkipsUnnamedFilesAndRepeats(t *testing.T) {
	spans := []SpanRef{
		{Asset: "a", Source: "figs/Plot.pdf"},
		{Asset: "a", Source: "figs/plot.pdf"},
		{Asset: "a", Source: "figs/Plot.pdf"}, // the same pair again
		{Asset: "b", Source: ""},              // unnamed, skipped
		{Asset: "c", Source: "figs/plot.pdf"}, // exact stem, not a twin
		{Asset: "d", Source: "figs/PLOT.pdf"}, // another case twin
	}
	twins := CaseTwinsTyped(spans)
	if len(twins) != 2 {
		t.Fatalf("CaseTwinsTyped = %v, want the Plot/plot and plot/PLOT pairs", twins)
	}
	if twins[0].First != "figs/Plot.pdf" || twins[1].First != "figs/Plot.pdf" {
		t.Errorf("twins = %+v", twins)
	}
}

func TestPlanTypedNumbersOriginalsAndSkipsRepeats(t *testing.T) {
	spans := []SpanPlan{
		{Asset: "one", Source: "figs/plot.pdf", Digest: "d1", Extension: "svg"},
		{Asset: "one", Source: "figs/plot.pdf", Digest: "d1", Extension: "svg"},
	}
	originals := []Original{
		{Asset: "one", Digest: "d2", Extension: "pdf"},
		{Asset: "one", Digest: "d2", Extension: "pdf"},
		{Asset: "one", Digest: "d3", Extension: "pdf"},
	}
	displayed, originalNames := PlanTyped(spans, originals)
	if len(displayed) != 1 || displayed["d1"] != "figs/plot.svg" {
		t.Errorf("displayed = %v, want one figs/plot.svg", displayed)
	}
	if len(originalNames) != 2 {
		t.Fatalf("originals = %v, want the two distinct digests", originalNames)
	}
	if originalNames["d2"] != "figs/plot.pdf" || originalNames["d3"] != "figs/plot-source.pdf" {
		t.Errorf("originals = %v, want plot.pdf then the -source alternative", originalNames)
	}
}

func TestSourceNameAddsAPDFExtensionWhenMissing(t *testing.T) {
	cases := map[string]string{
		"figs/plot.png":     "plot",
		"figs/plot":         "plot",
		"figs/My Plot.PDF":  "My-Plot",
		"figs/a.b/Crop.jpg": "Crop",
	}
	for origin, want := range cases {
		if got := SourceName(origin); got != want {
			t.Errorf("SourceName(%q) = %q, want %q", origin, got, want)
		}
	}
}

func TestNumberingSkipsAClaimedName(t *testing.T) {
	names := New()
	if got := names.Claim("held", "fig-1.svg"); got != "fig-1.svg" {
		t.Fatalf("claim = %q", got)
	}
	if got := names.StemOf("drawn", ""); got != "fig-2" {
		t.Errorf("numbered stem beside a claimed fig-1 = %q, want fig-2", got)
	}
}

func TestStemsOfKeepsOneStemPerAsset(t *testing.T) {
	names := StemsOf([]SpanRef{{Asset: "a", Source: "figs/plot.pdf"}, {Asset: "a", Source: "other/plot.pdf"}})
	if got := names.StemOf("a", ""); got != "plot" {
		t.Errorf("StemsOf stem = %q, want plot", got)
	}
}

func TestLookupsRejectMissingAndMistypedFields(t *testing.T) {
	expectPanic(t, "missing key", func() { lookupKey(map[string]any{}, "key") })
	expectPanic(t, "non-object", func() { mapVal(map[string]any{"key": "text"}, "key") })
	expectPanic(t, "non-array", func() { listVal(map[string]any{"key": "text"}, "key") })
	expectPanic(t, "non-string", func() { strVal(map[string]any{"key": int64(1)}, "key") })
	expectPanic(t, "node missing from nodes", func() {
		Occurrences("../../..", map[string]any{
			"block_order": []any{"absent"},
			"nodes":       map[string]any{},
			"assets":      map[string]any{"items": map[string]any{}},
		})
	})
}
