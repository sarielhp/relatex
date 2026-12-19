package assets

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Stage failure handling, canonical JSON writing, and
// decoding/writing the untyped reading, document, placement, and command maps owned by other packages.

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func lookupFail(format string, args ...any) {
	panic(stagefail.Failure{Message: fmt.Sprintf(format, args...), Lookup: true})
}

func isOversizedFailure(recovered any) bool {
	failure, ok := recovered.(stagefail.Failure)
	return ok && failure.Message == oversizedPage
}

func formatFloatG(value float64) string { return rubynum.FormatG(value, 12) }

// writeJSON is Relatex.write_json for evidence files beside a capture: indented JSON with
// Ruby's numbers. Keys are sorted, where Ruby keeps insertion order; readers parse it.
func writeJSON(path string, value any) {
	if err := canonjson.WriteFile(path, value); err != nil {
		stagefail.Fail("%v", err)
	}
}

func mustField(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func mustObj(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func mustArr(v any) []any {
	list, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return list
}

func mustStr(v any) string {
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

func mustInt64(v any) int64 {
	n, ok := v.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", v)
	}
	return n
}

func fieldObj(m map[string]any, key string) map[string]any { return mustObj(mustField(m, key)) }
func fieldArr(m map[string]any, key string) []any          { return mustArr(mustField(m, key)) }
func fieldStr(m map[string]any, key string) string         { return mustStr(mustField(m, key)) }
func fieldInt(m map[string]any, key string) int64          { return mustInt64(mustField(m, key)) }

// svgNumber preserves whether a JSON coordinate was an integer or a float so SVG attributes keep
// Ruby's formatting ("10" vs "10.0").
type svgNumber struct {
	i       int64
	f       float64
	isFloat bool
}

func decodeSVGNumber(value any) svgNumber {
	if integer, ok := value.(int64); ok {
		return svgNumber{i: integer}
	}
	number, ok := canonjson.AsNumber(value)
	if !ok {
		stagefail.Fail("can't convert %T into Float", value)
	}
	return svgNumber{f: number, isFloat: true}
}

func (n svgNumber) sub(other svgNumber) svgNumber {
	if !n.isFloat && !other.isFloat {
		return svgNumber{i: n.i - other.i}
	}
	return svgNumber{f: n.float64() - other.float64(), isFloat: true}
}

func (n svgNumber) float64() float64 {
	if n.isFloat {
		return n.f
	}
	return float64(n.i)
}

func (n svgNumber) String() string {
	if !n.isFloat {
		return strconv.FormatInt(n.i, 10)
	}
	return rubyFloat(n.f)
}

func rubyFloat(value float64) string {
	text, err := canonjson.Marshal(value)
	if err != nil {
		fail("%v", err)
	}
	return string(text)
}

// helperInfo is the decoded identity of a sandboxed helper executable.
type helperInfo struct {
	path, sha256 string
	raw          map[string]any
}

func decodeHelper(m map[string]any) helperInfo {
	sha, _ := m["sha256"].(string)
	return helperInfo{path: fieldStr(m, "path"), sha256: sha, raw: m}
}

// stageInfo is the decoded outcome of command.Run.
type stageInfo struct {
	exit    int64
	hasExit bool
	timeout bool
	raw     map[string]any
}

func decodeStage(m map[string]any) stageInfo {
	info := stageInfo{timeout: m["timeout"] == true, raw: m}
	if value, ok := canonjson.AsNumber(m["exit"]); ok {
		info.exit = int64(value)
		info.hasExit = float64(info.exit) == value
	}
	return info
}

func (s stageInfo) exited(code int64) bool { return s.hasExit && s.exit == code }

func (s stageInfo) setHelperSHA(sha string) { s.raw["helper_sha256"] = sha }

func pageCountProofMap(digest string, pages int64, helper helperInfo, stage stageInfo) map[string]any {
	return map[string]any{"pdf_sha256": digest, "pages": pages, "helper": helper.raw, "stage": stage.raw}
}

// documentFontItem is one entry from document["fonts"]["items"].
type documentFontItem struct {
	names    []string
	generic  string
	families []string
}

func decodeDocumentFonts(document map[string]any) []documentFontItem {
	documentFonts, _ := document["fonts"].(map[string]any)
	items, _ := documentFonts["items"].([]any)
	result := make([]documentFontItem, 0, len(items))
	for _, value := range items {
		item := mustObj(value)
		names := []string{}
		if text, ok := item["postscript_name"].(string); ok && text != "" {
			names = append(names, text)
		}
		if more, ok := item["postscript_names"].([]any); ok {
			for _, name := range more {
				if text, ok := name.(string); ok && text != "" {
					names = append(names, text)
				}
			}
		}
		generic, _ := item["generic"].(string)
		rawFamilies, _ := item["families"].([]any)
		result = append(result, documentFontItem{names: names, generic: generic, families: stringSlice(rawFamilies)})
	}
	return result
}

func stringSlice(values []any) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok && text != "" {
			out = append(out, text)
		}
	}
	return out
}

// pictureDisplay is one display:* representation of a cropped picture asset.
type pictureDisplay struct {
	key       string
	svg       []byte
	placement any
}

// pictureAssetRef is one picture asset in document["assets"]["items"].
type pictureAssetRef struct {
	sha string
	raw map[string]any
}

func decodePictureAssets(document map[string]any, crops map[string][]byte) []pictureAssetRef {
	items, _ := fieldObj(document, "assets")["items"].(map[string]any)
	shas := []string{}
	for name, data := range crops {
		sha := hexDigest(data)
		if _, ok := items[sha]; ok && strings.HasPrefix(name, "rendered/") && !slices.Contains(shas, sha) {
			shas = append(shas, sha)
		}
	}
	slices.Sort(shas)
	refs := make([]pictureAssetRef, len(shas))
	for index, sha := range shas {
		refs[index] = pictureAssetRef{sha: sha, raw: mustObj(items[sha])}
	}
	return refs
}

func (a pictureAssetRef) readDisplays() ([]byte, []pictureDisplay) {
	representations := fieldObj(a.raw, "representations")
	crop := mediamodel.DataURIBytes(fieldStr(fieldObj(representations, "original"), "data_uri"))
	keys := make([]string, 0, len(representations))
	for key := range representations {
		if strings.HasPrefix(key, "display:") {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	displays := make([]pictureDisplay, len(keys))
	for index, key := range keys {
		rep := mustObj(representations[key])
		displays[index] = pictureDisplay{
			key:       key,
			svg:       mediamodel.DataURIBytes(fieldStr(rep, "data_uri")),
			placement: rep["placement"],
		}
	}
	return crop, displays
}

func (a pictureAssetRef) writeDisplays(replaced []pictureDisplay) {
	representations := fieldObj(a.raw, "representations")
	for _, display := range replaced {
		encoded := mediamodel.Encoded(display.svg, "image/svg+xml")
		encoded["placement"] = display.placement
		representations[display.key] = encoded
	}
}

// renderedSpan is a rendered_graphic span in a reading, decoded once for cropping or ORCID replacement.
type renderedSpan struct {
	id              string
	page            int64
	depthSP         int64
	regionSP        [4]int64
	hasExternalLink bool
	externalLink    any
	raw             map[string]any
}

func decodeRenderedSpans(reading map[string]any) []renderedSpan {
	blocks := fieldArr(reading, "blocks")
	for _, note := range fieldArr(fieldObj(reading, "notes"), "notes") {
		blocks = append(slices.Clip(blocks), fieldArr(mustObj(note), "blocks")...)
	}
	spans := []renderedSpan{}
	for _, block := range blocks {
		for _, raw := range inline.OfType(fieldArr(mustObj(block), "content"), "rendered_graphic") {
			spans = append(spans, decodeRenderedSpan(raw))
		}
	}
	return spans
}

func decodeRenderedSpan(raw map[string]any) renderedSpan {
	span := renderedSpan{raw: raw}
	if id, ok := raw["id"].(string); ok {
		span.id = id
	}
	if page, ok := raw["page"].(int64); ok {
		span.page = page
	}
	if depth, ok := raw["depth_sp"].(int64); ok {
		span.depthSP = depth
	}
	if list, ok := raw["region_sp"].([]any); ok && len(list) == 4 {
		for index := range 4 {
			if value, isInt := list[index].(int64); isInt {
				span.regionSP[index] = value
			}
		}
	}
	span.externalLink, span.hasExternalLink = raw["external_link"]
	return span
}

func (s renderedSpan) requireRegionFloat() [4]float64 {
	region := fieldArr(s.raw, "region_sp")
	var box [4]float64
	for index := range 4 {
		box[index], _ = canonjson.AsNumber(region[index])
	}
	return box
}

func (s renderedSpan) requireRegionAndDepth() ([4]int64, int64) {
	region := fieldArr(s.raw, "region_sp")
	var box [4]int64
	for index := range 4 {
		box[index] = mustInt64(region[index])
	}
	return box, fieldInt(s.raw, "depth_sp")
}

func (s renderedSpan) requirePage() int64 { return fieldInt(s.raw, "page") }

func (s renderedSpan) requireID() string { return fieldStr(s.raw, "id") }

func (s renderedSpan) replaceWithOrcid(sha string, byteLen int64, placement map[string]any) {
	id := mustField(s.raw, "id")
	for key := range s.raw {
		delete(s.raw, key)
	}
	maps.Copy(s.raw, map[string]any{"type": "image", "id": id, "filename": links.OrcidSource, "sha256": sha,
		"bytes": byteLen, "mime_type": "application/pdf", "placement": placement,
		"width_sp": placement["width_sp"], "height_sp": placement["height_sp"], "depth_sp": placement["depth_sp"],
		"external_link": s.externalLink})
}

func (s renderedSpan) replaceWithRendered(data []byte, placement map[string]any) string {
	sha := hexDigest(data)
	from := map[string]any{}
	for _, key := range []string{"page", "graphic"} {
		if value, ok := s.raw[key]; ok {
			from[key] = value
		}
	}
	id := mustField(s.raw, "id")
	for key := range s.raw {
		delete(s.raw, key)
	}
	filename := "rendered/" + sha + ".pdf"
	replacement := map[string]any{"type": "image", "id": id, "filename": filename, "sha256": sha,
		"bytes": int64(len(data)), "mime_type": "application/pdf", "placement": placement, "width_sp": placement["width_sp"],
		"height_sp": placement["height_sp"], "depth_sp": placement["depth_sp"], "rendered_from": from}
	maps.Copy(s.raw, replacement)
	return filename
}

func makePlacement(sourceWidth, sourceHeight, widthSP, heightSP, depthSP int64) map[string]any {
	identity := []any{1.0, 0.0, 0.0, 1.0, 0.0, 0.0}
	box := []any{int64(0), int64(0), sourceWidth, sourceHeight}
	data := map[string]any{"schema_version": mediamodel.PlacementVersion, "page": int64(1), "pagebox": "mediabox",
		"source_box_bp": box, "viewport_bp": box, "clip": false, "matrix": identity,
		"width_sp": widthSP, "height_sp": heightSP, "depth_sp": depthSP, "operations": []any{}}
	id, err := canonjson.Digest(data)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	data["id"] = id
	mediamodel.ValidatePlacement(data)
	return data
}

// readingImage is one image span decoded from a reading.
type readingImage struct {
	hasPlacement bool
	raw          map[string]any
}

func decodeReadingImages(reading map[string]any) []readingImage {
	blocks := fieldArr(reading, "blocks")
	for _, note := range fieldArr(fieldObj(reading, "notes"), "notes") {
		blocks = append(slices.Clip(blocks), fieldArr(mustObj(note), "blocks")...)
	}
	content := []any{}
	for _, block := range blocks {
		content = append(content, fieldArr(mustObj(block), "content")...)
	}
	images := []readingImage{}
	for _, span := range inline.Deep(content) {
		if mustField(span, "type") == "image" {
			_, placed := span["placement"]
			images = append(images, readingImage{hasPlacement: placed, raw: span})
		}
	}
	return images
}

func (img readingImage) fetchSHA() string      { return fieldStr(img.raw, "sha256") }
func (img readingImage) fetchFilename() string { return fieldStr(img.raw, "filename") }
func (img readingImage) fetchPlacement() map[string]any {
	return fieldObj(img.raw, "placement")
}

func (img readingImage) matchesBytes(data []byte) bool {
	return canonjson.Equal(int64(len(data)), mustField(img.raw, "bytes")) && hexDigest(data) == mustField(img.raw, "sha256")
}

func (img readingImage) sameMime(other readingImage) bool {
	return canonjson.Equal(mustField(img.raw, "mime_type"), mustField(other.raw, "mime_type"))
}

func (img readingImage) isSimplePNG() bool {
	return mustField(img.raw, "mime_type") == "image/png" && mediamodel.SimplePlacement(fieldObj(img.raw, "placement"))
}

func (img readingImage) matchesPNGMetadata(png *mediamodel.PNG) bool {
	for _, key := range []string{"sha256", "bytes", "pixel_width", "pixel_height"} {
		declared, has := img.raw[key]
		if !has || !canonjson.Equal(png.Metadata[key], declared) {
			return false
		}
	}
	return true
}

// decodedPlacement is a validated media placement decoded into typed geometry.
type decodedPlacement struct {
	id          string
	page        any
	pagebox     string
	sourceBoxBP [4]svgNumber
	viewportBP  [4]svgNumber
	clip        bool
	matrix      [6]float64
	widthSP     float64
	heightSP    float64
	raw         map[string]any
}

func decodePlacement(placement map[string]any) decodedPlacement {
	mediamodel.ValidatePlacement(placement)
	box := fieldArr(placement, "source_box_bp")
	vp := fieldArr(placement, "viewport_bp")
	mat := fieldArr(placement, "matrix")
	dp := decodedPlacement{
		id:      fieldStr(placement, "id"),
		page:    mustField(placement, "page"),
		pagebox: fieldStr(placement, "pagebox"),
		clip:    mustField(placement, "clip") == true,
		raw:     placement,
	}
	for index := range 4 {
		dp.sourceBoxBP[index] = decodeSVGNumber(box[index])
		dp.viewportBP[index] = decodeSVGNumber(vp[index])
	}
	for index := range 6 {
		number, ok := canonjson.AsNumber(mat[index])
		if !ok {
			stagefail.Fail("can't convert %T into Float", mat[index])
		}
		dp.matrix[index] = number
	}
	dp.widthSP, _ = canonjson.AsNumber(mustField(placement, "width_sp"))
	dp.heightSP, _ = canonjson.AsNumber(mustField(placement, "height_sp"))
	return dp
}

func pageString(page any) string { return decodeSVGNumber(page).String() }

func checkExpectedMedia(data []byte, expected map[string]any) (string, any) {
	if !canonjson.Equal(int64(len(data)), mustField(expected, "bytes")) || hexDigest(data) != mustField(expected, "sha256") {
		stagefail.Fail("Media source bytes differ from collected identity")
	}
	return fieldStr(expected, "mime_type"), mustField(expected, "sha256")
}

type assetMetadata struct {
	hasPixelSize  bool
	pixelWidth    any
	pixelHeight   any
	hasTrailing   bool
	trailingBytes any
}

func (m assetMetadata) record() map[string]any {
	out := map[string]any{}
	if m.hasPixelSize {
		out["pixel_width"] = m.pixelWidth
		out["pixel_height"] = m.pixelHeight
	}
	if m.hasTrailing {
		out["trailing_bytes"] = m.trailingBytes
	}
	return out
}

type assetRecord struct {
	schemaVersion   string
	sha256          any
	metadata        assetMetadata
	placements      map[string]map[string]any
	representations map[string]mediamodel.Representation
}

func newAssetRecord(sha any, metadata assetMetadata, data []byte, mime string) *assetRecord {
	return &assetRecord{
		schemaVersion: mediamodel.MediaVersion,
		sha256:        sha,
		metadata:      metadata,
		placements:    map[string]map[string]any{},
		representations: map[string]mediamodel.Representation{
			"original": mediamodel.EncodedTyped(data, mime),
		},
	}
}

func pngAssetMetadata(png *mediamodel.PNG) assetMetadata {
	return assetMetadata{
		hasPixelSize:  true,
		pixelWidth:    png.Metadata["pixel_width"],
		pixelHeight:   png.Metadata["pixel_height"],
		hasTrailing:   true,
		trailingBytes: png.Metadata["trailing_bytes"],
	}
}

func jpegAssetMetadata(width, height int64) assetMetadata {
	return assetMetadata{
		hasPixelSize: true,
		pixelWidth:   width,
		pixelHeight:  height,
	}
}

func (a *assetRecord) hasPlacement(id string) bool {
	_, ok := a.placements[id]
	return ok
}

func (a *assetRecord) addDisplay(id string, placement map[string]any, svg []byte) {
	a.placements[id] = placement
	rep := mediamodel.EncodedTyped(svg, "image/svg+xml")
	rep.Placement = id
	rep.HasPlacement = true
	a.representations["display:"+id] = rep
}

func (a *assetRecord) originalURI(png *mediamodel.PNG, mime string) string {
	item := a.representations["original"]
	if png != nil {
		item = mediamodel.EncodedTyped(mediamodel.DataURIBytes(fieldStr(png.Descriptor(), "data_uri")), mime)
	}
	return item.DataURI
}

func (a *assetRecord) record() map[string]any {
	placements := make(map[string]any, len(a.placements))
	for id, placement := range a.placements {
		placements[id] = placement
	}
	reps := make(map[string]any, len(a.representations))
	for key, rep := range a.representations {
		entry := map[string]any{
			"mime_type": rep.MIMEType,
			"sha256":    rep.SHA256,
			"bytes":     rep.Bytes,
			"data_uri":  rep.DataURI,
		}
		if rep.HasPlacement {
			entry["placement"] = rep.Placement
		}
		reps[key] = entry
	}
	return map[string]any{
		"schema_version":  a.schemaVersion,
		"sha256":          a.sha256,
		"metadata":        a.metadata.record(),
		"placements":      placements,
		"representations": reps,
	}
}

func pngBytesFromRaster(data []byte) int64 {
	png := mediamodel.PNGFromBytes(data, map[string]any{})
	return mustInt64(png.Metadata["png_bytes"])
}

func roundSP(bp int64) int64 { return int64(math.Round(float64(bp) * spPerBP)) }
