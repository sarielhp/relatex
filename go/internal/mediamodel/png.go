package mediamodel

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"regexp"
	"slices"
	"strings"
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// PixelLimit is PNGImage::PIXEL_LIMIT: pixels the browser decodes, a 16384-pixel square.
const PixelLimit = 268_435_456

// MaxBytes is the largest media representation an asset holds.
const MaxBytes = 67_108_864

var pngFields = []string{"sha256", "bytes", "pixel_width", "pixel_height", "mime_type", "data_uri", "source_data_uri",
	"png_sha256", "png_bytes", "trailing_bytes"}

var pngDepths = map[byte][]byte{0: {1, 2, 4, 8, 16}, 2: {8, 16}, 3: {1, 2, 4, 8}, 4: {8, 16}, 6: {8, 16}}

var chunkName = regexp.MustCompile(`\A[A-Za-z]{4}\z`)

// PNGIdentity holds the four observed identity fields of a PNG image.
type PNGIdentity struct {
	SHA256      string
	Bytes       int64
	PixelWidth  int64
	PixelHeight int64
}

func (id PNGIdentity) toMap() map[string]any {
	return map[string]any{
		"sha256":       id.SHA256,
		"bytes":        id.Bytes,
		"pixel_width":  id.PixelWidth,
		"pixel_height": id.PixelHeight,
	}
}

// PNGInfo holds the full parsed metadata of a PNG image.
type PNGInfo struct {
	SHA256        string
	Bytes         int64
	PixelWidth    int64
	PixelHeight   int64
	MIMEType      string
	PNGBytes      int64
	TrailingBytes int64
	PNGSHA256     string
}

func (info PNGInfo) toMap() map[string]any {
	return map[string]any{
		"sha256":         info.SHA256,
		"bytes":          info.Bytes,
		"pixel_width":    info.PixelWidth,
		"pixel_height":   info.PixelHeight,
		"mime_type":      info.MIMEType,
		"png_bytes":      info.PNGBytes,
		"trailing_bytes": info.TrailingBytes,
		"png_sha256":     info.PNGSHA256,
	}
}

// PNGDescriptor is the typed form of a legacy PNG asset descriptor.
type PNGDescriptor struct {
	PNGInfo
	SourceDataURI string
	DataURI       string
}

// PNG is PNGImage: bounded static PNG syntax and byte identity.
type PNG struct {
	data     []byte
	header   []uint32
	color    byte
	hasData  bool
	closed   bool
	ended    bool
	palette  bool
	pngBytes int
	Info     PNGInfo
	Metadata map[string]any
}

func hexDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func inspectPNGHeader(data []byte) PNGIdentity {
	if len(data) < 33 || len(data) > MaxBytes || !bytes.HasPrefix(data, pngSignature) || string(data[12:16]) != "IHDR" {
		fail("Missing PNG header")
	}
	return PNGIdentity{
		SHA256:      hexDigest(data),
		Bytes:       int64(len(data)),
		PixelWidth:  int64(binary.BigEndian.Uint32(data[16:20])),
		PixelHeight: int64(binary.BigEndian.Uint32(data[20:24])),
	}
}

func parsePNG(data []byte) *PNG {
	if len(data) < 33 || len(data) > MaxBytes || !bytes.HasPrefix(data, pngSignature) {
		fail("Unsupported or oversized PNG source")
	}
	p := &PNG{data: data}
	p.scanChunks()
	p.Info = PNGInfo{
		SHA256:        hexDigest(data),
		Bytes:         int64(len(data)),
		PixelWidth:    int64(p.header[0]),
		PixelHeight:   int64(p.header[1]),
		MIMEType:      "image/png",
		PNGBytes:      int64(p.pngBytes),
		TrailingBytes: int64(len(data) - p.pngBytes),
		PNGSHA256:     hexDigest(data[:p.pngBytes]),
	}
	p.Metadata = p.Info.toMap()
	return p
}

// NewPNGTyped parses and verifies a PNG image against its expected identity.
func NewPNGTyped(data []byte, expected PNGIdentity) *PNG {
	p := parsePNG(data)
	if p.Info.SHA256 != expected.SHA256 || p.Info.Bytes != expected.Bytes ||
		p.Info.PixelWidth != expected.PixelWidth || p.Info.PixelHeight != expected.PixelHeight {
		fail("PNG bytes differ from observed source identity")
	}
	return p
}

// DescriptorTyped returns the typed PNGDescriptor for this PNG.
func (p *PNG) DescriptorTyped() PNGDescriptor {
	return PNGDescriptor{
		PNGInfo:       p.Info,
		SourceDataURI: pngPrefix + base64.StdEncoding.EncodeToString(p.data),
		DataURI:       pngPrefix + base64.StdEncoding.EncodeToString(p.data[:p.pngBytes]),
	}
}

const pngPrefix = "data:image/png;base64,"

type base64Error string

func (e base64Error) Error() string { return string(e) }

// strictDecode is Base64.strict_decode64: no line breaks, canonical padding.
func strictDecode(text string) ([]byte, error) {
	if strings.ContainsAny(text, "\r\n") {
		return nil, base64Error("invalid base64")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(text)
	if err != nil {
		return nil, base64Error("invalid base64")
	}
	return data, nil
}

func (p *PNG) scanChunks() {
	offset := 8
	chunks := 0
	for offset < len(p.data) {
		if offset+12 > len(p.data) {
			fail("Truncated PNG chunk")
		}
		length := int(binary.BigEndian.Uint32(p.data[offset:]))
		if offset+12+length > len(p.data) || length < 0 {
			fail("Oversized PNG chunk")
		}
		name := p.data[offset+4 : offset+8]
		payload := p.data[offset+8 : offset+8+length]
		crc := binary.BigEndian.Uint32(p.data[offset+8+length:])
		if !chunkName.Match(name) || crc32.ChecksumIEEE(p.data[offset+4:offset+8+length]) != crc {
			fail("Invalid PNG chunk checksum or type")
		}
		p.chunk(string(name), payload)
		offset += 12 + length
		if p.ended {
			p.pngBytes = offset
			break
		}
		chunks++
		if chunks > 4096 {
			fail("Excessive PNG chunk inventory")
		}
	}
	if !p.ended || !p.hasData || (p.color == 3 && !p.palette) {
		fail("Incomplete PNG image")
	}
}

func (p *PNG) chunk(name string, payload []byte) {
	if p.header == nil && name != "IHDR" {
		fail("PNG must start with IHDR")
	}
	switch name {
	case "IHDR":
		p.readHeader(payload)
	case "PLTE":
		if p.palette || p.hasData || len(payload) == 0 || len(payload) > 768 || len(payload)%3 > 0 {
			fail("Invalid PNG palette")
		}
		p.palette = true
	case "IDAT":
		if p.closed {
			fail("Noncontiguous PNG data")
		}
		p.hasData = true
	case "IEND":
		if len(payload) != 0 || !p.hasData {
			fail("Invalid PNG end marker")
		}
		p.ended = true
	default:
		p.ancillary(name, payload)
	}
}

func (p *PNG) ancillary(name string, payload []byte) {
	if (name[0] >= 'A' && name[0] <= 'Z') || slices.Contains([]string{"acTL", "fcTL", "fdAT"}, name) {
		fail("Unsupported PNG critical or animated data")
	}
	// Browsers apply an EXIF orientation that the PDF ignores; only the default is safe.
	if name == "eXIf" {
		if orientation, found := exifOrientation(payload); found && orientation != 1 {
			fail("Unsupported PNG EXIF orientation")
		}
	}
	if p.hasData {
		p.closed = true
	}
}

// exifOrientation is the Orientation tag (0x0112) of the first TIFF image directory.
func exifOrientation(payload []byte) (uint16, bool) {
	if len(payload) < 2 {
		fail("Malformed PNG EXIF data")
	}
	var order binary.ByteOrder
	switch string(payload[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		fail("Malformed PNG EXIF data")
	}
	if len(payload) < 8 || order.Uint16(payload[2:]) != 42 {
		fail("Malformed PNG EXIF data")
	}
	directory := int(order.Uint32(payload[4:]))
	if directory < 0 || directory+2 > len(payload) {
		fail("Malformed PNG EXIF data")
	}
	count := int(order.Uint16(payload[directory:]))
	if len(payload) < directory+2+count*12 {
		fail("Malformed PNG EXIF data")
	}
	for index := range count {
		entry := payload[directory+2+index*12:]
		if order.Uint16(entry) == 0x0112 {
			return order.Uint16(entry[8:]), true
		}
	}
	return 0, false
}

func (p *PNG) readHeader(payload []byte) {
	if p.header != nil || len(payload) != 13 {
		fail("Duplicate or malformed PNG header")
	}
	width, height := binary.BigEndian.Uint32(payload), binary.BigEndian.Uint32(payload[4:])
	depth, color, compression, filter, interlace := payload[8], payload[9], payload[10], payload[11], payload[12]
	p.header = []uint32{width, height}
	p.color = color
	if width == 0 || height == 0 || uint64(width)*uint64(height) > PixelLimit || !slices.Contains(pngDepths[color], depth) ||
		compression != 0 || filter != 0 || interlace > 1 {
		fail("Unsupported PNG header geometry or encoding")
	}
}
