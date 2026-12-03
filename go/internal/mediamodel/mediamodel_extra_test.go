package mediamodel

import (
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func mustFail(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		if failure, ok := recover().(stagefail.Failure); !ok || failure.Message != want {
			t.Fatalf("failure = %v, want %q", failure, want)
		}
	}()
	fn()
}

func check(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}
func pngChunk(name string, payload []byte) []byte {
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	chunk = append(append(chunk, name...), payload...)
	return binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
}
func pngHeader(width uint32, depth, color byte) []byte {
	hdr := binary.BigEndian.AppendUint32(nil, width)
	return append(binary.BigEndian.AppendUint32(hdr, 1), depth, color, 0, 0, 0)
}
func testPNGBytes(chunks ...[]byte) []byte {
	data := append([]byte{}, pngSignature...)
	for _, chunk := range chunks {
		data = append(data, chunk...)
	}
	return data
}
func testPNG() []byte {
	return testPNGBytes(pngChunk("IHDR", pngHeader(1, 8, 2)), pngChunk("IDAT", []byte("x")), pngChunk("IEND", nil))
}
func testPlacementMap() map[string]any {
	m := map[string]any{"schema_version": PlacementVersion, "page": int64(1), "pagebox": "mediabox",
		"source_box_bp": []any{0.0, 0.0, 100.0, 100.0}, "viewport_bp": []any{0.0, 0.0, 100.0, 100.0},
		"clip": false, "matrix": []any{1.0, 0.0, 0.0, 1.0, 0.0, 0.0}, "width_sp": int64(100),
		"height_sp": int64(100), "depth_sp": int64(0), "operations": []any{}}
	m["id"] = digest(m)
	return m
}
func placementWith(change func(map[string]any)) map[string]any {
	m := testPlacementMap()
	delete(m, "id")
	change(m)
	delete(m, "id")
	m["id"] = digest(m)
	return m
}
func testAssetMap() map[string]any {
	original := Encoded(testPNG(), "image/png")
	return map[string]any{"schema_version": MediaVersion, "sha256": original["sha256"],
		"metadata": map[string]any{}, "representations": map[string]any{"original": original}}
}
func testPlacedAssetMap() map[string]any {
	asset, placement := testAssetMap(), testPlacementMap()
	id := placement["id"].(string)
	display := Encoded(testPNG(), "image/png")
	display["placement"] = id
	asset["placements"] = map[string]any{id: placement}
	asset["representations"].(map[string]any)["display:"+id] = display
	return asset
}

func TestEncodedRoundTrip(t *testing.T) {
	item := EncodedTyped([]byte("x"), "image/png")
	check(t, item.Bytes == 1 && item.DataURI == "data:image/png;base64,eA==" && string(decodeMedia(item)) == "x", "EncodedTyped = %+v", item)
	check(t, string(DataURIBytes(item.DataURI)) == "x" && decodeRepresentation(Encoded([]byte("x"), "image/png")).SHA256 == item.SHA256, "data URI round trip failed")
	mustFail(t, "Unknown media type", func() { EncodedTyped(nil, "text/plain") })
	mustFail(t, "Invalid embedded media encoding: invalid base64", func() { DataURIBytes("data:image/png;base64,%%%") })
	_, err := strictDecode("x\n")
	check(t, err != nil, "strictDecode accepted a line break")
}

func TestPNGParse(t *testing.T) {
	data := testPNG()
	p := parsePNG(data)
	check(t, p.Info.PixelWidth == 1 && p.Info.PNGSHA256 == hexDigest(data) && p.Descriptor()["pixel_width"] == int64(1), "PNG = %+v", p.Info)
	typed := p.DescriptorTyped()
	check(t, typed.SourceDataURI == typed.DataURI && NewPNGTyped(data, inspectPNGHeader(data)) != nil, "DescriptorTyped or NewPNGTyped failed")
	descriptor := p.Descriptor()
	check(t, NewPNG(data, descriptor) != nil && PNGFromBytes(data, descriptor) != nil, "NewPNG or PNGFromBytes returned nil")
	ValidatePNGDescriptor(descriptor)
}

func TestPNGRejects(t *testing.T) {
	ihdr := func(depth, color byte) []byte { return pngChunk("IHDR", pngHeader(1, depth, color)) }
	corrupt := ihdr(8, 2)
	corrupt[len(corrupt)-1] ^= 0xff
	cases := []struct {
		data []byte
		want string
	}{
		{[]byte("short"), "Unsupported or oversized PNG source"},
		{testPNGBytes(pngChunk("IDAT", []byte("01234567890123456789"))), "PNG must start with IHDR"},
		{testPNGBytes(ihdr(8, 2), pngChunk("IHDR", pngHeader(1, 8, 2))), "Duplicate or malformed PNG header"},
		{testPNGBytes(pngChunk("IHDR", pngHeader(0, 8, 2))), "Unsupported PNG header geometry or encoding"},
		{testPNGBytes(ihdr(3, 2)), "Unsupported PNG header geometry or encoding"},
		{testPNGBytes(ihdr(8, 2)), "Incomplete PNG image"},
		{testPNGBytes(ihdr(8, 2), pngChunk("IDAT", []byte("x")), pngChunk("IEND", []byte("y"))), "Invalid PNG end marker"},
		{testPNGBytes(ihdr(8, 2), pngChunk("ABCD", nil)), "Unsupported PNG critical or animated data"},
		{testPNGBytes(ihdr(8, 2), pngChunk("PLTE", nil)), "Invalid PNG palette"},
		{testPNGBytes(ihdr(8, 2), pngChunk("IDAT", []byte("x")), pngChunk("tEXt", nil), pngChunk("IDAT", []byte("x"))), "Noncontiguous PNG data"},
		{testPNGBytes(ihdr(8, 2), pngChunk("IDAT", []byte("x")), []byte("abc")), "Truncated PNG chunk"},
		{testPNGBytes(ihdr(8, 2), append(binary.BigEndian.AppendUint32([]byte("IDAT"), 1000), 0, 0, 0, 0)), "Oversized PNG chunk"},
		{testPNGBytes(corrupt), "Invalid PNG chunk checksum or type"},
	}
	for _, tc := range cases {
		mustFail(t, tc.want, func() { parsePNG(tc.data) })
	}
	mustFail(t, "Missing PNG header", func() { inspectPNGHeader([]byte("short")) })
	mustFail(t, "PNG bytes differ from observed source identity", func() {
		NewPNGTyped(testPNG(), PNGIdentity{SHA256: "x", Bytes: 1, PixelWidth: 1, PixelHeight: 1})
	})
}

func TestPlacementValidation(t *testing.T) {
	data := testPlacementMap()
	ValidatePlacement(data)
	typed := decodePlacement(data)
	check(t, typed.ID == data["id"] && SimplePlacement(data) && SimplePlacementTyped(typed), "typed placement = %+v", typed)
	moved := placementWith(func(m map[string]any) { m["viewport_bp"] = []any{0.0, 0.0, 200.0, 100.0} })
	operation := placementWith(func(m map[string]any) {
		m["operations"] = []any{map[string]any{"kind": "scale", "x": 1.0, "y": 1.0, "input_width": 1.0, "input_height": 1.0, "input_depth": 0.0}}
	})
	check(t, !SimplePlacement(moved) && !SimplePlacement(operation) && len(decodePlacement(operation).Operations) == 1, "ops/geometry ignored")
	cases := []struct {
		change func(map[string]any)
		want   string
	}{
		{func(m map[string]any) { m["extra"] = true }, "Unexpected media placement fields"},
		{func(m map[string]any) { m["schema_version"] = "x" }, "Unknown media placement version"},
		{func(m map[string]any) { m["page"] = int64(0) }, "Invalid selected PDF page"},
		{func(m map[string]any) { m["pagebox"] = "x" }, "Unknown PDF page box"},
		{func(m map[string]any) { m["clip"] = "x" }, "Invalid media clipping flag"},
		{func(m map[string]any) { m["matrix"] = []any{0.0, 0.0, 0.0, 0.0, 0.0, 0.0} }, "Singular placement transform"},
		{func(m map[string]any) { m["source_box_bp"] = []any{2.0, 0.0, 1.0, 1.0} }, "Reversed geometry box"},
		{func(m map[string]any) { m["width_sp"] = int64(0) }, "Invalid media canvas dimensions"},
		{func(m map[string]any) { m["depth_sp"] = "x" }, "Invalid media baseline"},
		{func(m map[string]any) { m["operations"] = "x" }, "Excessive or invalid media operations"},
		{func(m map[string]any) { m["operations"] = make([]any, 33) }, "Excessive or invalid media operations"},
		{func(m map[string]any) { m["operations"] = []any{map[string]any{"kind": "shear"}} }, "Unknown media operation"},
		{func(m map[string]any) { m["operations"] = []any{map[string]any{"kind": "scale"}} }, "Unexpected native media operation fields"},
		{func(m map[string]any) {
			m["operations"] = []any{map[string]any{"kind": "scale", "x": "x", "y": 1.0, "input_width": 1.0, "input_height": 1.0, "input_depth": 0.0}}
		}, "Invalid native media operation coordinate"},
	}
	for _, tc := range cases {
		mustFail(t, tc.want, func() { ValidatePlacement(placementWith(tc.change)) })
	}
	tampered := testPlacementMap()
	tampered["id"] = "x"
	mustFail(t, "Media placement identity differs", func() { ValidatePlacement(tampered) })
}

func TestTypedPlacementRejects(t *testing.T) {
	good := decodePlacement(testPlacementMap())
	bad := []struct {
		change func(*Placement)
		want   string
	}{
		{func(p *Placement) { p.SchemaVersion = "x" }, "Unknown media placement version"},
		{func(p *Placement) { p.Page = 0 }, "Invalid selected PDF page"},
		{func(p *Placement) { p.PageBox = "x" }, "Unknown PDF page box"},
		{func(p *Placement) { p.WidthSP = 0 }, "Invalid media canvas dimensions"},
		{func(p *Placement) { p.Operations = make([]Operation, 33) }, "Excessive or invalid media operations"},
		{func(p *Placement) { p.Operations = []Operation{{Kind: "shear"}} }, "Unknown media operation"},
		{func(p *Placement) { p.Operations = []Operation{{Kind: "scale"}} }, "Unexpected native media operation fields"},
		{func(p *Placement) {
			p.Operations = []Operation{{Kind: "scale", Fields: map[string]float64{"x": 1, "y": 1, "input_width": 1, "input_height": 1, "input_depth": 1e12}}}
		}, "Invalid native media operation coordinate"},
	}
	for _, tc := range bad {
		mustFail(t, tc.want, func() { p := good; tc.change(&p); ValidatePlacementTyped(p) })
	}
	changed := good
	changed.Operations = []Operation{{Kind: "shear"}}
	check(t, placementsEqual(good, good) && !placementsEqual(good, changed), "placementsEqual did not compare operations")
}

func TestMediaAsset(t *testing.T) {
	asset := NewMediaAsset(testAssetMap())
	check(t, asset.Data != nil && asset.Typed.SHA256 != "" && asset.BytesTyped(asset.RepresentationTyped("original", nil))[0] == 0x89, "NewMediaAsset returned no PNG data")
	dir := t.TempDir()
	name := asset.Materialize(dir, "original", nil, "")
	check(t, name == asset.Typed.SHA256+".png" && asset.MaterializeTyped(dir, "original", nil, name) == name, "materialized as %q", name)
	if err := os.WriteFile(filepath.Join(dir, "b.png"), []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustFail(t, "Materialized media differs from requested content", func() { asset.Materialize(dir, "original", nil, "b.png") })
	if err := os.Mkdir(filepath.Join(dir, "c.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustFail(t, "Materialized media path is not an owned file", func() { asset.Materialize(dir, "original", nil, "c.png") })
}

func TestMediaAssetPlacement(t *testing.T) {
	asset := NewMediaAsset(testPlacedAssetMap())
	placement := testPlacementMap()
	check(t, asset.Representation("html", placement)["placement"] == placement["id"], "placed representation lost its placement")
	check(t, asset.Representation("markdown", nil)["mime_type"] == "image/png", "unplaced representation lost its type")
	other := asset.Typed.Placements[placement["id"].(string)]
	other.Page = 2
	mustFail(t, "Media placement differs from its derivative", func() { asset.RepresentationTyped("html", &other) })
	mustFail(t, `key not found: "nope"`, func() {
		p := asset.Typed.Placements[placement["id"].(string)]
		p.ID = "nope"
		asset.RepresentationTyped("html", &p)
	})
	check(t, NewMediaAssetTyped(*asset.Typed).Representation("html", placement)["placement"] == placement["id"], "typed Representation lost the placement")
	pdf := Encoded([]byte("%PDF"), "application/pdf")
	doc := map[string]any{"schema_version": MediaVersion, "sha256": pdf["sha256"], "representations": map[string]any{"original": pdf}}
	mustFail(t, "Media "+pdf["sha256"].(string)+" has no html representation", func() { NewMediaAsset(doc).Representation("html", nil) })
}

func TestLegacyPNGAsset(t *testing.T) {
	descriptor := parsePNG(testPNG()).Descriptor()
	asset := NewMediaAsset(descriptor)
	check(t, asset.Data["schema_version"] == MediaVersion && asset.Data["representations"].(map[string]any)["typst"] != nil, "legacy asset = %v", asset.Data)
	nonCanonical := parsePNG(testPNG()).Descriptor()
	nonCanonical["png_bytes"] = int64(1)
	mustFail(t, "Noncanonical PNG asset encoding", func() { ValidatePNGDescriptor(nonCanonical) })
	wrongType := parsePNG(testPNG()).Descriptor()
	wrongType["mime_type"] = "image/jpeg"
	mustFail(t, "Invalid PNG asset descriptor", func() { ValidatePNGDescriptor(wrongType) })
	wrongSHA := parsePNG(testPNG()).Descriptor()
	wrongSHA["sha256"] = "x"
	mustFail(t, "PNG bytes differ from observed source identity", func() { NewPNG(testPNG(), wrongSHA) })
	mustFail(t, "PNG media identity differs", func() { PNGFromBytes(testPNG(), map[string]any{"pixel_width": int64(2)}) })
}

func TestAssetInventories(t *testing.T) {
	asset := NewMediaAsset(testAssetMap())
	digest := asset.Typed.SHA256
	ValidateAssetsTyped("source_verified", map[string]Asset{digest: *asset.Typed}, []string{digest})
	ValidateAssetsTyped("unverified", nil, nil)
	mustFail(t, "Paper images require verified source assets", func() { ValidateAssetsTyped("source_verified", nil, []string{digest}) })
	mustFail(t, "Paper asset inventory differs from retained images", func() { ValidateAssetsTyped("source_verified", map[string]Asset{digest: *asset.Typed}, nil) })
	mustFail(t, "Paper asset digest key mismatch", func() {
		other := *asset.Typed
		other.SHA256 = "x"
		ValidateAssetsTyped("source_verified", map[string]Asset{digest: other}, []string{digest})
	})
	ValidatePNGAssets(map[string]any{"status": "unverified"}, nil)
	ValidatePNGAssets(map[string]any{"status": "source_verified", "items": map[string]any{digest: asset.Data}}, []map[string]any{{"asset": digest}})
	legacy := parsePNG(testPNG()).Descriptor()
	ValidatePNGAssets(map[string]any{"status": "source_verified", "items": map[string]any{legacy["sha256"].(string): legacy}}, []map[string]any{{"asset": legacy["sha256"]}})
	mustFail(t, "Paper images require verified source assets", func() { ValidatePNGAssets(map[string]any{"status": "unverified"}, []map[string]any{{"asset": digest}}) })
}
