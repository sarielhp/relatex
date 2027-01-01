package meaningfile

import (
	"slices"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// fileHeader is the comment at the top of the meanings sidecar.
const fileHeader = "# relatex math meanings (decision 207). Decide with relatex math review, or edit status to confirmed, corrected or rejected; relatex never overwrites those."

// setting is one key of an entry's table; an optional one is left out when empty.
type setting struct {
	key, value string
	optional   bool
}

// settings are an entry's table, in the order a new one is written.
func (e Entry) settings() []setting {
	return []setting{
		{"formula", e.Formula, false}, {"node", e.Node, false}, {"concept", e.Concept, false}, {"args", e.Args, false},
		{"confidence", e.Confidence, false}, {"status", e.Status, false}, {"evidence", e.Evidence, false},
		{"model", e.Model, true}, {"prompt", e.Prompt, true}, {"drafted", e.Drafted, true}, {"tex", e.TeX, true},
		{"drafted_concept", e.DraftedConcept, true}, {"rank", e.Rank, true},
	}
}

// lines is the entry as a new table.
func (e Entry) lines() []string {
	lines := []string{figdesc.TOMLHeader(figdesc.MeaningTable, e.Key())}
	for _, item := range e.settings() {
		if item.value != "" || !item.optional {
			lines = append(lines, item.key+" = "+figdesc.TOMLString(item.value))
		}
	}
	return lines
}

// editEntries turns the text holding the old entries, one per table in order, into one holding the
// wanted entries.
func editEntries(text string, old, wanted []Entry) ([]byte, error) {
	file, err := figdesc.OpenTables(text, fileHeader)
	if err != nil {
		return nil, err
	}
	pairs := pairEntries(old, wanted)
	kept := []Entry{}
	for index, position := range pairs {
		if position < 0 {
			err = file.Remove(len(kept))
		} else {
			err = editEntry(file, len(kept), old[index], wanted[position])
			kept = append(kept, wanted[position])
		}
		if err != nil {
			return nil, err
		}
	}
	for position, entry := range wanted {
		if slices.Contains(pairs, position) {
			continue
		}
		place := slices.IndexFunc(kept, func(other Entry) bool { return entryLess(entry, other) })
		if place < 0 {
			place = len(kept)
		}
		if err := file.Insert(place, entry.lines()); err != nil {
			return nil, err
		}
		kept = slices.Insert(kept, place, entry)
	}
	if text == "" && len(kept) == 0 {
		return []byte(fileHeader + "\n"), nil
	}
	return file.Bytes(), nil
}

// pairEntries finds the wanted entry each old one became, -1 when it is gone: by its key, or by its
// name when a correction changed the key.
func pairEntries(old, wanted []Entry) []int {
	pairs := make([]int, len(old))
	for index := range pairs {
		pairs[index] = -1
	}
	for _, name := range []func(Entry) string{Entry.Key, Entry.ID} {
		for index, entry := range old {
			if pairs[index] >= 0 {
				continue
			}
			pairs[index] = slices.IndexFunc(wanted, func(other Entry) bool { return name(other) == name(entry) })
			if pairs[index] >= 0 && slices.Contains(pairs[:index], pairs[index]) || slices.Contains(pairs[index+1:], pairs[index]) {
				pairs[index] = -1
			}
		}
	}
	return pairs
}

// editEntry writes the settings in which table index differs.
func editEntry(file *figdesc.TableFile, index int, old, wanted Entry) error {
	before := old.settings()
	for position, item := range wanted.settings() {
		var err error
		switch {
		case item.value == before[position].value:
		case item.value == "" && item.optional:
			err = file.Unset(index, item.key)
		default:
			err = file.Set(index, item.key, item.value)
		}
		if err != nil {
			return err
		}
	}
	if old.Key() != wanted.Key() {
		return file.Rename(index, figdesc.MeaningTable, wanted.Key())
	}
	return nil
}
