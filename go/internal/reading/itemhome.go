package reading

// The package tasks (decision 270) sets the items of a row beside each other, each in a box of its own, and TeX ships the row as one line,
// that of the row's first item or of the words around the list. Words are read where they were set. A displayed formula or a drawing of a
// later item would be read with the line, in the first item, and all between them with it. It is read in the item it was set in.

// taskHomes are the items of tasks, and the item of each formula and drawing that the line of a row ships.
type taskHomes struct {
	parents map[int64]int64
	items   map[int64]bool
	homes   map[lineSlot]int64
}

// lineSlot is a place of a line, counted from 1.
type lineSlot struct {
	owner string
	slot  int64
}

// taskLabelRange is the collector's name of the paragraph of a task's label.
const taskLabelRange = "task_label"

// readTaskHomes follows the records: an item's paragraphs, its label and the line of its row, which may stand within the label's range. A line
// ships what the items before it hold, in their order; the same drawing used again in other words is not of the items.
func readTaskHomes(records []map[string]any) *taskHomes {
	homes := &taskHomes{parents: map[int64]int64{}, items: map[int64]bool{}, homes: map[lineSlot]int64{}}
	homes.findItems(records)
	if len(homes.items) == 0 {
		return nil
	}
	set := map[string][]int64{}
	inLabel, labelled := false, false
	for _, data := range records {
		record := newRecordView(data)
		if record.str("kind") == "range" && record.str("range") == taskLabelRange {
			inLabel, labelled = record.str("type") == "begin", false
		}
		group := record.str("group")
		if record.str("kind") != "flow_candidate" || group != "paragraph" && group != "math" {
			continue
		}
		entity, _ := record.optInt("entity")
		items, _ := record.list("items")
		if item := homes.item(entity); item != 0 && !labelled {
			keepHomes(set, items, item)
		} else {
			homes.takeHomes(set, items, toS(data["owner"]))
		}
		labelled = inLabel
	}
	return homes
}

// findItems finds the contexts of the document and the items: the first record of a label is the item's own.
func (h *taskHomes) findItems(records []map[string]any) {
	open := false
	for _, data := range records {
		record := newRecordView(data)
		entity, _ := record.optInt("entity")
		switch kind := record.str("kind"); {
		case kind == "range" && record.str("range") == taskLabelRange:
			open = record.str("type") == "begin"
		case kind == "context":
			h.parents[entity], _ = record.optInt("parent")
		case kind == "flow_candidate" && open:
			h.items[entity], open = true, false
		}
	}
}

// keepHomes notes the formulas and drawings of an item's paragraph. A displayed formula is recorded by itself and in its paragraph.
func keepHomes(set map[string][]int64, items []any, item int64) {
	eachHomed(items, func(key string, _ []int64) {
		if held := set[key]; key[0] != 'm' || len(held) == 0 || held[len(held)-1] != item {
			set[key] = append(held, item)
		}
	})
}

// takeHomes gives the formulas and drawings of a line their items, the first ones first.
func (h *taskHomes) takeHomes(set map[string][]int64, items []any, owner string) {
	eachHomed(items, func(key string, slots []int64) {
		if held := set[key]; len(held) > 0 {
			set[key] = held[1:]
			for _, slot := range slots {
				h.homes[lineSlot{owner, slot}] = held[0]
			}
		}
	})
}

// eachHomed calls use with every formula and drawing of a flow and its slots; the pieces of a formula follow each other.
func eachHomed(items []any, use func(key string, slots []int64)) {
	last, slots := "", []int64{}
	finish := func() {
		if last != "" {
			use(last, slots)
		}
	}
	for index, one := range items {
		data, _ := one.(map[string]any)
		key := ""
		switch kind := toS(data["type"]); {
		case kind == "math" && data["formula"] != nil:
			key = "math " + toS(data["formula"])
		case kind == "graphic" && data["graphic"] != nil:
			key = "graphic " + toS(data["graphic"])
		}
		if key != last || key != "" && key[0] == 'g' {
			finish()
			last, slots = key, nil
		}
		slots = append(slots, int64(index+1))
	}
	finish()
}

// item is the task a context is in, the nearest one; 0 outside of all.
func (h *taskHomes) item(entity int64) int64 {
	for depth := 0; depth < 64 && entity > 0; depth++ {
		if h.items[entity] {
			return entity
		}
		entity = h.parents[entity]
	}
	return 0
}

// homed is the owner of the displayed formula or the drawing at the active slot: the line that ships it, in the item it was set in.
func (e *Evidence) homed(owner *FlowCandidate) *FlowCandidate {
	homes := e.input.tasks
	if homes == nil {
		return owner
	}
	home, known := homes.homes[lineSlot{toS(owner.Owner), e.activeSlot}]
	entity, _ := owner.Entity.(int64)
	if !known || homes.item(entity) == home {
		return owner
	}
	moved := *owner
	moved.Entity = home
	return &moved
}
