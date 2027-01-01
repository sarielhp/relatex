package assets

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/pdfpage"
	"github.com/sarielhp/relatex/internal/xmltree"
)

var jpegFrames = []byte{0xc0, 0xc1, 0xc2, 0xc3, 0xc5, 0xc6, 0xc7, 0xc9, 0xca, 0xcb, 0xcd, 0xce, 0xcf}

// svgLimit: a PDF figure whose vector SVG would exceed this (dense plots: one 805 KB PDF
// became a 38 MB SVG) is drawn as a PNG at twice the browser's CSS pixel density instead.
const (
	svgLimit  = 4 * 1024 * 1024
	rasterDPI = 192
)

// oversizedPage is the message of MediaDerivatives::Oversized: a page conversion larger than
// the extraction limit.
const oversizedPage = "Selected PDF media page is excessive"

var lengthSuffix = regexp.MustCompile(`(?:pt|px)\z`)

// Derivatives is MediaDerivatives: one captured source with a representation per
// page/crop/transform placement.
type Derivatives struct {
	data  []byte
	mime  string
	png   *mediamodel.PNG
	asset *assetRecord
	pages map[[2]any][]byte
	// wide are the sources of the pages whose media box had to be widened.
	wide map[[2]any][]byte
}

// NewDerivatives is MediaDerivatives.new(bytes, expected).
func NewDerivatives(data []byte, expected map[string]any) *Derivatives {
	mime, sha := checkExpectedMedia(data, expected)
	d := &Derivatives{data: data, mime: mime, pages: map[[2]any][]byte{}, wide: map[[2]any][]byte{}}
	if d.mime == "image/png" {
		d.png = mediamodel.PNGFromBytes(data, expected)
	}
	d.asset = newAssetRecord(sha, d.metadata(), data, d.mime)
	return d
}

// Add is MediaDerivatives#add: the asset with one more placement and its display SVG.
func (d *Derivatives) Add(placement map[string]any) map[string]any {
	d.place(placement)
	return d.asset.record()
}

// place adds a placement and its display SVG to the asset.
func (d *Derivatives) place(placement map[string]any) {
	dp := decodePlacement(placement)
	if !d.asset.hasPlacement(dp.id) {
		d.asset.addDisplay(dp.id, dp.raw, d.svg(dp))
	}
}

func (d *Derivatives) metadata() assetMetadata {
	switch d.mime {
	case "image/png":
		return pngAssetMetadata(d.png)
	case "image/jpeg":
		width, height := d.jpegDimensions()
		if width <= 0 || height <= 0 || width*height > mediamodel.PixelLimit {
			fail("JPEG source exceeds pixel limit")
		}
		return jpegAssetMetadata(width, height)
	case "application/pdf":
		if !bytes.HasPrefix(d.data, []byte("%PDF-")) {
			fail("Expected a PDF media source")
		}
		return assetMetadata{}
	}
	fail("Unsupported collected media type")
	return assetMetadata{}
}

func (d *Derivatives) jpegDimensions() (int64, int64) {
	data := d.data
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		fail("Expected a JPEG source")
	}
	position := 2
	for position < len(data) {
		marker, payload, stop := jpegNextMarker(data, position)
		if stop {
			break
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd8) {
			position = payload
			continue
		}
		if payload+2 > len(data) {
			fail("Invalid JPEG segment length")
		}
		length := int(binary.BigEndian.Uint16(data[payload:]))
		if length < 2 || payload+length > len(data) {
			fail("Invalid JPEG segment length")
		}
		if bytes.IndexByte(jpegFrames, marker) >= 0 && length >= 8 {
			height := int64(binary.BigEndian.Uint16(data[payload+3:]))
			width := int64(binary.BigEndian.Uint16(data[payload+5:]))
			return width, height
		}
		position = payload + length
	}
	fail("No supported JPEG frame dimensions")
	return 0, 0
}

// jpegNextMarker reads the marker at position; payload is where its length field starts, and stop
// reports the start of the scan data or the image's end.
func jpegNextMarker(data []byte, position int) (marker byte, payload int, stop bool) {
	if data[position] != 0xff {
		fail("Invalid JPEG marker boundary")
	}
	for position < len(data) && data[position] == 0xff {
		position++
	}
	if position >= len(data) {
		fail("Invalid JPEG segment length")
	}
	marker = data[position]
	return marker, position + 1, marker == 0xda || marker == 0xd9
}

func (d *Derivatives) svg(placement decodedPlacement) []byte {
	width := placement.sourceBoxBP[2].sub(placement.sourceBoxBP[0])
	height := placement.sourceBoxBP[3].sub(placement.sourceBoxBP[1])
	var content string
	if d.mime == "application/pdf" {
		content = d.pdfContent(placement, width, height)
	} else {
		content = d.raster(width, height)
	}
	matrix := make([]string, 6)
	for index, number := range placement.matrix {
		matrix[index] = formatFloatG(number)
	}
	canvas := []string{rubyFloat(geometry.SPToBP(placement.widthSP)), rubyFloat(geometry.SPToBP(placement.heightSP))}
	clip := ""
	if placement.clip {
		vp := placement.viewportBP
		clip = "<defs><clipPath id=\"viewport\"><rect x=\"" + vp[0].String() + "\" y=\"" + vp[1].String() + "\" " +
			"width=\"" + vp[2].sub(vp[0]).String() + "\" height=\"" + vp[3].sub(vp[1]).String() + "\"/></clipPath></defs>"
		content = "<g clip-path=\"url(#viewport)\">" + content + "</g>"
	}
	svg := "<svg xmlns=\"http://www.w3.org/2000/svg\" xmlns:xlink=\"http://www.w3.org/1999/xlink\" " +
		"width=\"" + canvas[0] + "pt\" height=\"" + canvas[1] + "pt\" viewBox=\"" + d.shownPart(placement, canvas) + "\">" +
		clip + "<g transform=\"matrix(" + strings.Join(matrix, " ") + ")\">" + content + "</g></svg>"
	return mediamodel.ValidateSVG([]byte(svg))
}

// pdfContent is vector when it is a reasonable size, a raster otherwise (also when the
// vector form is beyond the extraction limit).
func (d *Derivatives) pdfContent(placement decodedPlacement, width, height svgNumber) (content string) {
	defer d.rasterWhenOversized(placement, width, height, &content)
	content = d.pdfPage(placement, width, height)
	if len(content) > svgLimit {
		return d.pdfRaster(placement, width, height)
	}
	return content
}

func (d *Derivatives) rasterWhenOversized(placement decodedPlacement, width, height svgNumber, content *string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	if !isOversizedFailure(recovered) {
		panic(recovered)
	}
	*content = d.pdfRaster(placement, width, height)
}

func imageElement(width, height svgNumber, uri string) string {
	return "<image width=\"" + width.String() + "\" height=\"" + height.String() +
		"\" preserveAspectRatio=\"none\" xlink:href=\"" + uri + "\"/>"
}

func (d *Derivatives) raster(width, height svgNumber) string {
	return imageElement(width, height, d.asset.originalURI(d.png, d.mime))
}

func (d *Derivatives) pdfPage(placement decodedPlacement, width, height svgNumber) string {
	key := [2]any{placement.page, placement.pagebox}
	page, ok := d.pages[key]
	if !ok {
		page = d.wholePage(placement, width.float64(), height.float64())
		d.pages[key] = page
	}
	root := parseREXML(string(page))
	if _, has := root.attribute("viewBox"); !has {
		size := []string{}
		for _, name := range []string{"width", "height"} {
			value, found := root.attribute(name)
			if !found {
				lookupFail("key not found: %q", name)
			}
			number, err := strconv.ParseFloat(strings.TrimSpace(lengthSuffix.ReplaceAllString(value, "")), 64)
			if err != nil {
				fail("invalid value for Float(): %q", value)
			}
			size = append(size, rubyFloat(number))
		}
		root.setAttribute("viewBox", "0 0 "+strings.Join(size, " "))
	}
	root.setAttribute("width", width.String())
	root.setAttribute("height", height.String())
	root.setAttribute("preserveAspectRatio", "none")
	var out strings.Builder
	root.write(&out)
	return out.String()
}

// pdfRaster is the page as an image; what the page leaves unpainted stays open, as in the vector form.
func (d *Derivatives) pdfRaster(placement decodedPlacement, width, height svgNumber) string {
	data := d.renderPage(placement.page, placement.pagebox, "png", []string{"-r", strconv.Itoa(rasterDPI), "-c", "rgba"})
	size := pngBytesFromRaster(data)
	return imageElement(width, height, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(data[:size]))
}

// wholePage is the drawn page, with all that is in the box TeX took.
func (d *Derivatives) wholePage(placement decodedPlacement, width, height float64) []byte {
	page := d.extractPage(placement.page, placement.pagebox)
	drawn, known := drawnSize(parseREXML(string(page)))
	if !known || !cutToMedia(drawn, width, height) {
		return page
	}
	number, err := strconv.Atoi(pageString(placement.page))
	if err != nil {
		return page
	}
	wide := pdfpage.Widened(d.data, number, placement.pagebox)
	if wide == nil {
		return page
	}
	d.wide[[2]any{placement.page, placement.pagebox}] = wide
	return d.extractPage(placement.page, placement.pagebox)
}

// extractPage: a glyph mapped to a control character is U+FFFD in the figure's data-text, which
// an XML reader could not otherwise read (fifth cohort 1457).
func (d *Derivatives) extractPage(page any, pagebox string) []byte {
	svg := xmltree.Characters(d.renderPage(page, pagebox, "svg", []string{"-O", "text=path"}))
	trace := sync.OnceValue(func() []byte { return d.renderPage(page, pagebox, "trace", nil) })
	return mediamodel.ValidateSVG(drawnFigure(inkColours(screenColours(svg), trace), trace))
}

// recoverableLine is a message mutool prints for content it repaired while drawing the page (a
// shading's stitching function beyond its limits); it then exits 1 with the page drawn.
var recoverableLine = regexp.MustCompile(`\A(?:warning|syntax error): `)

// recoveredSyntax: mutool's log holds only recoverable messages, at least one of them a syntax
// error, so its failing exit reports repaired content, not a missing page (third cohort 786).
// A document it cannot open ("format error", "cannot draw") still fails.
func recoveredSyntax(log string) bool {
	data, err := os.ReadFile(log)
	if err != nil {
		return false
	}
	syntax := false
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if !recoverableLine.MatchString(line) {
			return false
		}
		syntax = syntax || strings.HasPrefix(line, "syntax error: ")
	}
	return syntax
}

func (d *Derivatives) renderPage(page any, pagebox, format string, options []string) []byte {
	helper := command.Resolve("mutool")
	if helper == "" {
		fail("PDF media conversion requires mutool")
	}
	fingerprint := command.FileDigest(helper)
	directory := command.Scratch("media-pdf-")
	source := d.data
	if wide := d.wide[[2]any{page, pagebox}]; wide != nil {
		source = wide
	}
	if err := os.WriteFile(filepath.Join(directory, "source.pdf"), source, 0o644); err != nil {
		fail("%v", err)
	}
	box, ok := pdfpage.Boxes[pagebox]
	if !ok {
		lookupFail("key not found: %q", pagebox)
	}
	drawArgs := append([]string{"-F", format}, options...)
	// "page%d": every MuPDF series names the file by the page drawn (page3.svg); a plain name is
	// kept by 1.28 but numbered by 1.25 and earlier (Debian 13, Ubuntu 25.10's MuPDF).
	drawArgs = append(drawArgs, "-b", box, "-o", "page%d."+format, "source.pdf", pageString(page))
	args := command.MutoolDrawCommand(helper, drawArgs...)
	stage := decodeStage(command.Run(args, directory, filepath.Join(directory, "media.log"), 120*time.Second, nil))
	stage.setHelperSHA(fingerprint)
	writeJSON(filepath.Join(directory, "stage.json"), stage.raw)
	exited := stage.exited(0) || recoveredSyntax(filepath.Join(directory, "media.log"))
	if !exited || stage.timeout || command.FileDigest(helper) != fingerprint {
		fail("Selected PDF media page extraction failed")
	}
	path := filepath.Join(directory, "page"+pageString(page)+"."+format)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		fail("Selected PDF media page is missing")
	}
	if info.Size() > mediamodel.MaxBytes {
		fail(oversizedPage)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	return data
}
