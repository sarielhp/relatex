package meaningfile

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
)

// Write merges entries into the sidecar at path and writes it atomically. An author-decided
// entry is never overwritten, a rejected meaning is never
// drafted again, a drafted entry is replaced by a newer draft, and entries not
// named by the incoming list are kept. A malformed existing file is an error and is left
// untouched.
func Write(path string, entries []Entry) error {
	file, err := Open(path)
	if err != nil {
		return err
	}
	if err := validateIncoming(entries); err != nil {
		return err
	}
	if len(entries) == 0 && file.Entries == nil {
		return nil
	}
	return file.Save(mergeEntries(file.Entries, entries))
}

// Save makes entries the sidecar's entries, atomically: the author's decisions applied with Decide to
// file.Entries. It refuses when the file changed since it was read.
func (f File) Save(entries []Entry) error {
	edited, err := f.Prepare(entries)
	if err != nil {
		return err
	}
	return authordir.WriteFiles([]authordir.File{edited})
}

// Prepare is the sidecar with entries as its entries, ready to write. Only the lines of the entries that
// differ change: the author's comments, order and line ends stay.
func (f File) Prepare(entries []Entry) (authordir.File, error) {
	if err := validateIncoming(entries); err != nil {
		return authordir.File{}, err
	}
	data, err := editEntries(f.text, f.Entries, entries)
	if err != nil {
		return authordir.File{}, fmt.Errorf("%s: %w", f.Path, err)
	}
	return authordir.File{Path: f.Path, Pattern: ".relatex-math-meanings-*.toml", Data: data, Base: &f.text}, nil
}

// validateIncoming checks every incoming entry and refuses duplicate keys.
func validateIncoming(entries []Entry) error {
	seen := map[string]bool{}
	for _, entry := range entries {
		if err := validateEntry(entry); err != nil {
			return fmt.Errorf("meaning entry: %w", err)
		}
		key := entry.Key()
		if seen[key] {
			return fmt.Errorf("duplicate meaning entry %q", key)
		}
		seen[key] = true
	}
	return nil
}

// mergeEntries applies incoming entries over existing ones by the merge rule, then sorts.
func mergeEntries(existing, incoming []Entry) []Entry {
	byKey := make(map[string]Entry, len(existing)+len(incoming))
	for _, entry := range existing {
		byKey[entry.Key()] = entry
	}
	for _, entry := range incoming {
		if incomingDecided(existing, entry) {
			continue
		}
		key := entry.Key()
		if old, ok := byKey[key]; ok && (old.Decided() || old.AuthorsDraft()) {
			continue
		}
		byKey[key] = entry
	}
	merged := make([]Entry, 0, len(byKey))
	for _, entry := range byKey {
		merged = append(merged, entry)
	}
	slices.SortFunc(merged, func(a, b Entry) int {
		if entryLess(a, b) {
			return -1
		}
		if entryLess(b, a) {
			return 1
		}
		return 0
	})
	return merged
}

// incomingDecided reports whether incoming is a draft the author has already decided against: the part
// has a meaning of the author's, or the author rejected this one.
func incomingDecided(existing []Entry, incoming Entry) bool {
	if incoming.Status != StatusDrafted {
		return false
	}
	return slices.ContainsFunc(existing, func(old Entry) bool {
		return old.SamePart(incoming) && (old.Settled() || slices.Contains(old.Ruled(), incoming.Concept))
	})
}

// entryLess orders entries by formula, then node path by numeric segments, then the
// model's order, then concept.
func entryLess(a, b Entry) bool {
	if a.Formula != b.Formula {
		return a.Formula < b.Formula
	}
	if a.Node != b.Node {
		return nodeLess(a.Node, b.Node)
	}
	if a.Rank != b.Rank {
		return a.Rank < b.Rank
	}
	return a.Concept < b.Concept
}

// nodeLess compares two child-index paths segment by segment as numbers.
func nodeLess(a, b string) bool {
	left := splitNode(a)
	right := splitNode(b)
	for index := 0; index < len(left) && index < len(right); index++ {
		if left[index] == right[index] {
			continue
		}
		ln, lerr := strconv.Atoi(left[index])
		rn, rerr := strconv.Atoi(right[index])
		if lerr == nil && rerr == nil {
			return ln < rn
		}
		return left[index] < right[index]
	}
	return len(left) < len(right)
}

// splitNode splits a node path into segments; the root path is empty.
func splitNode(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, ".")
}
