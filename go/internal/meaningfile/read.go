package meaningfile

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// requiredKeys are the keys every [meaning.KEY] table must set.
var requiredKeys = []string{"formula", "node", "concept", "args", "confidence", "status", "evidence"}

// optionalKeys are the keys a [meaning.KEY] table may leave out.
var optionalKeys = map[string]bool{"model": true, "prompt": true, "drafted": true, "tex": true, "drafted_concept": true, "rank": true}

// File is the meanings sidecar as it was read. An edit is made to this text, so it never undoes a
// change someone else made to the file in the meantime.
type File struct {
	Path    string
	Entries []Entry // nil when there is no file
	text    string
}

// Open reads the meanings sidecar at path for editing; a missing file has no entries.
func Open(path string) (File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return File{Path: path}, nil
	}
	if err != nil {
		return File{}, fmt.Errorf("%s: %w", path, err)
	}
	entries, err := parseEntries(path, string(data))
	return File{Path: path, Entries: entries, text: string(data)}, err
}

// Read reads the entries of the meanings sidecar at path; a missing file is (nil, nil).
func Read(path string) ([]Entry, error) {
	file, err := Open(path)
	return file.Entries, err
}

// parseEntries reads the entries of the sidecar text at path.
func parseEntries(path, text string) ([]Entry, error) {
	tables, err := figdesc.ReadTables(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	entries := make([]Entry, 0, len(tables))
	seen := map[string]int{}
	for _, table := range tables {
		entry, err := readTable(table, seen)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// readTable converts one parsed table to an Entry and validates it.
func readTable(table figdesc.Table, seen map[string]int) (Entry, error) {
	if len(table.Path) != 2 || table.Path[0] != "meaning" {
		return Entry{}, figdesc.LineError(table.Line, "unknown table; entries are [meaning.KEY]")
	}
	if err := checkTableKeys(table); err != nil {
		return Entry{}, err
	}
	entry := entryFromTable(table)
	if err := checkEntry(entry, table.Line); err != nil {
		return Entry{}, err
	}
	if line, ok := seen[entry.Key()]; ok {
		return Entry{}, figdesc.LineError(table.Line, fmt.Sprintf("duplicate entry %q (first defined at line %d)", entry.Key(), line))
	}
	seen[entry.Key()] = table.Line
	return entry, nil
}

// checkTableKeys refuses missing required keys and unknown keys.
func checkTableKeys(table figdesc.Table) error {
	for _, key := range requiredKeys {
		if _, ok := table.Values[key]; !ok {
			return figdesc.LineError(table.Line, fmt.Sprintf("missing key %q", key))
		}
	}
	for _, key := range table.Keys {
		if !optionalKeys[key] && !slices.Contains(requiredKeys, key) {
			return figdesc.LineError(table.Line, fmt.Sprintf("unknown key %q", key))
		}
	}
	return nil
}

// entryFromTable copies the table's string values into an Entry.
func entryFromTable(table figdesc.Table) Entry {
	return Entry{
		Formula:        table.Values["formula"],
		Node:           table.Values["node"],
		Concept:        table.Values["concept"],
		Args:           table.Values["args"],
		Confidence:     table.Values["confidence"],
		Status:         table.Values["status"],
		Evidence:       table.Values["evidence"],
		Model:          table.Values["model"],
		Prompt:         table.Values["prompt"],
		Drafted:        table.Values["drafted"],
		TeX:            table.Values["tex"],
		DraftedConcept: table.Values["drafted_concept"],
		Rank:           table.Values["rank"],
	}
}

// checkEntry validates an entry and names line when line is positive.
func checkEntry(entry Entry, line int) error {
	if err := validateEntry(entry); err != nil {
		if line > 0 {
			return figdesc.LineError(line, err.Error())
		}
		return err
	}
	return nil
}

// validateEntry checks the formula hash, status and confidence.
func validateEntry(entry Entry) error {
	if !isHash(entry.Formula) {
		return errors.New("formula must be 64 lowercase hex characters")
	}
	if !slices.Contains([]string{StatusDrafted, StatusConfirmed, StatusCorrected, StatusRejected}, entry.Status) {
		return fmt.Errorf("status %q must be drafted, confirmed, corrected or rejected", entry.Status)
	}
	if !slices.Contains([]string{"high", "medium", "low"}, entry.Confidence) {
		return fmt.Errorf("confidence %q must be high, medium or low", entry.Confidence)
	}
	if !slices.Contains([]string{"", "1", "2", "3"}, entry.Rank) {
		return fmt.Errorf("rank %q must be 1, 2 or 3", entry.Rank)
	}
	return nil
}

// isHash reports whether text is 64 lowercase hexadecimal characters.
func isHash(text string) bool {
	if len(text) != 64 {
		return false
	}
	for index := range len(text) {
		char := text[index]
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}
