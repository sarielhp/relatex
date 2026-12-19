package sourcemap

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/stagefail"
)

var coordinates = map[string]any{"unit": "bp", "origin": "top-left", "source": "TeX shipout glyph map (decision 066)"}

// ValidateDigest checks a digest at the JSON boundary.
func ValidateDigest(value any) error {
	text, _ := value.(string)
	if err := ValidateDigestString(text); err != nil {
		return refusal("%s", err)
	}
	return nil
}

// Validate checks source map 2 in its wire validation order.
func Validate(m map[string]any) error {
	err := validateMap(m)
	var failure stagefail.Failure
	if errors.As(err, &failure) && failure.Lookup {
		return refusal("Invalid source map 2: %s", failure.Message)
	}
	return err
}

func validateMap(m map[string]any) error {
	r := &jsonReader{}
	if !r.require(r.field(m, "schema_version") == Schema, "Unsupported source map schema") ||
		!r.require(canonjson.Equal(r.field(m, "coordinates"), coordinates), "Source map coordinates differ") {
		return r.err
	}
	for _, key := range []string{"pdf_sha256", "synctex_sha256", "glyph_map_sha256"} {
		if r.check(ValidateDigest(r.field(m, key))) != nil {
			return r.err
		}
	}
	validator := r.sourceValidator(readField(m, "source_files"), readField(m, "sources"))
	if r.err != nil {
		return r.err
	}
	words := r.wireWords(r.field(m, "words"))
	positions := make(map[any]int, len(words))
	for index, word := range words {
		id := r.key(r.take(word.id, "id"), len(positions) == 0)
		_, duplicate := positions[id]
		if !r.require(!duplicate, "Duplicate source map word") {
			return r.err
		}
		positions[id] = index
		if err := validator.validateWord(word); err != nil {
			return err
		}
	}
	if err := validator.validateLogical(r.field(m, "logical_words"), words, positions); err != nil {
		return err
	}
	recorded := r.field(m, "index")
	if r.err != nil {
		return r.err
	}
	index, err := Index(m)
	if err != nil {
		return err
	}
	r.require(canonjson.Equal(recorded, index), "Source map lookup index differs")
	return r.err
}

func (r *jsonReader) require(condition bool, message string) bool {
	if !condition {
		return r.check(refusal("%s", message)) == nil
	}
	return r.err == nil
}

func (r *jsonReader) check(err error) error {
	if r.err == nil {
		r.err = err
	}
	return r.err
}

// ValidateCatalog checks a source catalog at the JSON boundary.
func ValidateCatalog(sources, files map[string]any, textDiffers string) error {
	r := &jsonReader{}
	_, err := r.catalog(sources, files, textDiffers)
	return err
}

func (r *jsonReader) catalog(sources, files map[string]any, textDiffers string) (map[string]SourceCatalogEntry, error) {
	entries := make(map[string]SourceCatalogEntry, len(sources))
	digests := make(map[string]string, len(files))
	for name, digest := range files {
		if text, ok := digest.(string); ok {
			digests[name] = text
		}
	}
	// Check all the wire identities and text types before hashing catalog text.
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		record := r.object(sources[name])
		sha := r.field(record, "sha256")
		if !r.require(r.canonicalEqual(sha, r.field(files, name)), "Source catalog identity differs") {
			return nil, r.err
		}
		digest, _ := sha.(string)
		entry := SourceCatalogEntry{SHA256: digest}
		if text, ok := record["text"]; ok {
			entry.HasText, entry.Text = true, r.string(text)
		}
		entries[name] = entry
	}
	if r.err != nil {
		return nil, r.err
	}
	if err := ValidateCatalogTyped(entries, digests, textDiffers); err != nil {
		return nil, refusal("%s", err)
	}
	return entries, nil
}

type sourceValidator struct {
	*jsonReader
	files   map[string]string
	sources map[string]SourceCatalogEntry
	texts   map[string]*sourceText
}

func (r *jsonReader) sourceValidator(sourceFilesField, sourcesField wireField) *sourceValidator {
	files := r.object(r.take(sourceFilesField, "source_files"))
	digests := make(map[string]string, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !r.require(!UnsafeName(name), "Source map path escapes snapshot") || r.check(ValidateDigest(files[name])) != nil {
			return nil
		}
		digests[name], _ = files[name].(string)
	}
	catalog, err := r.catalog(r.object(r.take(sourcesField, "sources")), files, "Source catalog text differs from input")
	if r.check(err) != nil {
		return nil
	}
	return &sourceValidator{jsonReader: r, files: digests, sources: catalog, texts: map[string]*sourceText{}}
}

func (v *sourceValidator) validateWord(word wireWord) error {
	text, isText := v.take(word.text, "text").(string)
	page, isInt := v.take(word.page, "page").(int64)
	if !v.require(isInt && page > 0 && isText, "Invalid source map word") {
		return v.err
	}
	if err := v.geometry(word.boxes, word.baseline, true); err != nil {
		return err
	}
	if !v.require(v.take(word.normalizedText, "normalized_text") == norm.NFKC.String(text), "Normalized word text differs") {
		return v.err
	}
	precision, _ := v.take(word.sourcePrecision, "source_precision").(string)
	if !v.require(slices.Contains(Precisions, precision), "Unknown source precision") {
		return v.err
	}
	origins := v.array(v.take(word.origins, "origins"))
	expected := 1
	if precision == "none" {
		expected = 0
	}
	if !v.require(len(origins) == expected, "Source precision and origins differ") {
		return v.err
	}
	if len(origins) != 0 {
		origin := v.wireOriginAt(origins[0])
		if err := v.wordOrigin(origin, precision); err != nil {
			return err
		}
		if err := v.validatePlacement(word.placement(), origin); err != nil {
			return err
		}
	}
	return v.validateLetters(word)
}

func (r *jsonReader) geometry(boxesField, baselineField wireField, baseline bool) error {
	for _, box := range r.array(r.take(boxesField, "boxes")) {
		if err := r.vector(box, 4); err != nil {
			return err
		}
	}
	if baseline {
		return r.vector(r.take(baselineField, "baseline"), 2)
	}
	return nil
}

func (r *jsonReader) vector(value any, size int) error {
	_, err := geometry.ReadNumbers(r.array(value), size)
	return r.check(err)
}

func (v *sourceValidator) wordOrigin(origin wireOrigin, precision string) error {
	line := v.take(origin.line, "line")
	end := endLine(origin, line)
	const invalid = "Invalid source map origin"
	if !v.require(v.take(origin.precision, "precision") == precision, invalid) {
		return v.err
	}
	file := v.string(v.take(origin.file, "file"))
	sha := v.take(origin.sourceSHA256, "source_sha256")
	digest, known := v.files[file]
	if !v.require((known && sha == digest) || (!known && sha == nil), invalid) {
		return v.err
	}
	number, ok := canonjson.AsNumber(line)
	if !ok {
		return refusal("undefined method 'positive?' for %T", line)
	}
	if !v.require(number > 0, invalid) {
		return v.err
	}
	last, ok := canonjson.AsNumber(end)
	if !ok {
		return refusal("comparison of %T with %T failed", end, line)
	}
	if !v.require(last >= number, invalid) {
		return v.err
	}
	v.require(precision != "line" || !origin.characters.present, "Line precision claims characters")
	return v.err
}

func (v *sourceValidator) validateLetters(word wireWord) error {
	letters, ok := word.letters.value.([]any)
	if !ok {
		return nil
	}
	var spelled strings.Builder
	for _, value := range letters {
		letter := v.wireLetterAt(value)
		spelled.WriteString(v.string(v.take(letter.text, "text")))
		if err := v.geometry(letter.boxes, wireField{}, false); err != nil {
			return err
		}
		for _, rawOrigin := range v.array(v.take(letter.origins, "origins")) {
			if err := v.validatePlacement(letter.placement(), v.wireOriginAt(rawOrigin)); err != nil {
				return err
			}
		}
		if v.err != nil {
			return v.err
		}
	}
	v.require(spelled.String() == v.string(v.take(word.text, "text")), "Letters differ from their word")
	return v.err
}

func endLine(origin wireOrigin, first any) any {
	if origin.endLine.present {
		return origin.endLine.value
	}
	return first
}

func (v *sourceValidator) source(file string) (*sourceText, error) {
	if entry, ok := v.texts[file]; ok {
		return entry, nil
	}
	record, ok := v.sources[file]
	if !ok {
		return nil, sourceKeyMissing(file)
	}
	if !record.HasText {
		return nil, refusal("Placed word in a source without text")
	}
	entry := newSourceText(record.Text)
	v.texts[file] = entry
	return entry, nil
}

// These source and continuation lookups historically quote their key literally.
func sourceKeyMissing(key string) error {
	return stagefail.Failure{Message: `key not found: "` + key + `"`, Lookup: true}
}

func (v *sourceValidator) validatePlacement(place wirePlacement, origin wireOrigin) error {
	precision := v.take(origin.precision, "precision")
	if precision == "line" {
		return v.err
	}
	file := v.string(v.take(origin.file, "file"))
	if v.err != nil {
		return v.err
	}
	entry, err := v.source(file)
	if err != nil {
		return err
	}
	characters := v.array(v.take(origin.characters, "characters"))
	first, last := int(v.integer(v.at(characters, 0))), int(v.integer(v.at(characters, 1)))
	lineValue := v.take(origin.line, "line")
	line, end := int(v.integer(lineValue)), int(v.integer(endLine(origin, lineValue)))
	if v.err != nil {
		return v.err
	}
	span, err := entry.placement(line, end, first, last)
	if err != nil {
		return err
	}
	offsets := []any{int64(span.bytes[0]), int64(span.bytes[1])}
	if !v.require(canonjson.Equal(origin.byteOffsets.value, offsets), "Source span byte offsets differ") {
		return v.err
	}
	prec, _ := precision.(string)
	text := v.string(v.take(place.text, "text"))
	if v.err == nil && !entry.honestText(text, place.continues.present, prec, span.start, span.stop) {
		id := v.take(place.id, "id")
		return v.check(refusal("Source span does not support %v precision: %v", precision, id))
	}
	return v.err
}
