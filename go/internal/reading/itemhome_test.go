package reading

import "testing"

// The row of a tasks environment is one line, read in its first item (2): the drawing 7 of the second item (3) and its formula 1 are that one's,
// and so is each use of a drawing in the item it was set in. The same drawing before the list, or in the words after it, stays there.
func TestADisplayOfATaskIsReadInItsItem(t *testing.T) {
	context := func(entity, parent int64) map[string]any {
		return map[string]any{"kind": "context", "entity": entity, "parent": parent}
	}
	flow := func(group string, owner, entity int64, items ...any) map[string]any {
		return map[string]any{"kind": "flow_candidate", "group": group, "owner": owner, "entity": entity, "items": items}
	}
	label := func(kind string) map[string]any {
		return map[string]any{"kind": "range", "range": taskLabelRange, "type": kind}
	}
	formula := func(id int64) any { return map[string]any{"type": "math", "formula": id} }
	word, drawing := map[string]any{"type": "text", "text": "a"}, map[string]any{"type": "graphic", "graphic": int64(7)}
	records := []map[string]any{
		flow("paragraph", 8, 0, word, drawing), context(1, 0),
		context(2, 1), flow("paragraph", 10, 2, drawing), label("begin"), flow("paragraph", 12, 2, word), label("end"),
		context(3, 1), context(4, 3), flow("math", 20, 4, formula(1), formula(1)), flow("paragraph", 21, 3, formula(1), formula(1), drawing),
		label("begin"), flow("hbox", 24, 3), flow("paragraph", 25, 3, word),
		flow("paragraph", 29, 2, drawing, word, formula(1), formula(1), drawing, formula(2)), label("end"),
		flow("paragraph", 32, 0, word, drawing, formula(1)),
	}
	e := &Evidence{input: &StreamInput{tasks: readTaskHomes(records)}}
	for _, one := range []struct{ owner, entity, slot, want int64 }{
		{29, 2, 1, 2}, {29, 2, 2, 2}, {29, 2, 3, 3}, {29, 2, 4, 3}, {29, 2, 5, 3}, {29, 2, 6, 2}, // the row
		{8, 0, 2, 0}, {32, 0, 2, 0}, {32, 0, 3, 0}, // other words
		{21, 3, 1, 3}, {20, 4, 1, 4}, // the item's own
	} {
		e.activeSlot = one.slot
		if got := e.homed(&FlowCandidate{Owner: one.owner, Entity: one.entity}); got.Entity != one.want || got.Owner != one.owner {
			t.Errorf("slot %d of %d: in %v, not in %d", one.slot, one.owner, got.Entity, one.want)
		}
	}
	if readTaskHomes([]map[string]any{context(1, 0), flow("paragraph", 9, 1, formula(1))}) != nil {
		t.Error("a document without tasks")
	}
}
