package sourcemap

import "github.com/sarielhp/relatex/internal/canonjson"

// Decode reads the projection of a source map used by word and page readers.
func Decode(m map[string]any) (*Map, error) {
	r := &jsonReader{}
	digest := r.string(r.field(m, "pdf_sha256"))
	if r.err != nil {
		return nil, r.err
	}
	result := &Map{PDFSHA256: digest}
	if pages := m["pages"]; pages != nil {
		result.HasPages = true
		result.Pages = r.pages(r.array(pages))
		if r.err != nil {
			return nil, r.err
		}
	}
	files := r.object(r.field(m, "source_files"))
	if r.err != nil {
		return nil, r.err
	}
	result.SourceFiles = make(map[string]string, len(files))
	for name, fileDigest := range files {
		result.SourceFiles[name] = r.string(fileDigest)
		if r.err != nil {
			return nil, r.err
		}
	}
	values := r.array(r.field(m, "words"))
	if r.err != nil {
		return nil, r.err
	}
	result.Words = make([]Word, len(values))
	for index, value := range values {
		result.Words[index] = r.word(decodeWireWord(r.object(value)))
		if r.err != nil {
			return nil, r.err
		}
	}
	return result, nil
}

// DecodePages reads page rows (from a source map or layout) as numbers and sizes.
func DecodePages(values []any) ([]Page, error) {
	r := &jsonReader{}
	pages := r.pages(values)
	return pages, r.err
}

func (r *jsonReader) pages(values []any) []Page {
	if r.err != nil {
		return nil
	}
	pages := make([]Page, len(values))
	for index, value := range values {
		page := r.object(value)
		pages[index] = Page{Number: r.integer(r.field(page, "number")),
			Width: r.float(r.field(page, "width")), Height: r.float(r.field(page, "height"))}
		if r.err != nil {
			return nil
		}
	}
	return pages
}

func (r *jsonReader) float(value any) float64 {
	number, ok := canonjson.AsNumber(value)
	if !ok && r.err == nil {
		r.err = refusal("can't convert %T into Float", value)
	}
	return number
}

func (r *jsonReader) word(word wireWord) Word {
	result := Word{ID: r.string(r.take(word.id, "id")), Page: r.integer(r.take(word.page, "page")),
		Text: r.string(r.take(word.text, "text")), Boxes: r.boxes(r.array(r.take(word.boxes, "boxes"))),
		Origins: r.origins(r.array(r.take(word.origins, "origins")))}
	if word.baseline.present {
		result.Baseline = r.floats(r.array(word.baseline.value), "comparison failed")
	}
	if r.err != nil {
		return result
	}
	if letters, ok := word.letters.value.([]any); ok {
		result.Letters = make([]Letter, len(letters))
		for index, value := range letters {
			letter := r.wireLetterAt(value)
			result.Letters[index] = Letter{Text: r.string(r.take(letter.text, "text")), Boxes: r.boxes(r.array(r.take(letter.boxes, "boxes"))),
				Origins: r.origins(r.array(r.take(letter.origins, "origins")))}
			if r.err != nil {
				break
			}
		}
	}
	return result
}

func (r *jsonReader) boxes(values []any) [][]float64 {
	if r.err != nil {
		return nil
	}
	boxes := make([][]float64, len(values))
	for index, value := range values {
		boxes[index] = r.floats(r.array(value), "Nonfinite geometry coordinate")
		if r.err != nil {
			return nil
		}
	}
	return boxes
}

func (r *jsonReader) floats(values []any, failure string) []float64 {
	if r.err != nil {
		return nil
	}
	result := make([]float64, len(values))
	for index, value := range values {
		number, ok := canonjson.AsNumber(value)
		if !ok {
			r.err = refusal("%s", failure)
			return nil
		}
		result[index] = number
	}
	return result
}

func (r *jsonReader) origins(values []any) []Origin {
	if r.err != nil {
		return nil
	}
	origins := make([]Origin, len(values))
	for index, value := range values {
		origins[index] = r.origin(r.wireOriginAt(value))
		if r.err != nil {
			return nil
		}
	}
	return origins
}

func (r *jsonReader) origin(origin wireOrigin) Origin {
	result := Origin{File: r.string(r.take(origin.file, "file")), Line: r.integer(r.take(origin.line, "line")),
		EndLine: r.optionalWireInt(origin.endLine), Precision: r.string(r.take(origin.precision, "precision")),
		NativeColumn: r.optionalWireInt(origin.nativeColumn)}
	if r.err != nil {
		return result
	}
	if origin.characters.present {
		list := r.array(origin.characters.value)
		if r.err != nil {
			return result
		}
		result.Characters = make([]int64, len(list))
		for index, character := range list {
			result.Characters[index] = r.integer(character)
			if r.err != nil {
				return result
			}
		}
	}
	if hint, ok := origin.nativeHint.value.(map[string]any); ok {
		result.NativeHint = &NativeHint{Line: r.optionalWireInt(readField(hint, "line")), Column: r.optionalWireInt(readField(hint, "column"))}
	}
	return result
}
