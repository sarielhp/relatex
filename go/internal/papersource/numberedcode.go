package papersource

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// Code whose lines lineno numbers in the margin (\internallinenumbers around an alltt, papers4/1081). The collector
// records lineno's numbers as page decoration, as the numbers down the margin of a draft are. Those of code set in a box
// are more: TeX read the box again as one paragraph, whose flow items hold each number behind its line, and the text
// cites the lines by them. Such code is read as a listing (decision 120): its lines with their numbers and their
// indentation, each a target of the references to it.

// lineLabel is a label the auxiliary file gives lineno's \LineNumber as its value.
var lineLabel = regexp.MustCompile(`\A\\newlabel\{([^{}]+)\}\{\{\\@LN@ifgreat ?([0-9]+)\}`)

// marginNumber is one number the page decoration sets among the items of a paragraph.
type marginNumber struct {
	candidate   int64
	first, last int64
	text        string
}

// codeRecords is what the stream records tell of the paragraphs with margin numbers.
type codeRecords struct {
	numbers map[int64][]*marginNumber // by flow owner, in the order of the items
	next    map[reading.SlotKey]int64 // the paragraph that starts at a flow item
	first   map[int64]int64           // the paragraph each owner starts with
	texts   map[int64]string          // each paragraph's text as TeX spaced it
	mono    map[int64]bool            // the typewriter fonts
}

func readCodeRecords(records []map[string]any) *codeRecords {
	read := &codeRecords{numbers: map[int64][]*marginNumber{}, next: map[reading.SlotKey]int64{}, first: map[int64]int64{},
		texts: map[int64]string{}, mono: map[int64]bool{}}
	for _, record := range records {
		if record["code"] == "excluded_page_decoration" {
			read.decoration(record)
		}
	}
	if len(read.numbers) == 0 {
		return read
	}
	paragraph := int64(0) // the flow candidate's owner: its text's record follows it
	for _, record := range records {
		owner, _ := record["owner"].(int64)
		slot, _ := record["slot"].(int64)
		switch {
		case record["kind"] == "slot_fact" && record["type"] == "paragraph_boundary":
			next, _ := record["next_owner"].(int64)
			previous, _ := record["previous_owner"].(int64)
			read.next[reading.SlotKey{Owner: owner, Slot: slot}] = next
			read.first[owner] = cmp.Or(read.first[owner], previous)
		case record["kind"] == "candidate":
			read.texts[paragraph], _ = record["text"].(string)
		case record["kind"] == "flow_candidate":
			paragraph = owner
		case record["kind"] == "font" && record["type"] == "declared":
			style, _ := record["style"].(map[string]any)
			font, _ := record["font"].(int64)
			read.mono[font] = style["generic"] == "monospace"
		}
	}
	return read
}

// decoration adds a glyph of the page decoration to the number it belongs to.
func (read *codeRecords) decoration(record map[string]any) {
	owner, owned := record["owner"].(int64)
	slot, _ := record["slot"].(int64)
	candidate, _ := record["candidate"].(int64)
	text, _ := record["text"].(string)
	if !owned || slot == 0 {
		return
	}
	numbers := read.numbers[owner]
	if last := len(numbers) - 1; last >= 0 && numbers[last].candidate == candidate && numbers[last].last == slot-1 {
		numbers[last].last, numbers[last].text = slot, numbers[last].text+text
		return
	}
	read.numbers[owner] = append(numbers, &marginNumber{candidate: candidate, first: slot, last: slot, text: text})
}

// bindNumberedCode reads the paragraphs whose lines carry margin numbers as listings. It returns the print tree with those
// listings in it, each in the box its paragraph is set in.
func (s *Source) bindNumberedCode(input *reading.StreamInput, records []map[string]any, tree []printtree.Entity) ([]printtree.Entity, error) {
	read := readCodeRecords(records)
	if len(read.numbers) == 0 {
		return tree, nil
	}
	furniture, last := map[int64]bool{}, int64(0)
	for _, entity := range tree {
		last = max(last, entity.ID)
		furniture[entity.ID] = entity.Type == "furniture"
	}
	for _, candidate := range input.FlowCandidates {
		owner, _ := candidate.Owner.(int64)
		numbers := read.numbers[owner]
		if len(numbers) == 0 || candidate.Group != "paragraph" || candidate.Role != "paragraph" || furniture[candidate.BoxEntity] ||
			!countingUp(numbers) || numbers[len(numbers)-1].last > int64(len(candidate.Items)) || onlyNumbers(candidate, numbers) {
			continue
		}
		starts, ends, ok := read.codeRows(candidate, numbers)
		if !ok && len(numbers) > 1 { // one number is a page's: its foot's or its head's
			s.diagnostics.Add("text.line_numbers", fmt.Sprintf("the line numbers %s to %s are not shown: the lines they stand beside are not code",
				numbers[0].text, numbers[len(numbers)-1].text), int64(len(numbers)))
		}
		if !ok {
			continue
		}
		context := input.AddCode(candidate, starts, ends)
		last++
		tree = append(slices.Clip(tree), printtree.Entity{ID: last, Type: "listing", Class: printtree.ClassBox, Parent: candidate.BoxEntity,
			Info: map[string]any{"role": "code", "context": context}})
		read.indent(input, candidate, starts)
	}
	if input.CodeStarts == nil {
		return tree, nil
	}
	labels, err := s.lineLabels()
	input.CodeLabels = labels
	return tree, err
}

// countingUp tells numbers that grow from item to item.
func countingUp(numbers []*marginNumber) bool {
	last := int64(-1)
	for _, number := range numbers {
		value, err := strconv.ParseInt(number.text, 10, 64)
		if err != nil || value <= last {
			return false
		}
		last = value
	}
	return true
}

// onlyNumbers tells a paragraph that prints nothing but its numbers, a page's furniture.
func onlyNumbers(candidate *reading.FlowCandidate, numbers []*marginNumber) bool {
	count := 0
	for _, number := range numbers {
		count += int(number.last - number.first + 1)
	}
	return count == len(candidate.Items)
}

// codeRows are the rows of the paragraph, each up to its number: by the item that starts each, and the blank ones after
// its last item. It has none when a row does not start a paragraph of its own or is not set in a typewriter face: TeX
// broke running text there, and its lines are not the author's.
func (read *codeRecords) codeRows(candidate *reading.FlowCandidate, numbers []*marginNumber) (starts, ends reading.CodeRows, ok bool) {
	owner, _ := candidate.Owner.(int64)
	starts, ends = reading.CodeRows{}, reading.CodeRows{}
	blank := []reading.CodeRow{}
	from, last := int64(1), int64(0)
	place := func(to int64, row reading.CodeRow) bool {
		if from > to {
			blank = append(blank, row)
			return true
		}
		start := reading.SlotKey{Owner: owner, Slot: from}
		if from > 1 && read.next[start] == 0 || !read.typewritten(candidate.Items[from-1:to]) {
			return false
		}
		starts[start], blank, last = append(blank, row), nil, to
		return true
	}
	for _, number := range numbers {
		if !place(number.first-1, reading.CodeRow{First: number.first, Last: number.last, Number: number.text}) {
			return nil, nil, false
		}
		from = number.last + 1
	}
	if end := int64(len(candidate.Items)); from <= end && !place(end, reading.CodeRow{}) {
		return nil, nil, false
	}
	if len(blank) > 0 {
		ends[reading.SlotKey{Owner: owner, Slot: last}] = blank
	}
	return starts, ends, last > 0
}

// typewritten tells items whose text is set in a typewriter face.
func (read *codeRecords) typewritten(items []*reading.FlowItem) bool {
	return !slices.ContainsFunc(items, func(item *reading.FlowItem) bool {
		font, _ := item.Style.(int64)
		return item.Type == "text" && !read.mono[font]
	})
}

// indent records the spaces each row's code starts with behind the longest number: those of its paragraph's text.
func (read *codeRecords) indent(input *reading.StreamInput, candidate *reading.FlowCandidate, starts reading.CodeRows) {
	if input.CodeIndents == nil {
		input.CodeIndents = map[reading.SlotKey]int64{}
	}
	width := 0
	for _, rows := range starts {
		width = max(width, len(rows[len(rows)-1].Number))
	}
	for start, rows := range starts {
		paragraph := read.next[start]
		if start.Slot == 1 {
			paragraph = read.first[start.Owner]
		}
		spaces := int64(1+width-len(rows[len(rows)-1].Number)) + reading.CodeSpaces(read.texts[paragraph])
		if candidate.Items[start.Slot-1].Space != "" {
			spaces--
		}
		input.CodeIndents[start] = spaces
	}
}

// lineLabels are the labels the settled auxiliary file gives the number of a line.
func (s *Source) lineLabels() ([]reading.CodeLabel, error) {
	lines, _, err := s.auxiliaryLines(s.adapter+"/output/", s.job+".aux")
	if err != nil {
		return nil, err
	}
	labels := []reading.CodeLabel{}
	for _, line := range lines {
		if match := lineLabel.FindStringSubmatch(line); match != nil {
			labels = append(labels, reading.CodeLabel{Name: match[1], Number: match[2]})
		}
	}
	return labels, nil
}

// withoutCodeNumbers are the records without those that call the numbers beside lines of code page decoration: the
// document shows the numbers, so they are text of its lines.
func withoutCodeNumbers(records []map[string]any, input *reading.StreamInput) []map[string]any {
	if input.CodeStarts == nil {
		return records
	}
	numbers := map[reading.SlotKey]bool{}
	for _, rows := range []reading.CodeRows{input.CodeStarts, input.CodeEnds} {
		for key, list := range rows {
			for _, row := range list {
				for slot := row.First; slot <= row.Last; slot++ {
					numbers[reading.SlotKey{Owner: key.Owner, Slot: slot}] = true
				}
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(records), func(record map[string]any) bool {
		owner, _ := record["owner"].(int64)
		slot, _ := record["slot"].(int64)
		return record["code"] == "excluded_page_decoration" && numbers[reading.SlotKey{Owner: owner, Slot: slot}]
	})
}
