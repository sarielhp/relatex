package mediamodel

import (
	"fmt"
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// The single stage boundary for package mediamodel: stagefail.Failure propagation and
// map[string]any adapters for callers not yet on typed structs.

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func lookupFail(message string) { panic(stagefail.Failure{Message: message, Lookup: true}) }

// NewMediaAsset is MediaAsset.new(descriptor): a media-1 descriptor, or a legacy PNG one.
func NewMediaAsset(descriptor map[string]any) *MediaAsset {
	raw := mediaDescriptor(descriptor)
	asset := decodeAsset(raw)
	asset.raw = raw
	asset.validate()
	return &MediaAsset{Data: raw, Typed: asset}
}

// ValidatedAsset is an asset of a document whose assets were validated (ValidatePNGAssets): what one use of it shows is looked up without
// a look at all the others. A book has one picture in 425 places (books/0003).
func ValidatedAsset(descriptor map[string]any) *MediaAsset {
	return &MediaAsset{Data: mediaDescriptor(descriptor)}
}

func mediaDescriptor(descriptor map[string]any) map[string]any {
	if descriptor["schema_version"] != MediaVersion {
		return legacyPNGMap(descriptor)
	}
	return descriptor
}

// Encoded is MediaAsset.encoded.
func Encoded(data []byte, mime string) map[string]any {
	return representationToMap(EncodedTyped(data, mime))
}

// Representation is MediaAsset#representation; placement is nil for the asset itself.
func (a *MediaAsset) Representation(format string, placement map[string]any) map[string]any {
	if a.Data != nil {
		return a.representationMap(format, placement)
	}
	var typed *Placement
	if placement != nil {
		p := decodePlacement(placement)
		typed = &p
	}
	return representationToMap(a.RepresentationTyped(format, typed))
}

func (a *MediaAsset) representationMap(format string, placement map[string]any) map[string]any {
	representations := mapField(a.Data, "representations")
	if placement != nil {
		ValidatePlacement(placement)
		id := strField(placement, "id")
		retained, ok := mapField(a.Data, "placements")[id]
		if !ok {
			lookupFail(fmt.Sprintf("key not found: %q", id))
		}
		if !canonjson.Equal(retained, placement) {
			fail("Media placement differs from its derivative")
		}
		// One display form serves every target; older models stored it once per target.
		if item, hasItem := representations[format+":"+id]; hasItem {
			return asMapVal(item)
		}
		return mapField(representations, "display:"+id)
	}
	if item, ok := representations[format]; ok {
		return asMapVal(item)
	}
	original := mapField(representations, "original")
	if format != "original" && original["mime_type"] == "application/pdf" {
		fail("Media %s has no %s representation", strField(a.Data, "sha256"), format)
	}
	return original
}

// RepresentationFor validates placement (when non-nil) and returns the typed representation for format.
func (a *MediaAsset) RepresentationFor(format string, placement map[string]any) Representation {
	return decodeRepresentation(a.Representation(format, placement))
}

// Bytes is MediaAsset#bytes: the verified bytes of one representation.
func (a *MediaAsset) Bytes(item map[string]any) []byte {
	return decodeMedia(decodeRepresentation(item))
}

// Materialize is MediaAsset#materialize: the representation's file in directory, under the
// name the writer gave it (a figure's source, decision 068), or its content name when the
// name is empty.
func (a *MediaAsset) Materialize(directory, format string, placement map[string]any, name string) string {
	item := a.Representation(format, placement)
	return materializeRepresentation(directory, decodeRepresentation(item), name)
}

func decodeAsset(raw map[string]any) *Asset {
	if anyField(raw, "schema_version") != MediaVersion {
		fail("Unknown media schema")
	}
	rawReps, ok := anyField(raw, "representations").(map[string]any)
	if !ok || len(rawReps) == 0 {
		fail("Media has no representations")
	}
	originalRaw := mapField(rawReps, "original")
	sha := anyField(raw, "sha256")
	if !canonjson.Equal(sha, anyField(originalRaw, "sha256")) {
		fail("Media source identity differs from original representation")
	}
	reps := make(map[string]Representation, len(rawReps))
	for key, item := range rawReps {
		reps[key] = decodeRepresentation(asMapVal(item))
	}
	placements := map[string]Placement{}
	if rawPlacements, has := raw["placements"].(map[string]any); has {
		for id, value := range rawPlacements {
			placementMap := asMapVal(value)
			ValidatePlacement(placementMap)
			if anyField(placementMap, "id") != id {
				fail("Media placement inventory differs")
			}
			placements[id] = decodePlacement(placementMap)
		}
	}
	shaStr, _ := sha.(string)
	metadata, _ := raw["metadata"].(map[string]any)
	return &Asset{
		SchemaVersion:   MediaVersion,
		SHA256:          shaStr,
		Metadata:        metadata,
		Placements:      placements,
		Representations: reps,
	}
}

func decodeRepresentation(item map[string]any) Representation {
	mime := strField(item, "mime_type")
	uri, ok := anyField(item, "data_uri").(string)
	if !ok {
		fail("Media MIME and data URI differ")
	}
	size, isInt := anyField(item, "bytes").(int64)
	if !isInt || size < 1 || size > MaxBytes {
		fail("Media representation exceeds limit")
	}
	sha, _ := item["sha256"].(string)
	placement, hasPlacement := item["placement"]
	placementID, _ := placement.(string)
	return Representation{
		MIMEType:     mime,
		SHA256:       sha,
		Bytes:        size,
		DataURI:      uri,
		Placement:    placementID,
		HasPlacement: hasPlacement,
	}
}

func representationToMap(rep Representation) map[string]any {
	m := map[string]any{
		"mime_type": rep.MIMEType,
		"sha256":    rep.SHA256,
		"bytes":     rep.Bytes,
		"data_uri":  rep.DataURI,
	}
	if rep.HasPlacement {
		m["placement"] = rep.Placement
	}
	return m
}

func legacyPNGMap(descriptor map[string]any) map[string]any {
	ValidatePNGDescriptor(descriptor)
	source := DataURIBytes(strField(descriptor, "source_data_uri"))
	display := DataURIBytes(strField(descriptor, "data_uri"))
	representation := Encoded(display, "image/png")
	metadata := map[string]any{}
	for _, key := range []string{"pixel_width", "pixel_height", "trailing_bytes"} {
		if value, ok := descriptor[key]; ok {
			metadata[key] = value
		}
	}
	return map[string]any{
		"schema_version": MediaVersion,
		"sha256":         anyField(descriptor, "sha256"),
		"metadata":       metadata,
		"representations": map[string]any{
			"original": Encoded(source, "image/png"),
			"html":     representation,
			"markdown": representation,
			"typst":    representation,
		},
	}
}

// ValidatePNGAssets is PaperPNGAssets.validate!(assets, images): the document's asset inventory
// holds exactly the retained images' assets, each verified against its bytes.
func ValidatePNGAssets(assets map[string]any, images []map[string]any) {
	if len(images) == 0 && keysMatch(assets, []string{"status"}) && assets["status"] == "unverified" {
		return
	}
	items, isMap := assets["items"].(map[string]any)
	if !keysMatch(assets, []string{"items", "status"}) || assets["status"] != "source_verified" || !isMap {
		fail("Paper images require verified source assets")
	}
	imageAssets := make([]string, len(images))
	for i, image := range images {
		imageAssets[i] = strField(image, "asset")
	}
	keys := checkAssetInventoryKeys(items, imageAssets)
	for _, digest := range keys {
		descriptor := asMapVal(items[digest])
		if anyField(descriptor, "sha256") != digest {
			fail("Paper asset digest key mismatch")
		}
		if descriptor["schema_version"] == MediaVersion {
			NewMediaAsset(descriptor)
		} else {
			ValidatePNGDescriptor(descriptor)
		}
	}
}

// SimplePlacement is MediaPlacement.simple?: a whole first page, unclipped, untransformed,
// on the baseline.
func SimplePlacement(data map[string]any) bool {
	ValidatePlacement(data)
	return SimplePlacementTyped(decodePlacement(data))
}

// ValidatePlacement is MediaPlacement.validate!.
func ValidatePlacement(data map[string]any) {
	if !keysMatch(data, placementFields) {
		fail("Unexpected media placement fields")
	}
	if anyField(data, "schema_version") != PlacementVersion {
		fail("Unknown media placement version")
	}
	withoutID := map[string]any{}
	for key, value := range data {
		if key != "id" {
			withoutID[key] = value
		}
	}
	if anyField(data, "id") != digest(withoutID) {
		fail("Media placement identity differs")
	}
	if !canonjson.PositiveInt(anyField(data, "page")) {
		fail("Invalid selected PDF page")
	}
	if !slices.Contains([]any{"mediabox", "cropbox", "bleedbox", "trimbox", "artbox"}, anyField(data, "pagebox")) {
		fail("Unknown PDF page box")
	}
	if clip := anyField(data, "clip"); clip != true && clip != false {
		fail("Invalid media clipping flag")
	}
	geometry.Inverse(geometry.Numbers(listField(data, "matrix"), 6))
	geometry.Box(listField(data, "source_box_bp"))
	geometry.Box(listField(data, "viewport_bp"))
	for _, key := range []string{"width_sp", "height_sp"} {
		value, ok := anyField(data, key).(int64)
		if !ok || value < 1 || value > 1_073_741_823 {
			fail("Invalid media canvas dimensions")
		}
	}
	if !canonjson.IsInt(anyField(data, "depth_sp")) {
		fail("Invalid media baseline")
	}
	validateRawOperations(anyField(data, "operations"))
}

func validateRawOperations(value any) {
	operations, ok := value.([]any)
	if !ok || len(operations) > 32 {
		fail("Excessive or invalid media operations")
	}
	for _, item := range operations {
		operation := asMapVal(item)
		fields, known := operationFields[strField(operation, "kind")]
		if !known {
			fail("Unknown media operation")
		}
		if !keysMatch(operation, fields) {
			fail("Unexpected native media operation fields")
		}
		for _, key := range fields[1:] {
			number, isNumber := canonjson.AsNumber(operation[key])
			if !isNumber || math.IsInf(number, 0) || math.IsNaN(number) || math.Abs(number) > 1_073_741_823 {
				fail("Invalid native media operation coordinate")
			}
		}
	}
}

func decodePlacement(data map[string]any) Placement {
	page, _ := data["page"].(int64)
	pageBox, _ := data["pagebox"].(string)
	clip, _ := data["clip"].(bool)
	widthSP, _ := data["width_sp"].(int64)
	heightSP, _ := data["height_sp"].(int64)
	depthNum, _ := canonjson.AsNumber(data["depth_sp"])
	id, _ := data["id"].(string)
	version, _ := data["schema_version"].(string)
	rawOps, _ := data["operations"].([]any)
	ops := make([]Operation, 0, len(rawOps))
	for _, item := range rawOps {
		opMap := asMapVal(item)
		kind := strField(opMap, "kind")
		fields := map[string]float64{}
		for k, v := range opMap {
			if k == "kind" {
				continue
			}
			n, _ := canonjson.AsNumber(v)
			fields[k] = n
		}
		ops = append(ops, Operation{Kind: kind, Fields: fields})
	}
	return Placement{
		SchemaVersion: version,
		Page:          page,
		PageBox:       pageBox,
		SourceBoxBP:   decodeFloatSlice(listField(data, "source_box_bp")),
		ViewportBP:    decodeFloatSlice(listField(data, "viewport_bp")),
		Clip:          clip,
		Matrix:        decodeFloatSlice(listField(data, "matrix")),
		WidthSP:       widthSP,
		HeightSP:      heightSP,
		DepthSP:       int64(depthNum),
		DepthNonZero:  depthNum != 0,
		Operations:    ops,
		ID:            id,
	}
}

func decodeFloatSlice(items []any) []float64 {
	out := make([]float64, len(items))
	for i, v := range items {
		n, _ := canonjson.AsNumber(v)
		out[i] = n
	}
	return out
}

// PNGFromBytes is PNGImage.from_bytes: the declared identity fields of expected must match.
func PNGFromBytes(data []byte, expected map[string]any) *PNG {
	id := inspectPNGHeader(data)
	for key, value := range id.toMap() {
		if declared, ok := expected[key]; ok && !canonjson.Equal(declared, value) {
			fail("PNG media identity differs")
		}
	}
	return NewPNGTyped(data, id)
}

// NewPNG is PNGImage.new(bytes, expected:).
func NewPNG(data []byte, expected map[string]any) *PNG {
	p := parsePNG(data)
	for _, key := range []string{"sha256", "bytes", "pixel_width", "pixel_height"} {
		if !canonjson.Equal(p.Metadata[key], expected[key]) {
			fail("PNG bytes differ from observed source identity")
		}
	}
	return p
}

// Descriptor is PNGImage#descriptor.
func (p *PNG) Descriptor() map[string]any {
	d := p.DescriptorTyped()
	result := p.Info.toMap()
	result["source_data_uri"] = d.SourceDataURI
	result["data_uri"] = d.DataURI
	return result
}

// ValidatePNGDescriptor is PNGImage.validate_descriptor!.
func ValidatePNGDescriptor(data map[string]any) map[string]any {
	valid := data != nil && keysMatch(data, pngFields) && data["mime_type"] == "image/png"
	for _, key := range []string{"data_uri", "source_data_uri"} {
		text, ok := data[key].(string)
		valid = valid && ok && len(text) >= len(pngPrefix) && text[:len(pngPrefix)] == pngPrefix
	}
	if !valid {
		fail("Invalid PNG asset descriptor")
	}
	sourceURI, ok := data["source_data_uri"].(string)
	if !ok {
		fail("Invalid PNG asset descriptor")
	}
	source, err := strictDecode(sourceURI[len(pngPrefix):])
	if err != nil {
		fail("Invalid PNG asset encoding: %s", err.Error())
	}
	if !canonjson.Equal(NewPNG(source, data).Descriptor(), data) {
		fail("Noncanonical PNG asset encoding")
	}
	return data
}

func keysMatch(m map[string]any, names []string) bool {
	if len(m) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := m[name]; !ok {
			return false
		}
	}
	return true
}

func anyField(m map[string]any, key string) any {
	val, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return val
}

func asMapVal(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		fail("expected an object, got %T", v)
	}
	return m
}

func mapField(m map[string]any, key string) map[string]any { return asMapVal(anyField(m, key)) }

func listField(m map[string]any, key string) []any {
	v := anyField(m, key)
	l, ok := v.([]any)
	if !ok {
		fail("expected an array, got %T", v)
	}
	return l
}

func strField(m map[string]any, key string) string {
	v := anyField(m, key)
	s, ok := v.(string)
	if !ok {
		fail("expected a string, got %T", v)
	}
	return s
}
