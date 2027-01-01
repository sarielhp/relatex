package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// The spaces and blank lines of code the author typed (verbatim, alltt, semiverbatim, fancyvrb). A flow item tells only that
// there is a space before it, for TeX makes one of several everywhere else; the collector (tex/relatex-area-code.lua)
// records for each line how many the author has, and the blank lines before it.

// typedLine is a line of typed code: its flow owner, the item its code starts at (its number and the side of its frame
// may stand before it), the spaces before its items and the blank lines before it.
type typedLine struct {
	owner  *reading.FlowCandidate
	start  int64
	spaces map[int64]int
	blank  int
}

// at is the line's flow item in the reading.
func (line typedLine) at(slot int64) reading.SlotKey {
	id, _ := line.owner.Owner.(int64)
	return reading.SlotKey{Owner: id, Slot: slot}
}

// bindTypedLines gives the lines of typed code the spaces inside them and their blank lines.
func bindTypedLines(input *reading.StreamInput, records []map[string]any) []typedLine {
	lines := typedLines(input, records)
	input.CodeBlanks = map[reading.SlotKey]int{}
	for _, line := range lines {
		input.CodeBlanks[line.at(1)] = line.blank
		line.space()
	}
	return lines
}

// indentTypedLines starts each line with the spaces it has more than the leftmost of its listing. In a listing whose
// columns the collector recorded, bindCodeIndents measured them on the page.
func indentTypedLines(input *reading.StreamInput, lines []typedLine, records []map[string]any, tree []printtree.Entity) {
	if len(lines) == 0 {
		return
	}
	left := map[any]int{}
	for _, line := range lines {
		if indent, known := left[line.owner.Entity]; !known || line.spaces[line.start] < indent {
			left[line.owner.Entity] = line.spaces[line.start]
		}
	}
	entities := make(map[int64]printtree.Entity, len(tree))
	for _, entity := range tree {
		entities[entity.ID] = entity
	}
	widths := listingColumns(records)
	if input.CodeIndents == nil {
		input.CodeIndents = map[reading.SlotKey]int64{}
	}
	for _, line := range lines {
		if widths[enclosingListing(line.owner.BoxEntity, entities)] == 0 {
			input.CodeIndents[line.at(line.start)] = int64(line.spaces[line.start] - left[line.owner.Entity])
		}
	}
}

// typedLines are the lines the records name, in their order.
func typedLines(input *reading.StreamInput, records []map[string]any) []typedLine {
	owners := map[int64]*reading.FlowCandidate{}
	for _, candidate := range input.FlowCandidates {
		if id, numbered := candidate.Owner.(int64); numbered && candidate.Role == "code" {
			owners[id] = candidate
		}
	}
	lines := []typedLine{}
	for _, record := range records {
		if record["kind"] != "listing" || record["type"] != "line" {
			continue
		}
		id, _ := record["owner"].(int64)
		start, _ := record["start"].(int64)
		if owners[id] == nil || start < 1 || start > int64(len(owners[id].Items)) {
			continue
		}
		line := typedLine{owner: owners[id], start: start, spaces: map[int64]int{}}
		blank, _ := record["blank"].(int64)
		line.blank = int(blank)
		pairs, _ := record["spaces"].([]any)
		for _, value := range pairs {
			if pair, _ := value.([]any); len(pair) == 2 {
				slot, _ := pair[0].(int64)
				count, _ := pair[1].(int64)
				line.spaces[slot] = int(count)
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// space puts the author's spaces before the line's items. Those before the code are the line's indentation; one space
// parts it from its number, and the rules between them, the side of a frame or the ground of a marked line, have none.
func (line typedLine) space() {
	items, numbered := slices.Clone(line.owner.Items), ""
	for at, item := range items {
		slot := int64(at + 1)
		count := line.spaces[slot]
		if slot > line.start && count < 2 {
			continue
		}
		items[at] = item.Clone()
		switch {
		case slot > line.start:
			items[at].Space = strings.Repeat(" ", count)
		case slot == line.start:
			items[at].Space = numbered
		case item.Type == "text":
			numbered = " "
		default:
			items[at].Space = ""
		}
	}
	line.owner.Items = items
}
