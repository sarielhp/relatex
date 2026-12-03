package sourcemap

// groups reads the logical word records for versions that carry them.
func (r *jsonReader) groups(m map[string]any) []map[string]any {
	if m["schema_version"] != "source-map-1.2" && m["schema_version"] != Schema {
		return nil
	}
	return r.records(r.field(m, "logical_words"))
}

// Selection returns the original wire rows with each logical word in place of
// its fragments. Readers that publish wire rows retain their extra fields.
func Selection(m map[string]any) ([]map[string]any, error) {
	r := &jsonReader{}
	groups := r.groups(m)
	if r.err != nil {
		return nil, r.err
	}
	if len(groups) == 0 {
		words := r.records(r.field(m, "words"))
		return words, r.err
	}
	starts := map[any]int{}
	members := map[any]bool{}
	for index, group := range groups {
		ids := r.array(r.field(group, "word_ids"))
		starts[r.key(r.at(ids, 0), false)] = index
		for _, id := range ids {
			members[r.key(id, false)] = true
		}
		if r.err != nil {
			return nil, r.err
		}
	}
	result := []map[string]any{}
	for _, word := range r.records(r.field(m, "words")) {
		id := r.key(r.field(word, "id"), false)
		if index, ok := starts[id]; ok {
			result = append(result, groups[index])
		} else if !members[id] {
			result = append(result, word)
		}
	}
	return result, r.err
}

// Membership returns each original word's selection row at the JSON boundary.
func Membership(m map[string]any) (map[string]map[string]any, error) {
	r := &jsonReader{}
	result := map[string]map[string]any{}
	for _, word := range r.records(r.field(m, "words")) {
		result[r.string(r.field(word, "id"))] = word
	}
	for _, group := range r.groups(m) {
		for _, id := range r.array(r.field(group, "word_ids")) {
			result[r.string(id)] = group
		}
	}
	return result, r.err
}
