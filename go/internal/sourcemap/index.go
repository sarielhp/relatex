package sourcemap

import "strconv"

// SourceIndex lists selected word IDs by file and line, in reading order.
type SourceIndex struct{ rows map[string]map[int64][]string }

// Add indexes a selected word at each line of an origin's inclusive span.
func (s *SourceIndex) Add(id string, origin Origin) {
	last := origin.Line
	if origin.EndLine != nil {
		last = *origin.EndLine
	}
	if s.rows == nil {
		s.rows = map[string]map[int64][]string{}
	}
	indexSpan(s.rows, indexEntry[string]{id, origin.File, origin.Line, last}, func(a, b string) bool { return a == b })
}

// Map encodes the index with decimal line keys at the JSON boundary.
func (s *SourceIndex) Map() map[string]any { return indexJSON(s.rows) }

type indexEntry[ID any] struct {
	id          ID
	file        string
	first, last int64
}

func indexSpan[ID any](index map[string]map[int64][]ID, entry indexEntry[ID], equal func(ID, ID) bool) {
	rows := index[entry.file]
	if rows == nil {
		rows = map[int64][]ID{}
		index[entry.file] = rows
	}
	for line := entry.first; line <= entry.last; line++ {
		if !containsID(rows[line], entry.id, equal) {
			rows[line] = append(rows[line], entry.id)
		}
		if line == entry.last {
			break
		}
	}
}

func containsID[ID any](ids []ID, id ID, equal func(ID, ID) bool) bool {
	for _, current := range ids {
		if equal(current, id) {
			return true
		}
	}
	return false
}

func indexJSON[ID any](index map[string]map[int64][]ID) map[string]any {
	result := make(map[string]any, len(index))
	for file, rows := range index {
		encoded := make(map[string]any, len(rows))
		for line, ids := range rows {
			encoded[strconv.FormatInt(line, 10)] = jsonArray(ids)
		}
		result[file] = encoded
	}
	return result
}

// Index reads the lookup index from the selected words at a JSON boundary.
func Index(m map[string]any) (map[string]any, error) {
	selected, err := Selection(m)
	if err != nil {
		return nil, err
	}
	r := &jsonReader{}
	index := map[string]map[int64][]any{}
	for _, word := range selected {
		id := r.field(word, "id")
		for _, value := range r.array(r.field(word, "origins")) {
			entry := r.indexEntry(id, r.wireOriginAt(value))
			if r.err != nil {
				return nil, r.err
			}
			indexSpan(index, entry, r.canonicalEqual)
			if r.err != nil {
				return nil, r.err
			}
		}
		if r.err != nil {
			return nil, r.err
		}
	}
	return indexJSON(index), nil
}

func (r *jsonReader) indexEntry(id any, origin wireOrigin) indexEntry[any] {
	file := r.string(r.take(origin.file, "file"))
	first := r.integer(r.take(origin.line, "line"))
	last := first
	if origin.endLine.present {
		last = r.integer(origin.endLine.value)
	}
	return indexEntry[any]{id, file, first, last}
}
