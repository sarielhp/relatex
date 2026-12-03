package reading

import "strings"

// intOf is a record's integer, 0 when it is none: reading the role marks never fails on a record it cannot read.
func intOf(value any) int64 {
	number, _ := value.(int64)
	return number
}

// markedItems are the flow items (owner, slot) the observed role facts' spans cover.
func markedItems(facts []*DiagnosticRecord) map[[2]int64]bool {
	marked := map[[2]int64]bool{}
	for _, fact := range facts {
		for _, span := range fact.Spans {
			for slot := span.First; slot <= span.Last; slot++ {
				marked[[2]int64{span.Owner, slot}] = true
			}
		}
	}
	return marked
}

// markedBlocks are the reading blocks (by id, a run-in title's suffix removed) most of whose flow items carry a
// role mark.
func markedBlocks(slots map[SlotKey]string, marked map[[2]int64]bool) map[string]bool {
	total, carrying := map[string]int{}, map[string]int{}
	seen := map[[2]int64]bool{}
	for key, id := range slots {
		item := [2]int64{key.Owner, key.Slot}
		if seen[item] {
			continue
		}
		seen[item] = true
		id = strings.TrimSuffix(id, TitleSuffix)
		total[id]++
		if marked[item] {
			carrying[id]++
		}
	}
	whole := map[string]bool{}
	for id, count := range carrying {
		if 2*count > total[id] {
			whole[id] = true
		}
	}
	return whole
}

// RoleBlocksTyped are the reading blocks (by id) most of whose flow items carry the marks of one role of the class's profile
// ("title", "abstract"): the blocks TeX set while that role's tap ran. None when roles-0.1 is not enabled.
func RoleBlocksTyped(enabled bool, facts []*DiagnosticRecord, slots map[SlotKey]string) map[string]bool {
	if !enabled {
		return nil
	}
	return markedBlocks(slots, markedItems(facts))
}
