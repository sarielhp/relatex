package paintmodel

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fontmodel"
)

// FontProofRecord is the typed representation of a pdf-table-fonts-1 proof.
type FontProofRecord struct {
	SchemaVersion string
	PDFSHA256     string
	Bindings      map[string]FontBindingRecord
}

// FontBindingRecord binds native slots to PDF faces, optionally through a source font.
type FontBindingRecord struct {
	NativeFont string
	PDFFont    string
	Source     *FontSourceRecord
	Faces      []FontFaceRecord
	Slots      []string
}

// FontFaceRecord describes one Type 1 face in a font binding.
type FontFaceRecord struct {
	Reference      string
	PostScriptName string
	CMap           string
	// Encoding holds the raw JSON PDF /Encoding value when known.
	Encoding json.RawMessage
}

// FontSourceRecord carries the TeX source evidence for an aliased font binding.
type FontSourceRecord struct {
	FontName         string
	PostScriptName   string
	Format           *string
	TFMPath          string
	TFMSHA256        string
	FullSourcePath   string
	FullSourceSHA256 string
	Dependencies     map[string]string
	SourceEncoding   map[string]string
	VirtualPackets   map[string]string
	SlotMap          map[string]int64
}

// FontProof holds the PDF identity and the native slots resolved from table font evidence.
type FontProof struct {
	PDFSHA256 string
	Encodings map[string]map[string]string
	Names     map[string]string
}

type resolvedFont struct {
	pdfFont string
	slots   map[string]string
}

type fontSource struct {
	slots    map[string]string
	encoding map[string]string
}

// ReadFontsTyped checks typed proof coverage and resolves the covered fonts and slots.
func ReadFontsTyped(record FontProofRecord, glyphs []NativeGlyphInput) (FontProof, error) {
	if record.SchemaVersion != TableFontsVersion {
		return FontProof{}, refusal("Unsupported table font proof")
	}
	if !isDigest(record.PDFSHA256) {
		return FontProof{}, refusal("Invalid evidence digest")
	}
	required, err := FontRequirements(glyphs)
	if err != nil {
		return FontProof{}, err
	}
	if !sameBindingKeys(record.Bindings, required.Keys()) {
		return FontProof{}, refusal("Table font binding coverage differs")
	}
	result := FontProof{
		PDFSHA256: record.PDFSHA256,
		Encodings: make(map[string]map[string]string, len(record.Bindings)),
		Names:     make(map[string]string, len(record.Bindings)),
	}
	for name, binding := range record.Bindings {
		entry, _ := required.Get(name)
		if binding.NativeFont != entry.Font || !sameSlotStrings(binding.Slots, entry.Slots) {
			return FontProof{}, refusal("Native slot binding identity differs")
		}
		resolved, err := validateFontBindingTyped(binding)
		if err != nil {
			return FontProof{}, err
		}
		result.Encodings[name], result.Names[name] = resolved.slots, resolved.pdfFont
	}
	return result, nil
}

// ValidateFontBindingTyped checks one typed native font binding against its PDF faces and slot texts.
func ValidateFontBindingTyped(binding FontBindingRecord) error {
	_, err := validateFontBindingTyped(binding)
	return err
}

// FontBindingEncodingTyped resolves the slot-to-text encoding for a typed font binding.
func FontBindingEncodingTyped(binding FontBindingRecord) (map[string]string, error) {
	return resolveFontSlotsTyped(binding, nil)
}

func sameBindingKeys(m map[string]FontBindingRecord, names []string) bool {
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

func sameSlotStrings(list []string, slots []int64) bool {
	if len(list) != len(slots) {
		return false
	}
	for index, slot := range slots {
		if list[index] != strconv.FormatInt(slot, 10) {
			return false
		}
	}
	return true
}

func validateFontBindingTyped(binding FontBindingRecord) (resolvedFont, error) {
	if FontName(binding.PDFFont) != binding.PDFFont || binding.PDFFont == "" {
		return resolvedFont{}, refusal("Invalid PDF font face identity")
	}
	if err := checkFacesTyped(binding.Faces, binding.PDFFont); err != nil {
		return resolvedFont{}, err
	}
	var source *fontSource
	if binding.Source != nil {
		var err error
		source, err = validateFontSourceTyped(binding, binding.Source)
		if err != nil {
			return resolvedFont{}, err
		}
	}
	if source == nil && FontName(binding.NativeFont) != binding.PDFFont {
		return resolvedFont{}, refusal("Native/PDF alias has no source binding")
	}
	slots, err := resolveFontSlotsTyped(binding, source)
	if err != nil {
		return resolvedFont{}, err
	}
	if err := validateStringMaps(map[string]map[string]string{FontName(binding.NativeFont): slots}); err != nil {
		return resolvedFont{}, err
	}
	return resolvedFont{pdfFont: binding.PDFFont, slots: slots}, nil
}

func checkFacesTyped(faces []FontFaceRecord, font string) error {
	if len(faces) == 0 {
		return refusal("Missing PDF font faces")
	}
	references := make(map[string]bool, len(faces))
	for _, face := range faces {
		if !ObjectRef.MatchString(face.Reference) || FontName(face.PostScriptName) != font {
			return refusal("PDF font face binding differs")
		}
		references[face.Reference] = true
	}
	if len(references) != len(faces) {
		return refusal("Duplicate PDF font face")
	}
	return nil
}

func validateFontSourceTyped(binding FontBindingRecord, source *FontSourceRecord) (*fontSource, error) {
	if source.FontName != binding.NativeFont || FontName(source.PostScriptName) != binding.PDFFont {
		return nil, refusal("Source/PDF font names differ")
	}
	if err := checkDependenciesTyped(source); err != nil {
		return nil, err
	}
	vector, err := validateSourceVectorTyped(source.SourceEncoding)
	if err != nil {
		return nil, err
	}
	slots, err := readSourceSlotsTyped(binding.Slots, source)
	if err != nil {
		return nil, err
	}
	return &fontSource{slots: slots, encoding: vector}, nil
}

func checkDependenciesTyped(source *FontSourceRecord) error {
	if !isDigest(source.TFMSHA256) || !isDigest(source.FullSourceSHA256) {
		return refusal("Invalid evidence digest")
	}
	if source.Dependencies == nil {
		return refusal("Invalid source font dependencies")
	}
	for _, sha := range source.Dependencies {
		if !isDigest(sha) {
			return refusal("Invalid evidence digest")
		}
	}
	for _, pair := range [][2]string{
		{source.TFMPath, source.TFMSHA256},
		{source.FullSourcePath, source.FullSourceSHA256},
	} {
		sha, ok := source.Dependencies[pair[0]]
		if !ok {
			return missingKey(pair[0])
		}
		if sha != pair[1] {
			return refusal("Source font dependency binding differs")
		}
	}
	return nil
}

func readSourceSlotsTyped(required []string, source *FontSourceRecord) (map[string]string, error) {
	nativeSlots := make(map[string]int64, len(required))
	for _, slot := range required {
		number, err := strconv.ParseInt(slot, 10, 64)
		if err != nil {
			return nil, refusal("invalid value for Integer(): %q", slot)
		}
		nativeSlots[slot] = number
	}
	if source.VirtualPackets == nil {
		return nil, refusal("Invalid virtual font packet inventory")
	}
	expected := nativeSlots
	if len(source.VirtualPackets) != 0 {
		mapped, err := fontmodel.PacketSlotsMap(source.VirtualPackets)
		if err != nil {
			return nil, refusal("%s", err.Error())
		}
		expected = mapped
	}
	if len(expected) != len(required) || len(source.VirtualPackets) != 0 && !slices.Equal(sortedSlotKeys(expected), sortedSlotKeys(nativeSlots)) {
		return nil, refusal("Native virtual slot mapping differs")
	}
	return checkSourceSlotMap(source.SlotMap, expected)
}

func checkSourceSlotMap(actual, expected map[string]int64) (map[string]string, error) {
	if len(actual) != len(expected) {
		return nil, refusal("Native virtual slot mapping differs")
	}
	slots := make(map[string]string, len(actual))
	for slot, number := range expected {
		got, ok := actual[slot]
		if !ok || got != number {
			return nil, refusal("Native virtual slot mapping differs")
		}
		slots[slot] = strconv.FormatInt(got, 10)
	}
	return slots, nil
}

func validateSourceVectorTyped(raw map[string]string) (map[string]string, error) {
	if len(raw) != 256 {
		return nil, refusal("Invalid source font encoding vector")
	}
	vector := make(map[string]string, 256)
	for code := range 256 {
		key := strconv.Itoa(code)
		name, ok := raw[key]
		if !ok {
			return nil, refusal("Invalid source font encoding vector")
		}
		vector[key] = name
	}
	return vector, validateVector(vector)
}

func sortedSlotKeys(slots map[string]int64) []string {
	keys := make([]string, 0, len(slots))
	for slot := range slots {
		keys = append(keys, slot)
	}
	slices.Sort(keys)
	return keys
}

func resolveFontSlotsTyped(binding FontBindingRecord, source *fontSource) (map[string]string, error) {
	hasSource := binding.Source != nil
	parsed := make([]parsedFace, 0, len(binding.Faces))
	for _, face := range binding.Faces {
		data, err := decodeBase64(face.CMap)
		if err != nil {
			return nil, err
		}
		unicode, err := parseCMap(data)
		if err != nil {
			return nil, err
		}
		current := parsedFace{unicode: unicode}
		if hasSource {
			var encoding any
			if len(face.Encoding) > 0 {
				var decErr error
				encoding, decErr = canonjson.Decode(bytes.NewReader(face.Encoding))
				if decErr != nil {
					return nil, refusal("Named slot binding requires explicit PDF encoding differences")
				}
			}
			current.names, err = decodeEncodingVector(encoding)
			if err != nil {
				return nil, err
			}
		}
		parsed = append(parsed, current)
	}
	if source == nil && binding.Source != nil {
		slots := make(map[string]string, len(binding.Source.SlotMap))
		for slot, value := range binding.Source.SlotMap {
			slots[slot] = strconv.FormatInt(value, 10)
		}
		source = &fontSource{slots: slots, encoding: binding.Source.SourceEncoding}
	}
	if source == nil {
		return resolveSlotValues(binding.NativeFont, binding.Slots, parsed, false, nil, nil)
	}
	return resolveSlotValues(binding.NativeFont, binding.Slots, parsed, true, source.slots, source.encoding)
}
