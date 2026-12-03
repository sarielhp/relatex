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
	for name, digest := range files {
		result.SourceFiles[name] = r.string(digest)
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
		result.Words[index] = r.word(r.object(value))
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

func (r *jsonReader) word(word map[string]any) Word {
	result := Word{ID: r.string(r.field(word, "id")), Page: r.integer(r.field(word, "page")),
		Text: r.string(r.field(word, "text")), Boxes: r.boxes(r.array(r.field(word, "boxes"))),
		Origins: r.origins(r.array(r.field(word, "origins")))}
	if baseline, ok := word["baseline"]; ok {
		result.Baseline = r.floats(r.array(baseline), "comparison failed")
	}
	if r.err != nil {
		return result
	}
	if letters, ok := word["letters"].([]any); ok {
		result.Letters = make([]Letter, len(letters))
		for index, value := range letters {
			letter := r.object(value)
			result.Letters[index] = Letter{Text: r.string(r.field(letter, "text")), Boxes: r.boxes(r.array(r.field(letter, "boxes"))),
				Origins: r.origins(r.array(r.field(letter, "origins")))}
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
		origins[index] = r.origin(r.object(value))
		if r.err != nil {
			return nil
		}
	}
	return origins
}

func (r *jsonReader) origin(origin map[string]any) Origin {
	result := Origin{File: r.string(r.field(origin, "file")), Line: r.integer(r.field(origin, "line")),
		EndLine: r.optionalInt(origin, "end_line"), Precision: r.string(r.field(origin, "precision")),
		NativeColumn: r.optionalInt(origin, "native_column")}
	if r.err != nil {
		return result
	}
	if characters, ok := origin["characters"]; ok {
		list := r.array(characters)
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
	if hint, ok := origin["native_hint"].(map[string]any); ok {
		result.NativeHint = &NativeHint{Line: r.optionalInt(hint, "line"), Column: r.optionalInt(hint, "column")}
	}
	return result
}

func (r *jsonReader) optionalInt(m map[string]any, key string) *int64 {
	if m[key] == nil {
		return nil
	}
	number := r.integer(m[key])
	return &number
}
