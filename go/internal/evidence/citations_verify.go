package evidence

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/omap"
)

func (c *citationEvidence) bibliography() error {
	frames, err := c.index("bibliography_begin", "bibliography")
	if err != nil {
		return err
	}
	frameEnds, err := c.index("bibliography_end", "bibliography")
	if err != nil {
		return err
	}
	if c.entries, err = c.index("bibliography_entry", "entry"); err != nil {
		return err
	}
	anchors, err := c.index("bibliography_anchor", "entry")
	if err != nil {
		return err
	}
	ends, err := c.index("bibliography_entry_end", "entry")
	if err != nil {
		return err
	}
	if !slices.Equal(c.entries.Keys(), anchors.Keys()) || !sameSorted(c.entries.Keys(), ends.Keys()) {
		return failError("Incomplete bibliography lifecycle")
	}
	numbers, err := c.mergedNumbers(anchors, true)
	if err != nil {
		return err
	}
	counters, err := c.mergedNumbers(anchors, false)
	if err != nil {
		return err
	}
	c.byKey = map[string]bibTarget{}
	c.numbers = map[int64]string{}
	var bibErr error
	c.entries.Each(func(id int64, entry CitationEvent) {
		if bibErr != nil {
			return
		}
		bibErr = c.checkBibEntry(id, entry, anchors, frames, frameEnds, ends, numbers, counters)
	})
	return bibErr
}

func (c *citationEvidence) checkBibEntry(id int64, entry CitationEvent, anchors, frames, frameEnds, ends *omap.Map[int64, CitationEvent], numbers, counters map[int64]string) error {
	anchor, err := fetchEvent(anchors, id)
	if err != nil {
		return err
	}
	frame, err := fetchEvent(frames, entry.Bibliography)
	if err != nil {
		return err
	}
	frameEnd, err := fetchEvent(frameEnds, entry.Bibliography)
	if err != nil {
		return err
	}
	end, err := fetchEvent(ends, id)
	if err != nil {
		return err
	}
	if !(frame.Seq < entry.Seq && end.Seq < frameEnd.Seq) {
		return failError("Bibliography item outside its environment lifetime")
	}
	if entry.Key != anchor.Key {
		return failError("Bibliography key/label mismatch")
	}
	number, present := numbers[id]
	number = normalizedLabel(number)
	if !present {
		c.diagnostics = append(c.diagnostics, CitationDiagnostic{Code: "unresolved_bibliography_number", Entry: id})
	} else if number != "" && !bibliographyLabel.MatchString(number) {
		return failError("Unsupported native bibliography number")
	}
	if !(entry.Seq < anchor.Seq && anchor.Seq < end.Seq) {
		return failError("Invalid bibliography lifecycle order")
	}
	if previous, repeated := c.byKey[entry.Key]; repeated {
		c.warnings = append(c.warnings, CitationWarning{
			Code: "bibliography_key_repeated", Key: entry.Key, Entry: id, Shadowed: previous.entry,
		})
	}
	c.byKey[entry.Key] = bibTarget{entry: id, number: number, counter: normalizedLabel(counters[id])}
	c.numbers[id] = number
	return nil
}

func (c *citationEvidence) mergedNumbers(anchors *omap.Map[int64, CitationEvent], printed bool) (map[int64]string, error) {
	ids := c.entries.Keys()
	sort.SliceStable(ids, func(i, j int) bool {
		a, _ := c.entries.Get(ids[i])
		b, _ := c.entries.Get(ids[j])
		return a.Seq < b.Seq
	})
	previous := map[int64]*string{}
	result := map[int64]string{}
	for _, id := range ids {
		entry, _ := c.entries.Get(id)
		anchor, err := fetchEvent(anchors, id)
		if err != nil {
			return nil, err
		}
		recorded := anchor.Number
		number := &recorded
		switch {
		case recorded == "":
			number = previous[entry.Bibliography]
			if printed && number != nil && *number == "" {
				return nil, failError("Merged bibliography item under an item that prints no label")
			}
		case printed && anchor.Printed.HasText && strings.TrimSpace(anchor.Printed.Text) == "":
			none := ""
			number = &none
		}
		if number != nil {
			previous[entry.Bibliography] = number
			result[id] = *number
		}
	}
	return result, nil
}

func (c *citationEvidence) hyperlinks() error {
	var err error
	if c.links, err = c.index("citation_link", "citation_link"); err != nil {
		return err
	}
	ends, err := c.index("citation_link_end", "citation_link")
	if err != nil {
		return err
	}
	if !sameSorted(c.links.Keys(), ends.Keys()) {
		return failError("Incomplete citation hyperlink lifecycle")
	}
	var linkErr error
	c.links.Each(func(id int64, link CitationEvent) {
		if linkErr != nil {
			return
		}
		linkErr = c.checkHyperlink(id, link, ends)
	})
	return linkErr
}

func (c *citationEvidence) checkHyperlink(id int64, link CitationEvent, ends *omap.Map[int64, CitationEvent]) error {
	call, err := fetchEvent(c.calls, link.Citation)
	if err != nil {
		return err
	}
	keys, _ := c.keys.Get(link.Citation)
	if !slices.Contains(keys, link.Key) {
		return failError("Hyperlink key outside citation cluster")
	}
	target, err := c.target(link.Key)
	if err != nil {
		return err
	}
	number := target.counter
	if numberedLabel.MatchString(number) {
		number = strings.TrimSuffix(number, ".")
	}
	if number != normalizedLabel(link.Number) {
		c.warnings = append(c.warnings, CitationWarning{
			Code: "citation_link_number_differs", CitationLink: id, Key: link.Key,
			Recorded: link.Number, Bibliography: number,
		})
	}
	end, err := fetchEvent(ends, id)
	if err != nil {
		return err
	}
	if !(call.Seq < link.Seq && link.Seq < end.Seq) {
		return failError("Invalid hyperlink lifecycle order")
	}
	callEnd, err := fetchEvent(c.callEnds, link.Citation)
	if err != nil {
		return err
	}
	if end.Seq >= callEnd.Seq {
		return failError("Hyperlink closes outside citation call")
	}
	return nil
}

func (c *citationEvidence) target(key string) (bibTarget, error) {
	target, ok := c.byKey[key]
	if !ok {
		return bibTarget{}, LookupError{Message: "key not found: \"" + key + "\""}
	}
	return target, nil
}

func (c *citationEvidence) undefinedKey(key string) bool {
	if _, ok := c.byKey[key]; ok {
		return false
	}
	linked := false
	if c.links != nil {
		c.links.Each(func(_ int64, link CitationEvent) { linked = linked || link.Key == key })
	}
	return !linked
}

func (c *citationEvidence) expectedSlots() ([]citationSlot, []citationSlot, error) {
	citations, bibliography := []citationSlot{}, []citationSlot{}
	for _, run := range c.in.Occurrences {
		owner, err := c.owner(run.Owner)
		if err != nil {
			return nil, nil, err
		}
		for slot := run.First; slot <= run.Last; slot++ {
			item, err := c.slotItem(owner, slot)
			if err != nil {
				return nil, nil, err
			}
			base := citationSlot{owner: run.Owner, slot: slot, page: run.Page}
			if item.HasCitation {
				entry := base
				entry.identity, entry.link, entry.hasLink, entry.linked = item.Citation, item.CitationLink, item.HasCitationLink, true
				citations = append(citations, entry)
			}
			if item.HasBibliographyEntry {
				entry := base
				entry.identity = item.BibliographyEntry
				bibliography = append(bibliography, entry)
			}
		}
	}
	return citations, bibliography, nil
}

// slotItem returns owner's item at slot, checking its bounds and citation link.
func (c *citationEvidence) slotItem(owner FlowOwner, slot int64) (FlowItem, error) {
	if slot < 1 || slot > int64(len(owner.Items)) {
		return FlowItem{}, LookupError{Message: fmt.Sprintf("index %d outside of array bounds", slot-1)}
	}
	item := owner.Items[slot-1]
	if item.HasCitationLink && !item.HasCitation {
		return FlowItem{}, failError("Citation hyperlink without cluster")
	}
	if item.HasCitationLink {
		link, err := fetchEvent(c.links, item.CitationLink)
		if err != nil {
			return FlowItem{}, err
		}
		if link.Citation != item.Citation {
			return FlowItem{}, failError("Retained hyperlink belongs to a different citation cluster")
		}
	}
	return item, nil
}

func (c *citationEvidence) owner(id int64) (FlowOwner, error) {
	owner, ok := c.owners[id]
	if !ok {
		return FlowOwner{}, LookupError{Message: "key not found: " + itoa(id)}
	}
	return owner, nil
}

func (c *citationEvidence) observedSlots(code, field string) ([]citationSlot, error) {
	rows, _ := c.groups.Get(code)
	result := []citationSlot{}
	for _, run := range rows {
		owner, err := c.owner(run.Owner)
		if err != nil {
			return nil, err
		}
		if run.First <= 0 || run.Last < run.First || run.Last > int64(len(owner.Items)) {
			return nil, failError("Invalid citation retained range")
		}
		if owner.Seq >= run.Seq {
			return nil, failError("Premature citation retained range")
		}
		for slot := run.First; slot <= run.Last; slot++ {
			entry := citationSlot{owner: run.Owner, slot: slot, page: run.Page, identity: eventFieldID(run, field)}
			if field == "citation" {
				entry.link, entry.hasLink, entry.linked = run.CitationLink, run.HasCitationLink, true
			}
			result = append(result, entry)
		}
	}
	return result, nil
}

func (c *citationEvidence) verify() (CitationReportResult, error) {
	if err := c.catalogs(); err != nil {
		return CitationReportResult{}, err
	}
	expectedCitations, expectedBibliography, err := c.expectedSlots()
	if err != nil {
		return CitationReportResult{}, err
	}
	citations, err := c.observedSlots("citation_retained", "citation")
	if err != nil {
		return CitationReportResult{}, err
	}
	bibliography, err := c.observedSlots("bibliography_retained", "entry")
	if err != nil {
		return CitationReportResult{}, err
	}
	if !slices.Equal(expectedCitations, citations) {
		return CitationReportResult{}, failError("Retained citation slot coverage differs")
	}
	if !slices.Equal(expectedBibliography, bibliography) {
		return CitationReportResult{}, failError("Retained bibliography slot coverage differs")
	}
	retainedCalls := uniqueIdentities(citations)
	retainedEntries := uniqueIdentities(bibliography)
	for _, id := range retainedCalls {
		keys, ok := c.keys.Get(id)
		if !ok {
			return CitationReportResult{}, LookupError{Message: "key not found: " + itoa(id)}
		}
		for _, key := range keys {
			if c.undefinedKey(key) {
				c.warnings = append(c.warnings, CitationWarning{Code: "citation_key_undefined", Citation: id, Key: key})
				continue
			}
			target, tErr := c.target(key)
			if tErr != nil {
				return CitationReportResult{}, tErr
			}
			if !slices.Contains(retainedEntries, target.entry) {
				return CitationReportResult{}, failError("Citation target is not retained")
			}
		}
	}
	return c.summary(citations, bibliography, retainedCalls, retainedEntries)
}

func uniqueIdentities(slots []citationSlot) []int64 {
	result := []int64{}
	for _, slot := range slots {
		if !slices.Contains(result, slot.identity) {
			result = append(result, slot.identity)
		}
	}
	return result
}

func (c *citationEvidence) summary(citations, bibliography []citationSlot, retainedCalls, retainedEntries []int64) (CitationReportResult, error) {
	calls := slices.Clone(retainedCalls)
	slices.Sort(calls)
	entries := slices.Clone(retainedEntries)
	slices.Sort(entries)
	callRecords := make([]CitationCallResult, len(calls))
	for index, id := range calls {
		call, err := c.citationCall(id)
		if err != nil {
			return CitationReportResult{}, err
		}
		callRecords[index] = call
	}
	entryRecords := make([]BibliographyEntryResult, len(entries))
	for index, id := range entries {
		entry, err := c.bibliographyEntry(id)
		if err != nil {
			return CitationReportResult{}, err
		}
		entryRecords[index] = entry
	}
	links := []CitationLinkResult{}
	seen := map[int64]bool{}
	for _, slot := range citations {
		if !slot.hasLink || seen[slot.link] {
			continue
		}
		seen[slot.link] = true
		link, err := c.citationLink(slot.link)
		if err != nil {
			return CitationReportResult{}, err
		}
		links = append(links, link)
	}
	discarded := subtract(c.calls.Keys(), retainedCalls)
	return CitationReportResult{
		Status:                    "observed_keys_labels_and_slot_coverage_verified",
		Qualified:                 false,
		Scope:                     "Citation keys, native labels and retained reading-slot coverage",
		ExecutedCalls:             int64(c.calls.Len()),
		RetainedCalls:             int64(len(retainedCalls)),
		UnretainedCalls:           int64(len(discarded)),
		HyperlinkExecutions:       int64(c.links.Len()),
		BibliographyEntries:       int64(c.entries.Len()),
		RetainedEntries:           int64(len(retainedEntries)),
		RetainedCitationSlots:     int64(len(citations)),
		RetainedBibliographySlots: int64(len(bibliography)),
		Calls:                     callRecords,
		Entries:                   entryRecords,
		Links:                     links,
		DiscardedCalls:            discarded,
	}, nil
}

func (c *citationEvidence) retainedRanges(code, field string, id int64) []RetainedRange {
	rows, _ := c.groups.Get(code)
	result := []RetainedRange{}
	for _, row := range rows {
		if eventFieldID(row, field) != id {
			continue
		}
		result = append(result, RetainedRange{
			Owner: row.Owner, First: row.First, Last: row.Last, Page: row.Page,
			CitationLink: row.CitationLink, HasCitationLink: row.HasCitationLink,
		})
	}
	return result
}

func (c *citationEvidence) citationCall(id int64) (CitationCallResult, error) {
	keys, _ := c.keys.Get(id)
	keyValues, targets := []string{}, []int64{}
	for _, key := range keys {
		if c.undefinedKey(key) {
			continue
		}
		target, err := c.target(key)
		if err != nil {
			return CitationCallResult{}, err
		}
		keyValues = append(keyValues, key)
		targets = append(targets, target.entry)
	}
	return CitationCallResult{
		ID: id, Keys: keyValues, Targets: targets,
		Ranges: c.retainedRanges("citation_retained", "citation", id),
	}, nil
}

func (c *citationEvidence) bibliographyEntry(id int64) (BibliographyEntryResult, error) {
	entry, err := fetchEvent(c.entries, id)
	if err != nil {
		return BibliographyEntryResult{}, err
	}
	return BibliographyEntryResult{
		ID: id, Key: entry.Key, Number: c.numbers[id],
		Ranges: c.retainedRanges("bibliography_retained", "entry", id),
	}, nil
}

func (c *citationEvidence) citationLink(id int64) (CitationLinkResult, error) {
	link, err := fetchEvent(c.links, id)
	if err != nil {
		return CitationLinkResult{}, err
	}
	target, err := c.target(link.Key)
	if err != nil {
		return CitationLinkResult{}, err
	}
	return CitationLinkResult{
		ID: id, Citation: link.Citation, Key: link.Key,
		Number: target.number, Entry: target.entry,
	}, nil
}

// PrintedCitationLabel is the reading of a recorded citation number or bibliography label as text.
func PrintedCitationLabel(number string) string {
	return printedLabel(number)
}
