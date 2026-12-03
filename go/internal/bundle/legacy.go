package bundle

import (
	"slices"

	"github.com/sarielhp/relatex/internal/sourcemap"
)

// Source maps before decision 066 (source-map-1.0 to 1.2) bind to a layout's words.
var legacyVersions = []any{"source-map-1.0", "source-map-1.1", "source-map-1.2"}

func layoutWords(layout layoutRecord) []wordRecord {
	result := []wordRecord{}
	layout.eachPages(func(_ int, pages []any) {
		for _, value := range pages {
			page := pageFromRecord(asMap(value))
			for _, word := range page.words.required() {
				result = append(result, wordFromRecord(asMap(word)))
			}
		}
	})
	return result
}

func validateMap(source sourceRecord, layout layoutRecord) {
	if layout.base == nil || !equalValues(source.pdfSHA256.requireValue(), layout.pdfSHA256.requireValue()) {
		fail("Source map has no bound layout")
	}
	version := source.version.requireValue()
	if !slices.Contains(legacyVersions, version) {
		fail("Unsupported source map schema")
	}
	if !equalValues(source.coordinates.requireValue(), layout.coordinates.requireValue()) {
		fail("Source map coordinates differ")
	}
	checkSourceMap(sourcemap.ValidateDigest(source.syncSHA.requireValue()))
	files := source.files.required()
	for _, name := range sortedKeys(files) {
		if sourcemap.UnsafeName(name) {
			fail("Source map path escapes snapshot")
		}
		checkSourceMap(sourcemap.ValidateDigest(files[name]))
	}
	validateLegacyWords(source, layoutWords(layout))
	if version == "source-map-1.0" {
		return
	}
	validateCatalog(source)
	if version == "source-map-1.2" {
		validateRefinements(source)
	}
}

func validateLegacyWords(source sourceRecord, original []wordRecord) {
	values := source.words.required()
	if len(values) != len(original) {
		fail("Source map word coverage differs from layout")
	}
	for index, value := range values {
		word := wordFromRecord(asMap(value))
		if !equalValues(word.id.requireValue(), original[index].id.requireValue()) {
			fail("Source map word coverage differs from layout")
		}
	}
	for index, value := range values {
		word := wordFromRecord(asMap(value))
		if !word.matchesGeometry(original[index]) {
			fail("Source map changed native word geometry")
		}
		for _, origin := range word.origins.required() {
			validateSourceOrigin(originFromRecord(asMap(origin)), source)
		}
	}
}

func validateCatalog(source sourceRecord) {
	if !equalValues(source.index.requireValue(), sourceMapValue(sourcemap.Index(source.base))) {
		fail("Source map lookup index differs")
	}
	checkSourceMap(sourcemap.ValidateCatalog(source.sources.required(), source.files.required(),
		"Source catalog text differs from immutable input"))
}

func validateSourceOrigin(origin originRecord, source sourceRecord) {
	files := source.files.required()
	file := origin.file.required()
	known, ok := files[file]
	if !ok {
		lookupFail("key not found: " + file)
	}
	precision := origin.precision.requireValue()
	line, isInt := origin.line.requireValue().(int64)
	if !equalValues(known, origin.sha256.requireValue()) || (precision != "line" && precision != "inferred_span") || !isInt || line <= 0 {
		fail("Source map origin identity/precision differs")
	}
	if precision != "inferred_span" {
		return
	}
	characters := origin.characters.required()
	if len(characters) < 2 {
		fail("Invalid inferred source span")
	}
	first, firstInt := characters[0].(int64)
	last, lastInt := characters[1].(int64)
	if !firstInt || !lastInt || first < 0 || last <= first || origin.spanUnits.requireValue() != "Unicode scalar offsets, zero-based half-open" {
		fail("Invalid inferred source span")
	}
}

func validateRefinements(source sourceRecord) {
	checkSourceMap(sourcemap.ValidateGroups(source.base))
	indexes := map[string]*sourcemap.TextIndex{}
	for _, words := range [][]any{source.words.required(), source.logicalWords.required()} {
		for _, value := range words {
			validateRefinedWord(wordFromRecord(asMap(value)), source, indexes)
		}
	}
}

func validateRefinedWord(word wordRecord, source sourceRecord, indexes map[string]*sourcemap.TextIndex) {
	for _, item := range word.origins.required() {
		origin := originFromRecord(asMap(item))
		validateSourceOrigin(origin, source)
		validateNativeHint(origin)
		if origin.precision.raw == "inferred_span" {
			validateInferredSpan(word, origin, source, indexes)
		}
	}
}

func validateInferredSpan(word wordRecord, origin originRecord, source sourceRecord, indexes map[string]*sourcemap.TextIndex) {
	file := origin.file.required()
	record, ok := readField[object](source.sources.required(), file).typed()
	if !ok {
		lookupFail("key not found: " + file)
	}
	text, has := readField[string](record, "text").typed()
	if !has {
		fail("Inferred source span in a source without catalogued text")
	}
	index, ok := indexes[file]
	if !ok {
		index = sourcemap.NewTextIndex(text)
		indexes[file] = index
	}
	hint := hintFromRecord(origin.nativeHint.required())
	expected := index.Locate(word.normalized.required(), int(hint.line.required()))
	if expected == nil || !equalValues(expected.Map(), origin.spanRecord()) {
		fail("Inferred source span differs from its bound literal/native hint")
	}
}

func validateNativeHint(origin originRecord) {
	m, ok := origin.nativeHint.requireValue().(object)
	hint := hintFromRecord(m)
	line, lineInt := hint.line.typed()
	_, columnInt := hint.column.typed()
	if !ok || !sameKeys(hint.base, []string{"column", "line"}) || !lineInt || line <= 0 || !columnInt {
		fail("Invalid retained native source hint")
	}
	if origin.nativeColumn.present &&
		(!equalValues(origin.nativeColumn.raw, hint.column.raw) || !equalValues(origin.line.requireValue(), hint.line.raw)) {
		fail("Inferred source position was relabelled as a native column")
	}
}

// Bundle's recovery owns the classification of source-map refusals.
func checkSourceMap(err error) {
	if err != nil {
		panic(err)
	}
}

func sourceMapValue[T any](value T, err error) T {
	checkSourceMap(err)
	return value
}
