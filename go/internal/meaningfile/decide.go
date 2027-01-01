package meaningfile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// Author verdicts on an entry (decision 207, item 7).
const (
	VerdictConfirm = "confirm"
	VerdictCorrect = "correct"
	VerdictReject  = "reject"
)

// idDigits is the length of an entry's short name, long enough to stay unique in one paper.
const idDigits = 10

// Decision is the author's verdict on the entry ID names. Concept and Args are the right meaning
// of a correction. Shown is what the author saw (Entry.Shown); empty means the current entries.
type Decision struct {
	ID, Verdict, Concept, Args, Shown string
}

// ID is the entry's short name for commands and the review page. It rests on the concept the model
// drafted, so a correction keeps it.
func (e Entry) ID() string {
	concept := e.Concept
	if e.DraftedConcept != "" {
		concept = e.DraftedConcept
	}
	sum := sha256.Sum256([]byte(e.Formula + "/" + e.Node + "/" + concept))
	return "m" + hex.EncodeToString(sum[:])[:idDigits]
}

// Fingerprint identifies the entry's whole content.
func (e Entry) Fingerprint() string {
	return digest(e)
}

// digest is the SHA-256 of a value's JSON.
func digest(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Find is the index of the one entry id names.
func Find(entries []Entry, id string) (int, error) {
	found := -1
	for index, entry := range entries {
		if entry.ID() != id {
			continue
		}
		if found >= 0 {
			return -1, fmt.Errorf("more than one entry is named %s", id)
		}
		found = index
	}
	if found < 0 {
		return -1, fmt.Errorf("no math meaning is named %s. Run relatex math review again", id)
	}
	return found, nil
}

// Decide applies one author decision and returns the new entries and whether they changed; the given
// slice stays as it is. Unlike the drafter's Write it may change an earlier decision. A part of a
// formula has one meaning: when an entry is confirmed or corrected, an earlier meaning of the author's
// for the part is a draft again. Only an explicit rejection is stored as one: the other drafts stay
// drafts, unused while the part has a meaning, and are offered again when the author rejects it. A correction to the concept of another entry for the part decides that one.
func Decide(entries []Entry, decision Decision) ([]Entry, bool, error) {
	index, err := Find(entries, decision.ID)
	if err != nil {
		return nil, false, err
	}
	if reached, checkErr := decision.Check(entries); checkErr != nil || reached {
		return entries, false, checkErr
	}
	if decision.Verdict == VerdictCorrect && decision.Concept != entries[index].Concept {
		if other := entries[index].sibling(entries, decision.Concept); other >= 0 {
			index = other
			if decision.Args == entries[other].Args {
				decision.Verdict = VerdictConfirm
			}
		}
	}
	old := entries[index]
	decided, err := decidedEntry(old, decision)
	if err != nil {
		return nil, false, err
	}
	result := slices.Clone(entries)
	result[index] = decided
	for position := range result {
		if position != index && decided.Status != StatusRejected && result[position].Settled() && result[position].SamePart(old) {
			result[position].Status = StatusDrafted
		}
	}
	return result, !slices.Equal(result, entries), nil
}

// SamePart tells whether two entries are for the same part of the same formula.
func (e Entry) SamePart(other Entry) bool {
	return e.Formula == other.Formula && e.Node == other.Node
}

// sibling is the index of the entry with concept for the same part as e, or -1.
func (e Entry) sibling(entries []Entry, concept string) int {
	return slices.IndexFunc(entries, func(other Entry) bool { return other.SamePart(e) && other.Concept == concept })
}

// Shown is what a page that shows e among entries records for the import: the entry, and every entry of
// its part, because a decision on one is made in view of the others.
func (e Entry) Shown(entries []Entry) string {
	part := []string{}
	for _, other := range entries {
		if other.SamePart(e) {
			part = append(part, other.Fingerprint())
		}
	}
	slices.Sort(part)
	return e.Fingerprint() + "-" + digest(part)
}

// Check compares the part of a formula the author saw with the entries as they are now. A verdict they
// already hold is reached, so a review file can be imported twice; any other decision on a part that
// changed since is refused. A decision without Shown names the current entry.
func (d Decision) Check(entries []Entry) (reached bool, err error) {
	index, err := Find(entries, d.ID)
	if err != nil {
		return false, err
	}
	entry := entries[index]
	if d.Shown == "" || d.Shown == entry.Shown(entries) {
		return false, nil
	}
	shown, _, _ := strings.Cut(d.Shown, "-")
	if d.Verdict == VerdictCorrect {
		if other := entry.sibling(entries, d.Concept); other >= 0 && entries[other].Settled() {
			return true, nil
		}
	} else if entry.differsInStatusFrom(shown) && d.Verdict == VerdictReject == (entry.Status == StatusRejected) && entry.Decided() {
		return true, nil
	}
	return false, errors.New("the meaning changed after the review page was written; review it again")
}

// Settled tells whether the author gave the part this meaning.
func (e Entry) Settled() bool { return e.Status == StatusConfirmed || e.Status == StatusCorrected }

// differsInStatusFrom tells whether the entry with the fingerprint shown was this one with another status.
func (e Entry) differsInStatusFrom(shown string) bool {
	for _, status := range []string{StatusDrafted, StatusConfirmed, StatusCorrected, StatusRejected} {
		e.Status = status
		if e.Fingerprint() == shown {
			return true
		}
	}
	return false
}

// decidedEntry is entry with the author's verdict recorded.
func decidedEntry(entry Entry, decision Decision) (Entry, error) {
	switch decision.Verdict {
	case VerdictReject:
		entry.Status = StatusRejected
	case VerdictConfirm:
		entry.Status = StatusConfirmed
		if entry.DraftedConcept != "" {
			entry.Status = StatusCorrected
		}
	case VerdictCorrect:
		return correctedEntry(entry, decision)
	default:
		return entry, fmt.Errorf("verdict %q must be %s, %s or %s", decision.Verdict, VerdictConfirm, VerdictCorrect, VerdictReject)
	}
	return entry, nil
}

// correctedEntry gives entry the author's concept and arguments and keeps the model's concept as
// history. Going back to the model's concept confirms it.
func correctedEntry(entry Entry, decision Decision) (Entry, error) {
	if decision.Concept == "" {
		return entry, errors.New("a correction needs the right concept")
	}
	drafted := entry.DraftedConcept
	if drafted == "" {
		drafted = entry.Concept
		if decision.Concept == entry.Concept && decision.Args == entry.Args {
			return entry, fmt.Errorf("%s is already the proposed concept: confirm it instead", entry.Concept)
		}
	}
	entry.Status, entry.Concept, entry.Args, entry.DraftedConcept = StatusCorrected, decision.Concept, decision.Args, drafted
	if decision.Concept == drafted {
		entry.Status, entry.DraftedConcept = StatusConfirmed, ""
	}
	return entry, nil
}

// decisionKeys are the settings of a [meaning.ID] table in a review file.
var decisionKeys = []string{"verdict", "concept", "shown"}

// ReadDecisions reads the math decisions of a review file saved from the review page, in file order;
// figdesc.ReadReview reads its figures and checks that it is a review file.
func ReadDecisions(path string) ([]Decision, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	tables, err := figdesc.ReadTables(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var decisions []Decision
	for _, table := range tables {
		if len(table.Path) != 2 || table.Path[0] != figdesc.MeaningTable {
			continue
		}
		for _, key := range table.Keys {
			if !slices.Contains(decisionKeys, key) {
				return nil, fmt.Errorf("%s: %w", path, figdesc.LineError(table.Line, fmt.Sprintf("unknown key %q in a math decision", key)))
			}
		}
		decisions = append(decisions, Decision{ID: table.Path[1], Verdict: table.Values["verdict"],
			Concept: table.Values["concept"], Shown: table.Values["shown"]})
	}
	return decisions, nil
}
