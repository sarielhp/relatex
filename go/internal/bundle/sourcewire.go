package bundle

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

type sourceRecord struct {
	base                 object
	version, pdfSHA256   field[string]
	documentSHA, syncSHA field[string]
	coordinates          field[object]
	files, sources       field[object]
	words, logicalWords  field[[]any]
	index                field[object]
}

func sourceFromRecord(m object) sourceRecord {
	return sourceRecord{base: m, version: readField[string](m, "schema_version"),
		pdfSHA256: readField[string](m, "pdf_sha256"), documentSHA: readField[string](m, "document_sha256"),
		syncSHA: readField[string](m, "synctex_sha256"), coordinates: readField[object](m, "coordinates"),
		files: readField[object](m, "source_files"), sources: readField[object](m, "sources"),
		words: readField[[]any](m, "words"), logicalWords: readField[[]any](m, "logical_words"),
		index: readField[object](m, "index")}
}

func validateSourceBinding(source sourceRecord, layout field[object], document object) {
	if source.base == nil {
		return
	}
	if source.version.requireValue() == sourcemap.Schema {
		checkSourceMap(sourcemap.Validate(source.base))
	} else {
		layout.requireValue()
		validateMap(source, optionalLayout(layout))
	}
	if source.documentSHA.raw != nil {
		digest, _ := canonjson.Digest(document) // An unencodable document cannot match a valid digest.
		if source.documentSHA.raw != digest {
			fail("Source synchronization belongs to another document model")
		}
	}
}

type originRecord struct {
	base                               object
	file, precision, sha256, spanUnits field[string]
	line, nativeColumn                 field[int64]
	characters                         field[[]any]
	nativeHint                         field[object]
}

func originFromRecord(m object) originRecord {
	return originRecord{base: m, file: readField[string](m, "file"), precision: readField[string](m, "precision"),
		sha256: readField[string](m, "source_sha256"), spanUnits: readField[string](m, "span_units"),
		line: readField[int64](m, "line"), nativeColumn: readField[int64](m, "native_column"),
		characters: readField[[]any](m, "characters"), nativeHint: readField[object](m, "native_hint")}
}

type nativeHint struct {
	base         object
	line, column field[int64]
}

func hintFromRecord(m object) nativeHint {
	return nativeHint{base: m, line: readField[int64](m, "line"), column: readField[int64](m, "column")}
}

func (o originRecord) spanRecord() object {
	actual := object{}
	for _, key := range []string{"line", "characters", "byte_offsets"} {
		if value, present := o.base[key]; present {
			actual[key] = value
		}
	}
	return actual
}

func (w wordRecord) matchesGeometry(original wordRecord) bool {
	kept := make(object, len(original.base))
	for key := range original.base {
		if field, ok := w.base[key]; ok {
			kept[key] = field
		}
	}
	return equalValues(kept, original.base)
}

type viewerRecord struct {
	words   []object
	sources field[object]
	index   field[object]
}

func (v viewerRecord) record() object {
	words := make([]any, len(v.words))
	for i, word := range v.words {
		words[i] = word
	}
	data := object{"words": words}
	v.sources.write(data)
	v.index.write(data)
	return data
}

func viewerSource(layout layoutRecord) sourceRecord {
	words := []any{}
	for _, value := range layout.pages.required() {
		for _, word := range pageFromRecord(asMap(value)).words.required() {
			words = append(words, wordFromRecord(asMap(word)).withoutOrigins().record())
		}
	}
	return sourceFromRecord(object{"words": words})
}
