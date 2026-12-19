package sourcemap

// wireField holds one raw JSON field together with whether its key was present,
// so typed wire validators preserve exact missing-key errors and check order.
type wireField struct {
	value   any
	present bool
}

func readField(m map[string]any, key string) wireField {
	value, present := m[key]
	return wireField{value: value, present: present}
}

func (r *jsonReader) take(f wireField, key string) any {
	if !f.present && r.err == nil {
		r.err = missing(key)
	}
	return f.value
}

// wireObject wraps a decoded JSON object's raw map strictly for exact extra-key
// comparison against canonical wire output (group records).
type wireObject struct {
	raw map[string]any
}

// wirePlacement carries the fields shared by words and letters during span validation.
type wirePlacement struct {
	id        wireField
	text      wireField
	continues wireField
}

// wireWord is the typed wire view of one source map word record.
type wireWord struct {
	id              wireField
	page            wireField
	line            wireField
	text            wireField
	normalizedText  wireField
	sourcePrecision wireField
	continues       wireField
	boxes           wireField
	baseline        wireField
	origins         wireField
	letters         wireField
}

func (w wireWord) placement() wirePlacement {
	return wirePlacement{id: w.id, text: w.text, continues: w.continues}
}

func decodeWireWord(m map[string]any) wireWord {
	return wireWord{
		id:              readField(m, "id"),
		page:            readField(m, "page"),
		line:            readField(m, "line"),
		text:            readField(m, "text"),
		normalizedText:  readField(m, "normalized_text"),
		sourcePrecision: readField(m, "source_precision"),
		continues:       readField(m, "continues"),
		boxes:           readField(m, "boxes"),
		baseline:        readField(m, "baseline"),
		origins:         readField(m, "origins"),
		letters:         readField(m, "letters"),
	}
}

// wireLetter is the typed wire view of one glyph inside a math word.
type wireLetter struct {
	id      wireField
	text    wireField
	boxes   wireField
	origins wireField
}

func (l wireLetter) placement() wirePlacement {
	return wirePlacement{id: l.id, text: l.text}
}

func decodeWireLetter(m map[string]any) wireLetter {
	return wireLetter{
		id:      readField(m, "id"),
		text:    readField(m, "text"),
		boxes:   readField(m, "boxes"),
		origins: readField(m, "origins"),
	}
}

// wireOrigin is the typed wire view of one source origin record.
type wireOrigin struct {
	file         wireField
	line         wireField
	endLine      wireField
	precision    wireField
	sourceSHA256 wireField
	characters   wireField
	byteOffsets  wireField
	nativeColumn wireField
	nativeHint   wireField
}

func decodeWireOrigin(m map[string]any) wireOrigin {
	return wireOrigin{
		file:         readField(m, "file"),
		line:         readField(m, "line"),
		endLine:      readField(m, "end_line"),
		precision:    readField(m, "precision"),
		sourceSHA256: readField(m, "source_sha256"),
		characters:   readField(m, "characters"),
		byteOffsets:  readField(m, "byte_offsets"),
		nativeColumn: readField(m, "native_column"),
		nativeHint:   readField(m, "native_hint"),
	}
}

// wireGroup is the typed wire view of one logical_words entry.
type wireGroup struct {
	raw     wireObject
	wordIDs wireField
	origins wireField
	id      wireField
	text    wireField
}

func (g wireGroup) placement() wirePlacement {
	return wirePlacement{id: g.id, text: g.text}
}

func decodeWireGroup(m map[string]any) wireGroup {
	return wireGroup{
		raw:     wireObject{raw: m},
		wordIDs: readField(m, "word_ids"),
		origins: readField(m, "origins"),
		id:      readField(m, "id"),
		text:    readField(m, "text"),
	}
}

func (r *jsonReader) wireWords(value any) []wireWord {
	rows := r.records(value)
	result := make([]wireWord, len(rows))
	for i, row := range rows {
		result[i] = decodeWireWord(row)
	}
	return result
}

func (r *jsonReader) wireOriginAt(value any) wireOrigin {
	return decodeWireOrigin(r.object(value))
}

func (r *jsonReader) wireLetterAt(value any) wireLetter {
	return decodeWireLetter(r.object(value))
}

func (r *jsonReader) wireGroupAt(value any) wireGroup {
	return decodeWireGroup(r.object(value))
}

func (r *jsonReader) optionalWireInt(f wireField) *int64 {
	if !f.present || f.value == nil {
		return nil
	}
	number := r.integer(f.value)
	return &number
}
