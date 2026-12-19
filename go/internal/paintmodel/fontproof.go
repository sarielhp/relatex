package paintmodel

import (
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
)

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
	bindings := make(map[string]FontBindingRecord, len(found))
	for name, item := range found {
		entry, _ := required.Get(name)
		raw, ok := item.(map[string]any)
		if !ok || !sameKeys(raw, bindingFields) || raw["native_font"] != entry.Font ||
			!sameSlots(raw["slots"], entry.Slots) {
			return FontProof{}, refusal("Native slot binding identity differs")
		}
		binding, err := decodeFontBindingMap(raw)
		if err != nil {
			return FontProof{}, err
		}
		bindings[name] = binding
	}
	return ReadFontsTyped(FontProofRecord{
		SchemaVersion: TableFontsVersion,
		PDFSHA256:     sha,
		Bindings:      bindings,
	}, glyphs)
}

// ValidateFontBinding checks one native font against the PDF faces and its slot texts.
func ValidateFontBinding(record map[string]any) error {
	binding, err := decodeFontBindingMap(record)
	if err != nil {
		return err
	}
	return ValidateFontBindingTyped(binding)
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

func decodeFontBindingMap(record map[string]any) (FontBindingRecord, error) {
	var read recordReader
	font, ok := read.field(record, "pdf_font").(string)
	if read.err != nil {
		return FontBindingRecord{}, read.err
	}
	if !ok || FontName(font) != font || font == "" {
		return FontBindingRecord{}, refusal("Invalid PDF font face identity")
	}
	faces, err := decodeFacesChecked(read.field(record, "faces"), font)
	if err != nil {
		return FontBindingRecord{}, err
	}
	rawSource := read.field(record, "source")
	if read.err != nil {
		return FontBindingRecord{}, read.err
	}
	native := readText(&read, record, "native_font")
	var source *FontSourceRecord
	if truthy(rawSource) {
		if read.err != nil {
			// Preserve source checks before native_font read errors when source is present.
			read.err = nil
		}
		source, err = decodeFontSourceMap(record, rawSource)
		if err != nil {
			return FontBindingRecord{}, err
		}
		native = readText(&read, record, "native_font")
	}
	if read.err != nil {
		return FontBindingRecord{}, read.err
	}
	rawSlots := readList(&read, record, "slots")
	slots := make([]string, 0, len(rawSlots))
	for _, item := range rawSlots {
		slots = append(slots, readValue[string](&read, item, "a string"))
	}
	if read.err != nil {
		return FontBindingRecord{}, read.err
	}
	return FontBindingRecord{
		NativeFont: native,
		PDFFont:    font,
		Source:     source,
		Faces:      faces,
		Slots:      slots,
	}, nil
}

func decodeFacesChecked(value any, font string) ([]FontFaceRecord, error) {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return nil, refusal("Missing PDF font faces")
	}
	faces := make([]FontFaceRecord, 0, len(list))
	references := make(map[string]bool, len(list))
	for _, item := range list {
		record, ok := item.(map[string]any)
		reference, isReference := record["reference"].(string)
		name, isName := record["postscript_name"].(string)
		cmap, isCMap := record["cmap"].(string)
		if !ok || !sameKeys(record, faceFields) || !isReference || !isName || !isCMap ||
			!ObjectRef.MatchString(reference) || FontName(name) != font {
			return nil, refusal("PDF font face binding differs")
		}
		references[reference] = true
		enc, _ := canonjson.Marshal(record["encoding"])
		faces = append(faces, FontFaceRecord{Reference: reference, PostScriptName: name, CMap: cmap, Encoding: enc})
	}
	if len(references) != len(list) {
		return nil, refusal("Duplicate PDF font face")
	}
	return faces, nil
}

func decodeFontSourceMap(binding map[string]any, raw any) (*FontSourceRecord, error) {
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
	deps, tfmPath, tfmSHA, fullPath, fullSHA, err := decodeDependencies(&read, source)
	if err != nil {
		return nil, err
	}
	vector, err := decodeSourceVector(read.field(source, "source_encoding"))
	if err != nil {
		return nil, err
	}
	if read.err != nil {
		return nil, read.err
	}
	required := readList(&read, binding, "slots")
	for _, item := range required {
		slot := readValue[string](&read, item, "a string")
		if read.err != nil {
			return nil, read.err
		}
		if _, parseErr := strconv.ParseInt(slot, 10, 64); parseErr != nil {
			return nil, refusal("invalid value for Integer(): %q", slot)
		}
	}
	packets, err := decodeStringMap(read.field(source, "virtual_packets"), "Invalid virtual font packet inventory", "Invalid virtual font packets")
	if err != nil {
		return nil, err
	}
	rawSlots := read.field(source, "slot_map")
	if read.err != nil {
		return nil, read.err
	}
	slotMap, err := decodeSlotMap(rawSlots)
	if err != nil {
		return nil, err
	}
	nameStr, nameOK := name.(string)
	if !nameOK {
		return nil, refusal("Source/PDF font names differ")
	}
	return &FontSourceRecord{
		FontName: nameStr, PostScriptName: psName,
		TFMPath: tfmPath, TFMSHA256: tfmSHA, FullSourcePath: fullPath, FullSourceSHA256: fullSHA,
		Dependencies: deps, SourceEncoding: vector, VirtualPackets: packets, SlotMap: slotMap,
	}, nil
}

func decodeDependencies(read *recordReader, source map[string]any) (map[string]string, string, string, string, string, error) {
	tfmSHA, err := evidenceDigest(read.field(source, "tfm_sha256"))
	if read.err != nil {
		return nil, "", "", "", "", read.err
	}
	if err != nil {
		return nil, "", "", "", "", err
	}
	fullSHA, err := evidenceDigest(read.field(source, "full_source_sha256"))
	if read.err != nil {
		return nil, "", "", "", "", read.err
	}
	if err != nil {
		return nil, "", "", "", "", err
	}
	rawDeps := read.field(source, "dependencies")
	if read.err != nil {
		return nil, "", "", "", "", read.err
	}
	deps, err := decodeStringMap(rawDeps, "Invalid source font dependencies", "Invalid evidence digest")
	if err != nil {
		return nil, "", "", "", "", err
	}
	tfmPath := readText(read, source, "tfm_path")
	if read.err != nil {
		return nil, "", "", "", "", read.err
	}
	tfmDep, ok := deps[tfmPath]
	if !ok {
		return nil, "", "", "", "", missingKey(tfmPath)
	}
	if tfmDep != tfmSHA {
		return nil, "", "", "", "", refusal("Source font dependency binding differs")
	}
	fullPath := readText(read, source, "full_source_path")
	if read.err != nil {
		return nil, "", "", "", "", read.err
	}
	fullDep, ok := deps[fullPath]
	if !ok {
		return nil, "", "", "", "", missingKey(fullPath)
	}
	if fullDep != fullSHA {
		return nil, "", "", "", "", refusal("Source font dependency binding differs")
	}
	return deps, tfmPath, tfmSHA, fullPath, fullSHA, nil
}

func decodeStringMap(value any, mapErr, itemErr string) (map[string]string, error) {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, refusal("%s", mapErr)
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		text, isStr := v.(string)
		if !isStr {
			return nil, refusal("%s", itemErr)
		}
		out[k] = text
	}
	return out, nil
}

func decodeSlotMap(value any) (map[string]int64, error) {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, refusal("Native virtual slot mapping differs")
	}
	out := make(map[string]int64, len(raw))
	for k, v := range raw {
		n, isInt := v.(int64)
		if !isInt {
			return nil, refusal("Native virtual slot mapping differs")
		}
		out[k] = n
	}
	return out, nil
}

func decodeSourceVector(value any) (map[string]string, error) {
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
