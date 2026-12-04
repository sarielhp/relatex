package assets

import (
	"encoding/binary"
	"hash/crc32"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

var syntheticPNGSignature = []byte("\x89PNG\r\n\x1a\n")

func syntheticPNGChunk(name string, payload []byte) []byte {
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	chunk = append(chunk, name...)
	chunk = append(chunk, payload...)
	return binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
}

// syntheticPNG is a minimal PNG whose chunks carry valid checksums; its IDAT payload is
// deliberately not an image, which the metadata reader never inflates.
func syntheticPNGHeader(width, height uint32) []byte {
	header := binary.BigEndian.AppendUint32(nil, width)
	header = binary.BigEndian.AppendUint32(header, height)
	return append(header, 8, 2, 0, 0, 0)
}

func syntheticPNG(width, height uint32) []byte {
	data := append([]byte{}, syntheticPNGSignature...)
	data = append(data, syntheticPNGChunk("IHDR", syntheticPNGHeader(width, height))...)
	data = append(data, syntheticPNGChunk("IDAT", []byte{0})...)
	data = append(data, syntheticPNGChunk("IEND", nil)...)
	return data
}

// syntheticJPEG is a JPEG whose first marker is a frame header with the given dimensions.
func syntheticJPEG(width, height uint16) []byte {
	data := []byte{0xff, 0xd8, 0xff, 0xc0, 0x00, 0x0b, 0x08, 0, 0, 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint16(data[7:], height)
	binary.BigEndian.PutUint16(data[9:], width)
	return append(data, 0xff, 0xd9)
}

func mediaExpected(data []byte, mime string) map[string]any {
	return map[string]any{"bytes": int64(len(data)), "sha256": hexDigest(data), "mime_type": mime}
}

func TestNewDerivativesRejectsMalformedMedia(t *testing.T) {
	validPNG := syntheticPNG(2, 3)
	badChecksum := append([]byte{}, validPNG...)
	badChecksum[29] ^= 0xff
	missingData := append([]byte{}, syntheticPNGSignature...)
	missingData = append(missingData, syntheticPNGChunk("IHDR", syntheticPNGHeader(2, 3))...)
	missingData = append(missingData, syntheticPNGChunk("IEND", nil)...)
	validJPEG := syntheticJPEG(16, 8)
	badBoundary := append([]byte{}, validJPEG...)
	badBoundary[2] = 0
	shortSegment := append([]byte{}, validJPEG...)
	binary.BigEndian.PutUint16(shortSegment[4:], 1)
	hugeSegment := append([]byte{}, validJPEG...)
	binary.BigEndian.PutUint16(hugeSegment[4:], 0xffff)
	cases := []struct {
		name     string
		data     []byte
		expected map[string]any
		mime     string
		want     string
	}{
		{"empty png", nil, nil, "image/png", "Missing PNG header"},
		{"signature only png", append([]byte{}, syntheticPNGSignature...), nil, "image/png", "Missing PNG header"},
		{"truncated png", validPNG[:len(validPNG)-5], nil, "image/png", "Truncated PNG chunk"},
		{"bad png checksum", badChecksum, nil, "image/png", "Invalid PNG chunk checksum or type"},
		{"png without data", missingData, nil, "image/png", "Invalid PNG end marker"},
		{"zero png dimensions", syntheticPNG(0, 3), nil, "image/png", "Unsupported PNG header geometry or encoding"},
		{"huge png dimensions", syntheticPNG(65535, 65535), nil, "image/png", "Unsupported PNG header geometry or encoding"},
		{"png identity differs", validPNG, map[string]any{"bytes": int64(len(validPNG)),
			"sha256": hexDigest(validPNG), "mime_type": "image/png", "pixel_width": int64(99)}, "image/png", "PNG media identity differs"},
		{"jpeg without frame", []byte{0xff, 0xd8}, nil, "image/jpeg", "No supported JPEG frame dimensions"},
		{"jpeg bad marker", badBoundary, nil, "image/jpeg", "Invalid JPEG marker boundary"},
		{"jpeg short segment", shortSegment, nil, "image/jpeg", "Invalid JPEG segment length"},
		{"jpeg oversized segment", hugeSegment, nil, "image/jpeg", "Invalid JPEG segment length"},
		{"zero jpeg dimensions", syntheticJPEG(0, 8), nil, "image/jpeg", "JPEG source exceeds pixel limit"},
		{"huge jpeg dimensions", syntheticJPEG(65535, 65535), nil, "image/jpeg", "JPEG source exceeds pixel limit"},
		{"pdf without header", []byte("not a pdf"), nil, "application/pdf", "Expected a PDF media source"},
		{"unsupported mime", validPNG, nil, "image/gif", "Unsupported collected media type"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			data, expected := test.data, test.expected
			if expected == nil {
				expected = mediaExpected(data, test.mime)
			}
			if got := run(func() { NewDerivatives(data, expected) }); got != test.want {
				t.Fatalf("failure = %q, want %q", got, test.want)
			}
		})
	}
}

func basePlacement() map[string]any {
	return map[string]any{"schema_version": mediamodel.PlacementVersion, "page": int64(1), "pagebox": "mediabox",
		"source_box_bp": []any{0.0, 0.0, 100.0, 100.0}, "viewport_bp": []any{0.0, 0.0, 100.0, 100.0},
		"clip": false, "matrix": []any{1.0, 0.0, 0.0, 1.0, 0.0, 0.0}, "width_sp": int64(100),
		"height_sp": int64(100), "depth_sp": int64(0), "operations": []any{}}
}

func placementWith(t *testing.T, change func(map[string]any)) map[string]any {
	t.Helper()
	placement := basePlacement()
	if change != nil {
		change(placement)
	}
	delete(placement, "id")
	id, err := canonjson.Digest(placement)
	if err != nil {
		t.Fatal(err)
	}
	placement["id"] = id
	return placement
}

func TestAddRejectsBogusPlacements(t *testing.T) {
	png := syntheticPNG(2, 3)
	derivatives := NewDerivatives(png, mediaExpected(png, "image/png"))
	valid := placementWith(t, nil)
	wrongIdentity := placementWith(t, nil)
	wrongIdentity["id"] = "not-the-placement"
	cases := []struct {
		name      string
		placement map[string]any
		want      string
	}{
		{"identity", wrongIdentity, "Media placement identity differs"},
		{"missing field", placementWith(t, func(m map[string]any) { delete(m, "page") }), "Unexpected media placement fields"},
		{"unexpected field", placementWith(t, func(m map[string]any) { m["extra"] = true }), "Unexpected media placement fields"},
		{"page", placementWith(t, func(m map[string]any) { m["page"] = int64(0) }), "Invalid selected PDF page"},
		{"page box", placementWith(t, func(m map[string]any) { m["pagebox"] = "bigbox" }), "Unknown PDF page box"},
		{"clip", placementWith(t, func(m map[string]any) { m["clip"] = "yes" }), "Invalid media clipping flag"},
		{"matrix", placementWith(t, func(m map[string]any) { m["matrix"] = []any{1.0, 0.0, 0.0, 1.0, 0.0} }), "Invalid geometry vector"},
		{"singular matrix", placementWith(t, func(m map[string]any) {
			m["matrix"] = []any{0.0, 0.0, 0.0, 0.0, 0.0, 0.0}
		}), "Singular placement transform"},
		{"reversed box", placementWith(t, func(m map[string]any) {
			m["source_box_bp"] = []any{2.0, 0.0, 1.0, 1.0}
		}), "Reversed geometry box"},
		{"canvas width", placementWith(t, func(m map[string]any) { m["width_sp"] = int64(0) }), "Invalid media canvas dimensions"},
		{"canvas height", placementWith(t, func(m map[string]any) { m["height_sp"] = int64(1 << 40) }), "Invalid media canvas dimensions"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := run(func() { derivatives.Add(test.placement) }); got != test.want {
				t.Fatalf("failure = %q, want %q", got, test.want)
			}
		})
	}
	if asset := derivatives.Add(valid); asset["sha256"] != hexDigest(png) {
		t.Fatalf("valid placement asset %v", asset["sha256"])
	}
}

func TestConcurrentMediaInspection(t *testing.T) {
	png := syntheticPNG(4, 3)
	jpeg := syntheticJPEG(640, 480)
	pdf := []byte("%PDF-1.7\n")
	inputs := []struct {
		data     []byte
		expected map[string]any
	}{
		{png, mediaExpected(png, "image/png")},
		{jpeg, mediaExpected(jpeg, "image/jpeg")},
		{pdf, mediaExpected(pdf, "application/pdf")},
	}
	placement := placementWith(t, nil)
	var group sync.WaitGroup
	for worker := range 6 {
		group.Go(func() {
			for range 15 {
				for _, input := range inputs {
					derivatives := NewDerivatives(input.data, input.expected)
					if derivatives == nil {
						t.Errorf("worker %d inspected no media", worker)
						return
					}
				}
				derivatives := NewDerivatives(png, inputs[0].expected)
				if asset := derivatives.Add(placement); asset["sha256"] != hexDigest(png) {
					t.Errorf("worker %d placed media %v", worker, asset["sha256"])
					return
				}
			}
		})
	}
	group.Wait()
}
