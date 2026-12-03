package paintmodel

import (
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fontmodel"
)

// FontProof holds the PDF identity and the native slots resolved from table font evidence.
type FontProof struct {
	PDFSHA256 string
	Encodings map[string]map[string]string
	Names     map[string]string
}

// ReadFonts checks proof coverage and resolves the covered fonts and slots.
func ReadFonts(value any, glyphs []NativeGlyphInput) (FontProof, error) {
	record, ok := value.(map[string]any)
	if !ok || !sameKeys(record, []string{"bindings", "pdf_sha256", "schema_version"}) || record["schema_version"] != TableFontsVersion {
		return FontProof{}, refusal("Unsupported table font proof")
	}
	sha, err := evidenceDigest(record["pdf_sha256"])
	if err != nil {
		return FontProof{}, err
	}
	required, err := FontRequirements(glyphs)
	if err != nil {
		return FontProof{}, err
	}
	found, ok := record["bindings"].(map[string]any)
	if !ok || !sameKeys(found, required.Keys()) {
		return FontProof{}, refusal("Table font binding coverage differs")
	}
	result := FontProof{PDFSHA256: sha, Encodings: make(map[string]map[string]string, len(found)), Names: make(map[string]string, len(found))}
	for name, item := range found {
		entry, _ := required.Get(name)
		binding, ok := item.(map[string]any)
		if !ok || !sameKeys(binding, bindingFields) || binding["native_font"] != entry.Font ||
			!sameSlots(binding["slots"], entry.Slots) {
			return FontProof{}, refusal("Native slot binding identity differs")
		}
		resolved, err := readFontBinding(binding)
		if err != nil {
			return FontProof{}, err
		}
		result.Encodings[name], result.Names[name] = resolved.slots, resolved.pdfFont
	}
	return result, nil
}

func sameSlots(value any, slots []int64) bool {
	list, ok := value.([]any)
	if !ok || len(list) != len(slots) {
		return false
	}
	for index, slot := range slots {
		if list[index] != strconv.FormatInt(slot, 10) {
			return false
		}
	}
	return true
}

type resolvedFont struct {
	pdfFont string
	slots   map[string]string
}

// ValidateFontBinding checks one native font against the PDF faces and its slot texts.
func ValidateFontBinding(record map[string]any) error {
	_, err := readFontBinding(record)
	return err
}

func readFontBinding(record map[string]any) (resolvedFont, error) {
	var read recordReader
	font, ok := read.field(record, "pdf_font").(string)
	if read.err != nil {
		return resolvedFont{}, read.err
	}
	if !ok || FontName(font) != font || font == "" {
		return resolvedFont{}, refusal("Invalid PDF font face identity")
	}
	rawFaces := read.field(record, "faces")
	if read.err != nil {
		return resolvedFont{}, read.err
	}
	if err := checkFontFaces(rawFaces, font); err != nil {
		return resolvedFont{}, err
	}
	rawSource := read.field(record, "source")
	if read.err != nil {
		return resolvedFont{}, read.err
	}
	var source *fontSource
	if truthy(rawSource) {
		var err error
		source, err = readFontSource(record, rawSource)
		if err != nil {
			return resolvedFont{}, err
		}
	}
	native := readText(&read, record, "native_font")
	if read.err != nil {
		return resolvedFont{}, read.err
	}
	if source == nil && FontName(native) != font {
		return resolvedFont{}, refusal("Native/PDF alias has no source binding")
	}
	slots, err := resolveFontSlots(record, source)
	if err != nil {
		return resolvedFont{}, err
	}
	if err := validateStringMaps(map[string]map[string]string{FontName(native): slots}); err != nil {
		return resolvedFont{}, err
	}
	return resolvedFont{pdfFont: font, slots: slots}, nil
}

func checkFontFaces(value any, font string) error {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return refusal("Missing PDF font faces")
	}
	references := map[string]bool{}
	for _, value := range list {
		record, ok := value.(map[string]any)
		reference, isReference := record["reference"].(string)
		name, isName := record["postscript_name"].(string)
		_, isCMap := record["cmap"].(string)
		if !ok || !sameKeys(record, faceFields) || !isReference || !isName || !isCMap ||
			!ObjectRef.MatchString(reference) || FontName(name) != font {
			return refusal("PDF font face binding differs")
		}
		references[reference] = true
	}
	if len(references) != len(list) {
		return refusal("Duplicate PDF font face")
	}
	return nil
}

type fontSource struct {
	slots    map[string]string
	encoding map[string]string
}

func readFontSource(binding map[string]any, raw any) (*fontSource, error) {
	source, ok := raw.(map[string]any)
	if !ok {
		return nil, refusal("Invalid source font binding")
	}
	var read recordReader
	name := read.field(source, "font_name")
	native := read.field(binding, "native_font")
	if read.err != nil {
		return nil, read.err
	}
	if !canonjson.Equal(name, native) {
		return nil, refusal("Source/PDF font names differ")
	}
	psName := readText(&read, source, "postscript_name")
	if read.err != nil {
		return nil, read.err
	}
	if FontName(psName) != binding["pdf_font"] {
		return nil, refusal("Source/PDF font names differ")
	}
	if err := checkFontDependencies(source); err != nil {
		return nil, err
	}
	rawVector := read.field(source, "source_encoding")
	if read.err != nil {
		return nil, read.err
	}
	vector, err := readSourceVector(rawVector)
	if err != nil {
		return nil, err
	}
	slots, err := readSourceSlots(binding, source)
	if err != nil {
		return nil, err
	}
	return &fontSource{slots: slots, encoding: vector}, nil
}

func checkFontDependencies(source map[string]any) error {
	var read recordReader
	for _, key := range []string{"tfm_sha256", "full_source_sha256"} {
		value := read.field(source, key)
		if read.err != nil {
			return read.err
		}
		if _, err := evidenceDigest(value); err != nil {
			return err
		}
	}
	raw := read.field(source, "dependencies")
	if read.err != nil {
		return read.err
	}
	deps, ok := raw.(map[string]any)
	if !ok {
		return refusal("Invalid source font dependencies")
	}
	for _, sha := range deps {
		if _, err := evidenceDigest(sha); err != nil {
			return err
		}
	}
	for _, prefix := range []string{"tfm", "full_source"} {
		path := readText(&read, source, prefix+"_path")
		sha := read.field(deps, path)
		if read.err != nil {
			return read.err
		}
		if sha != source[prefix+"_sha256"] {
			return refusal("Source font dependency binding differs")
		}
	}
	return nil
}

func readSourceSlots(binding, source map[string]any) (map[string]string, error) {
	var read recordReader
	nativeSlots := map[string]int64{}
	required := readList(&read, binding, "slots")
	for _, item := range required {
		slot := readValue[string](&read, item, "a string")
		if read.err != nil {
			return nil, read.err
		}
		number, err := strconv.ParseInt(slot, 10, 64)
		if err != nil {
			return nil, refusal("invalid value for Integer(): %q", slot)
		}
		nativeSlots[slot] = number
	}
	raw := read.field(source, "virtual_packets")
	if read.err != nil {
		return nil, read.err
	}
	packets, ok := raw.(map[string]any)
	if !ok {
		return nil, refusal("Invalid virtual font packet inventory")
	}
	expected := nativeSlots
	if len(packets) != 0 {
		mapped, err := packetSlots(packets)
		if err != nil {
			return nil, err
		}
		expected = mapped
	}
	rawSlots := read.field(source, "slot_map")
	if read.err != nil {
		return nil, read.err
	}
	if len(expected) != len(required) || len(packets) != 0 && !slices.Equal(sortedSlotKeys(expected), sortedSlotKeys(nativeSlots)) {
		return nil, refusal("Native virtual slot mapping differs")
	}
	return checkSourceSlots(rawSlots, expected)
}

func sortedSlotKeys(slots map[string]int64) []string {
	keys := make([]string, 0, len(slots))
	for slot := range slots {
		keys = append(keys, slot)
	}
	slices.Sort(keys)
	return keys
}

func packetSlots(packets map[string]any) (map[string]int64, error) {
	typed := make(map[string]string, len(packets))
	for slot, packet := range packets {
		text, ok := packet.(string)
		if !ok {
			return nil, refusal("Invalid virtual font packets")
		}
		typed[slot] = text
	}
	slots, err := fontmodel.PacketSlotsMap(typed)
	if err != nil {
		return nil, refusal("%s", err.Error())
	}
	return slots, nil
}

func checkSourceSlots(value any, expected map[string]int64) (map[string]string, error) {
	actual, ok := value.(map[string]any)
	if !ok || len(actual) != len(expected) {
		return nil, refusal("Native virtual slot mapping differs")
	}
	for slot, number := range expected {
		if !canonjson.Equal(actual[slot], number) {
			return nil, refusal("Native virtual slot mapping differs")
		}
	}
	var read recordReader
	slots := make(map[string]string, len(actual))
	for slot, value := range actual {
		slots[slot] = stringValue(&read, value)
	}
	return slots, read.err
}

func readSourceVector(value any) (map[string]string, error) {
	raw, ok := value.(map[string]any)
	if !ok || len(raw) != 256 {
		return nil, refusal("Invalid source font encoding vector")
	}
	vector := make(map[string]string, 256)
	for code := range 256 {
		key := strconv.Itoa(code)
		name, ok := raw[key].(string)
		if !ok {
			return nil, refusal("Invalid source font encoding vector")
		}
		vector[key] = name
	}
	return vector, validateVector(vector)
}

func evidenceDigest(value any) (string, error) {
	text, ok := value.(string)
	if !ok || !isDigest(text) {
		return "", refusal("Invalid evidence digest")
	}
	return text, nil
}

// FontBindingEncoding projects the recorded slots for serialization. Only fields
// used to resolve slot text are needed here.
func FontBindingEncoding(binding map[string]any) (map[string]string, error) {
	return resolveFontSlots(binding, nil)
}

func resolveFontSlots(binding map[string]any, source *fontSource) (map[string]string, error) {
	var read recordReader
	faces := readList(&read, binding, "faces")
	hasSource := truthy(binding["source"])
	parsed := make([]parsedFace, 0, len(faces))
	for _, raw := range faces {
		face := recordValue(&read, raw)
		cmap := readText(&read, face, "cmap")
		if read.err != nil {
			return nil, read.err
		}
		data, err := decodeBase64(cmap)
		if err != nil {
			return nil, err
		}
		unicode, err := parseCMap(data)
		if err != nil {
			return nil, err
		}
		current := parsedFace{unicode: unicode}
		if hasSource {
			encoding := read.field(face, "encoding")
			if read.err != nil {
				return nil, read.err
			}
			current.names, err = decodeEncodingVector(encoding)
			if err != nil {
				return nil, err
			}
		}
		parsed = append(parsed, current)
	}
	rawSlots := readList(&read, binding, "slots")
	slots := make([]string, 0, len(rawSlots))
	for _, item := range rawSlots {
		slots = append(slots, readValue[string](&read, item, "a string"))
	}
	if raw, ok := binding["source"].(map[string]any); source == nil && ok && raw != nil {
		source = &fontSource{
			slots:    readSlotStrings(&read, raw, "slot_map"),
			encoding: readSlotStrings(&read, raw, "source_encoding"),
		}
	}
	native := stringValue(&read, read.field(binding, "native_font"))
	if read.err != nil {
		return nil, read.err
	}
	if source == nil {
		return resolveSlotValues(native, slots, parsed, false, nil, nil)
	}
	return resolveSlotValues(native, slots, parsed, true, source.slots, source.encoding)
}

func readSlotStrings(read *recordReader, source map[string]any, key string) map[string]string {
	raw := readRecord(read, source, key)
	result := make(map[string]string, len(raw))
	for slot, value := range raw {
		result[slot] = stringValue(read, value)
	}
	return result
}

func decodeEncodingVector(value any) ([]namedSlot, error) {
	encoding, ok := value.(map[string]any)
	if program, isString := encoding[BuiltInKey].(string); ok && isString && len(encoding) == 1 {
		data, err := decodeBase64(program)
		if err != nil {
			return nil, err
		}
		return builtInVector(data)
	}
	differences, isList := encoding["/Differences"].([]any)
	for key := range encoding {
		ok = ok && (key == "/Type" || key == "/Differences")
	}
	if !ok || !isList {
		return nil, refusal("Named slot binding requires explicit PDF encoding differences")
	}
	return parseDifferencesVector(differences)
}
