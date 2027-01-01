package papersource

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// Words the background of a listing prints behind its code (decision 120): backgroundcolor=\color{white}literate, a comma
// missing, sets the words of the next option into every line and every part of a broken one, white on the white band of the background, and goes back to the
// line's start before the code (papers6/0793). Nobody sees them, and in a line they would read as code. They are page
// decoration, and a diagnostic names them. Three things prove it: the words and the band have the colour of the paper, and TeX
// set the code on top of them. Words in another colour, or with room of their own, stay.

// behindLine is a printed line of code that starts with white words, its paragraph holding a white band. A paragraph has one for
// each part a long line is broken in (breaklines).
type behindLine struct {
	owner   int64
	listing int64 // 0 outside listings
	words   []reading.SlotKey
	text    string
	code    int64 // the slot of the first printed item after the words, 0 for none
	alone   bool  // the paragraph prints nothing but white words
	opens   bool  // the paragraph starts with the words
	items   []*reading.FlowItem
	// The places of the last white word and of the code, from the glyph map.
	last, start glyphPlace
}

type glyphPlace struct {
	page int
	x, y int64
	set  bool
}

// covered tells whether the line's code is printed on top of its white words.
func (line *behindLine) covered() bool {
	return line.last.set && line.start.set && line.last.page == line.start.page &&
		apart(line.last.y, line.start.y) <= levelTolerance && line.start.x < line.last.x
}

// dropSpace takes the space off the line's first code: TeX put it behind the hidden words, and bindCodeIndents measures the
// indentation it belongs to. In the later parts of a broken line it is the author's space between two words.
func (line *behindLine) dropSpace() {
	if !line.opens || line.code == 0 || line.items[line.code-1].Space == "" {
		return
	}
	first := line.items[line.code-1].Clone()
	first.Space, first.HasSpace = "", false
	line.items[line.code-1] = first
}

// bindWordsBehindCode takes the words behind the code of a listing out of the reading's input, and returns their flow items
// (Page is 0).
func (s *Source) bindWordsBehindCode(input *reading.StreamInput, records []map[string]any, tree []printtree.Entity) (map[reading.SlotKey]bool, error) {
	if _, inventoried := s.manifest[s.streamPath+".glyphs.jsonl"]; !inventoried {
		return nil, nil
	}
	lines := behindLines(input, records, tree)
	if len(lines) == 0 {
		return nil, nil
	}
	if _, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		placeBehind(page, lines)
		return true, nil
	}); err != nil {
		return nil, err
	}
	hidden, texts := map[reading.SlotKey]bool{}, omap.New[string, int]()
	for _, line := range provenBehind(input, lines) {
		for _, word := range line.words {
			hidden[word] = true
		}
		line.dropSpace()
		count, _ := texts.Get(line.text)
		texts.Set(line.text, count+1)
	}
	if len(hidden) == 0 {
		return nil, nil
	}
	input.FlowOccurrences, input.Behind = withoutSlots(input.FlowOccurrences, hidden), hidden
	named, total := []string{}, int64(0)
	texts.Each(func(text string, count int) {
		named, total = append(named, fmt.Sprintf("%d times %q", count, text)), total+int64(count)
	})
	s.diagnostics.Add("code.words_behind", "words printed behind the code of a listing in the colour of the paper are left out: "+
		strings.Join(named, ", "), total)
	return hidden, nil
}

// behindLines are the lines that start with white words in paragraphs with a white band, by their owner.
func behindLines(input *reading.StreamInput, records []map[string]any, tree []printtree.Entity) map[int64][]*behindLine {
	white, band := map[reading.SlotKey]bool{}, map[int64]bool{}
	for _, record := range records {
		if record["kind"] != "slot_fact" || record["color"] != contrast.Paper {
			continue
		}
		owner, _ := record["owner"].(int64)
		slot, _ := record["slot"].(int64)
		switch record["type"] {
		case "text_paint":
			white[reading.SlotKey{Owner: owner, Slot: slot}] = true
		case "rule_paint":
			band[owner] = true
		}
	}
	if len(white) == 0 || len(band) == 0 {
		return nil
	}
	entities := make(map[int64]printtree.Entity, len(tree))
	for _, entity := range tree {
		entities[entity.ID] = entity
	}
	printed := map[reading.SlotKey]bool{}
	for _, row := range input.FlowOccurrences {
		owner, _ := row.Owner.(int64)
		for slot := row.First; band[owner] && slot <= row.Last; slot++ {
			printed[reading.SlotKey{Owner: owner, Slot: slot}] = true
		}
	}
	lines := map[int64][]*behindLine{}
	for _, candidate := range input.FlowCandidates {
		owner, numbered := candidate.Owner.(int64)
		if !numbered || !band[owner] || candidate.Group != "paragraph" {
			continue
		}
		for _, line := range whiteRuns(candidate, owner, white, printed) {
			line.listing = enclosingListing(candidate.BoxEntity, entities)
			lines[owner] = append(lines[owner], line)
		}
	}
	return lines
}

// whiteRuns are the runs of white words the paragraph prints, rules among them. Items that are not printed are the copies of the
// words TeX holds ready for every place where the line may break.
func whiteRuns(candidate *reading.FlowCandidate, owner int64, white, printed map[reading.SlotKey]bool) []*behindLine {
	var runs []*behindLine
	var run *behindLine
	alone := true
	for index, item := range candidate.Items {
		key := reading.SlotKey{Owner: owner, Slot: int64(index + 1)}
		switch {
		case !printed[key] || item.Type == "unsupported" && item.Text == "[rule]":
		case item.Type == "text" && white[key]:
			if run == nil {
				run = &behindLine{owner: owner, opens: alone, items: candidate.Items}
				runs = append(runs, run)
			}
			run.words = append(run.words, key)
			run.text += item.Space + item.Text
		default:
			alone = false
			if run != nil {
				run.code, run = key.Slot, nil
			}
		}
	}
	for _, found := range runs {
		found.text, found.alone = strings.TrimSpace(found.text), alone
	}
	return runs
}

// placeBehind reads where the page sets each line's last white word and the start of its code.
func placeBehind(page glyphMapPage, lines map[int64][]*behindLine) {
	g := page.Glyphs
	size := len(g.Text)
	if slices.ContainsFunc([]int{len(g.DX), len(g.DY), len(g.Owner), len(g.Slot), len(g.Flags)}, func(column int) bool { return column != size }) {
		return
	}
	x, y := int64(0), int64(0)
	for at := range size {
		x, y = x+g.DX[at], y+g.DY[at]
		if g.Flags[at]&unknownPosition != 0 {
			continue
		}
		place := glyphPlace{page: page.Page, x: x, y: y, set: true}
		for _, line := range lines[g.Owner[at]] {
			switch {
			case g.Slot[at] == line.words[len(line.words)-1].Slot:
				line.last = place
			case g.Slot[at] == line.code && !line.start.set:
				line.start = place
			}
		}
	}
}

// provenBehind are the lines whose white words are the background's, in reading order: lines with code on top of them, and of
// the same listings the paragraphs of white words alone, in the listing or right before or behind it (its frame).
func provenBehind(input *reading.StreamInput, lines map[int64][]*behindLine) []*behindLine {
	listings, owners := map[int64]bool{}, printedOwners(input.FlowOccurrences)
	for _, owner := range owners {
		for _, line := range lines[owner] {
			if line.listing != 0 && line.covered() {
				listings[line.listing] = true
			}
		}
	}
	beside := func(index int) bool {
		return index >= 0 && index < len(owners) && len(lines[owners[index]]) > 0 && listings[lines[owners[index]][0].listing]
	}
	order, seen := []*behindLine{}, map[int64]bool{}
	for index, owner := range owners {
		if seen[owner] {
			continue
		}
		seen[owner] = true
		for _, line := range lines[owner] {
			if listings[line.listing] && (line.alone || line.covered()) || line.alone && (beside(index-1) || beside(index+1)) {
				order = append(order, line)
			}
		}
	}
	return order
}

// printedOwners are the owners of the occurrences in the order of the page, each once for every place it stands in.
func printedOwners(rows []reading.FlowOccurrence) []int64 {
	owners := make([]int64, len(rows))
	for index, row := range rows {
		owners[index], _ = row.Owner.(int64)
	}
	return slices.Compact(owners)
}

// withoutSlots are the occurrences without the slots, each in the parts that remain.
func withoutSlots(rows []reading.FlowOccurrence, hidden map[reading.SlotKey]bool) []reading.FlowOccurrence {
	kept := make([]reading.FlowOccurrence, 0, len(rows))
	for _, row := range rows {
		owner, _ := row.Owner.(int64)
		first := row.First
		for slot := row.First; slot <= row.Last; slot++ {
			if !hidden[reading.SlotKey{Owner: owner, Slot: slot}] {
				continue
			}
			if first < slot {
				part := row
				part.First, part.Last = first, slot-1
				kept = append(kept, part)
			}
			first = slot + 1
		}
		if first <= row.Last {
			row.First = first
			kept = append(kept, row)
		}
	}
	return kept
}

// withWordsBehind are the records with the words behind code as page decoration, as the collector writes a page's furniture:
// their glyphs belong to no block. They name no text, for the page has none to show.
func withWordsBehind(records []map[string]any, behind map[reading.SlotKey]bool) []map[string]any {
	records = slices.Clip(records)
	for _, record := range records {
		owner, _ := record["owner"].(int64)
		slot, _ := record["slot"].(int64)
		if record["kind"] == "slot_fact" && record["type"] == "text_paint" && behind[reading.SlotKey{Owner: owner, Slot: slot}] {
			records = append(records, map[string]any{"kind": "diagnostic", "code": "excluded_page_decoration", "source": "words-behind-code",
				"owner": owner, "slot": slot, "page": record["page"]})
		}
	}
	return records
}
