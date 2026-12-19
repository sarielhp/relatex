package sourcemap

import "fmt"

// ValidateGroups checks the legacy source-map-1.2 continuation records.
func ValidateGroups(m map[string]any) error {
	r := &jsonReader{}
	words := r.wireWords(r.field(m, "words"))
	positions := make(map[any]int, len(words))
	for index, word := range words {
		positions[r.key(r.take(word.id, "id"), false)] = index
	}
	if !r.require(len(positions) == len(words), "Duplicate native source word identity") {
		return r.err
	}
	logical, ok := r.field(m, "logical_words").([]any)
	if !r.require(ok, "Logical source words must be an array") {
		return r.err
	}
	used := map[string]bool{}
	for _, value := range logical {
		group := r.wireGroupAt(value)
		if r.err != nil {
			r.err = refusal("Logical source word must be an object")
			return r.err
		}
		ids := r.membership(r.take(group.wordIDs, "word_ids"), used)
		if r.err != nil {
			return r.err
		}
		chain := r.legacyChain(ids, words, positions)
		r.validateBreaks(chain)
		if r.err != nil {
			return r.err
		}
		originValue := r.take(group.origins, "origins")
		if !r.matchesGroup(group, chain, originValue, "Source continuation changed native fragments or text") {
			return r.err
		}
		origins := r.array(originValue)
		precisions := make([]string, len(origins))
		for index, origin := range origins {
			precisions[index], _ = r.wireOriginAt(origin).precision.value.(string)
		}
		if !r.require(HasLiteralEvidence(precisions), "Source continuation needs literal source evidence") {
			return r.err
		}
		for _, id := range ids {
			used[id] = true
		}
	}
	return nil
}

func (r *jsonReader) membership(value any, used map[string]bool) []string {
	ids, ok := value.([]any)
	const invalid = "Invalid source continuation membership"
	if !r.require(ok && len(ids) >= 2 && len(ids) <= maxFragments, invalid) {
		return nil
	}
	result := make([]string, len(ids))
	for index, id := range ids {
		text, ok := id.(string)
		if !r.require(ok && !used[text], invalid) {
			return nil
		}
		result[index] = text
	}
	return result
}

func (r *jsonReader) legacyChain(ids []string, words []wireWord, positions map[any]int) []wireWord {
	chain := make([]wireWord, len(ids))
	previous := -1
	for index, id := range ids {
		position, found := positions[id]
		if !r.require(found, "Dangling source continuation fragment") ||
			!r.require(previous < 0 || position == previous+1, "Source continuation fragments are not adjacent") {
			return nil
		}
		previous = position
		chain[index] = words[position]
	}
	return chain
}

func (r *jsonReader) validateBreaks(chain []wireWord) {
	texts := make([]string, len(chain))
	for index, word := range chain {
		texts[index] = r.string(r.take(word.text, "text"))
	}
	for index := 0; r.err == nil && index+1 < len(chain); index++ {
		left, right := chain[index], chain[index+1]
		valid := hyphen.MatchString(texts[index]) && !(r.equal(left.page.value, right.page.value) && r.equal(left.line.value, right.line.value))
		if !r.require(valid, "Source continuation has no retained break") {
			return
		}
	}
}

func (v *sourceValidator) validateLogical(value any, words []wireWord, positions map[any]int) error {
	for _, item := range v.array(value) {
		group := v.wireGroupAt(item)
		chain, adjacent := v.linkedChain(v.array(v.take(group.wordIDs, "word_ids")), words, positions)
		if v.err != nil {
			return v.err
		}
		origins := v.array(v.take(group.origins, "origins"))
		const invalid = "Invalid hyphenated source word"
		if !v.require(adjacent, invalid) || !v.matchesGroup(group, chain, origins, invalid) ||
			!v.require(len(origins) == 1 && v.wireOriginAt(origins[0]).precision.value == "exact", invalid) {
			return v.err
		}
		if err := v.validatePlacement(group.placement(), v.wireOriginAt(origins[0])); err != nil {
			return err
		}
	}
	return v.err
}

func (r *jsonReader) linkedChain(ids []any, words []wireWord, positions map[any]int) ([]wireWord, bool) {
	chain := make([]wireWord, len(ids))
	indexes := make([]int, len(ids))
	for index, id := range ids {
		position, ok := positions[r.key(id, len(positions) == 0)]
		if !ok {
			text := r.string(id)
			if r.check(sourceKeyMissing(text)) != nil {
				return nil, false
			}
		}
		if r.err != nil {
			return nil, false
		}
		indexes[index] = position
		chain[index] = words[position]
	}
	for index := 0; index+1 < len(chain); index++ {
		if !r.canonicalEqual(chain[index].continues.value, ids[index+1]) || indexes[index+1] != indexes[index]+1 {
			return chain, false
		}
	}
	return chain, len(chain) >= 2 && len(chain) <= maxFragments
}

func (r *jsonReader) matchesGroup(group wireGroup, chain []wireWord, origins any, invalid string) bool {
	if r.err != nil {
		return false
	}
	wire := groupJSON{ids: make([]any, len(chain)), boxes: []any{}, fragments: make([]any, len(chain))}
	texts := make([]string, len(chain))
	for index, word := range chain {
		wire.ids[index] = r.take(word.id, "id")
	}
	for index, word := range chain {
		texts[index] = r.string(r.take(word.text, "text"))
	}
	wire.page = r.take(chain[0].page, "page")
	for index, word := range chain {
		page := r.take(word.page, "page")
		samePage := r.canonicalEqual(page, wire.page)
		boxes := copyBoxes(r.array(r.take(word.boxes, "boxes")))
		baseline := jsonArray(r.array(r.take(word.baseline, "baseline")))
		if samePage {
			wire.boxes = append(wire.boxes, boxes...)
		}
		wire.fragments[index] = fragmentJSON(wire.ids[index], page, boxes, baseline)
		if index == 0 {
			wire.baseline = baseline
		}
	}
	wire.origins = r.array(origins)
	precisions := make([]string, len(wire.origins))
	for index, origin := range wire.origins {
		precisions[index] = fmt.Sprint(r.take(r.wireOriginAt(origin).precision, "precision"))
	}
	if r.err != nil {
		return false
	}
	description, err := describeGroup(wire.ids, texts, precisions)
	return r.check(err) == nil && r.require(r.canonicalEqual(group.raw.raw, wire.object(description)), invalid)
}

func copyBoxes(boxes []any) []any {
	result := jsonArray(boxes)
	for index, box := range result {
		if coords, ok := box.([]any); ok {
			result[index] = jsonArray(coords)
		}
	}
	return result
}
