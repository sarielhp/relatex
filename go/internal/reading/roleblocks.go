package reading

import (
	"slices"
	"strings"
	"unicode"
)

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

// strangeItems are the most items of a title without its mark: a note mark the class sets itself.
const strangeItems = 2

// wholeRole reports whether count of the items of a text carry a role's marks, all but a note mark: more is another text beside it.
func wholeRole(count, items int) bool {
	return items-count <= strangeItems && count > items-count
}

// RepeatsTitle reports whether a line begins a title again that has begun with it: a class prints the title on a half title and on the title page.
func RepeatsTitle(title, line string) bool {
	first, begins := titleLetters(title), titleLetters(line)
	return begins != "" && (strings.HasPrefix(first, begins) ||
		first != "" && strings.HasPrefix(begins, first) && len([]rune(begins))-len([]rune(first)) <= strangeItems)
}

// titleLetters are the letters and digits of a text, small ones: a class may print one of the titles in capitals.
func titleLetters(text string) string {
	return strings.Map(func(character rune) rune {
		if unicode.IsLetter(character) || unicode.IsNumber(character) {
			return unicode.ToLower(character)
		}
		return -1
	}, text)
}

// TitleBlocks are the blocks, in reading order, that print the title alone: the first of those TeX set in the title role and those that
// follow it at once (a title with a displayed formula). None when the first prints other text too: the rest would be half a title.
func TitleBlocks(facts []*DiagnosticRecord, slots map[SlotKey]string, order []string) []string {
	marked, total, carrying := markedItems(facts), map[string]int{}, map[string]int{}
	if len(marked) == 0 {
		return nil
	}
	seen := map[[2]int64]bool{}
	for key, id := range slots {
		item := [2]int64{key.Owner, key.Slot}
		if seen[item] {
			continue
		}
		seen[item] = true
		total[id]++
		if marked[item] {
			carrying[id]++
		}
	}
	first := slices.IndexFunc(order, func(id string) bool { return carrying[id] > 0 })
	if first < 0 || !wholeRole(carrying[order[first]], total[order[first]]) {
		return nil
	}
	last := first + 1
	for last < len(order) && wholeRole(carrying[order[last]], total[order[last]]) {
		last++
	}
	return slices.Clone(order[first:last])
}
