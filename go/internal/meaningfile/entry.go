// Package meaningfile reads and writes a paper's model-drafted math meanings sidecar
// (relatex/math-meanings.toml, decision 207). It is a leaf package: it imports only the standard
// library, figdesc for the TOML subset and authordir for atomic writes.
package meaningfile

// Entry is one drafted concept for a part of a formula and the author's decision on it.
// Formula is the sha256 hex of the formula's MathML, Node the child-index path from the root
// ("" is the root), Concept the concept name and Args the argument paths relative to Node as
// one space-separated string ("" means none). A corrected entry keeps the author's concept in
// Concept and the model's original in DraftedConcept; Key uses Concept, so a correction is a
// new key.
type Entry struct {
	Formula        string
	Node           string
	Concept        string
	Args           string
	Confidence     string
	Status         string
	Evidence       string
	Model          string
	Prompt         string
	Drafted        string
	TeX            string
	DraftedConcept string
	Rank           string // the model's order of its suggestions for the part, "1" first; "" in older files
}

// Entry statuses.
const (
	StatusDrafted   = "drafted"
	StatusConfirmed = "confirmed"
	StatusCorrected = "corrected"
	StatusRejected  = "rejected"
)

// Decided reports whether the author has decided this entry.
func (e Entry) Decided() bool {
	return e.Status == StatusConfirmed || e.Status == StatusCorrected || e.Status == StatusRejected
}

// AuthorsDraft tells whether the entry is a meaning the author wrote and then replaced by another: a
// draft again, but not the model's.
func (e Entry) AuthorsDraft() bool { return e.Status == StatusDrafted && e.DraftedConcept != "" }

// Key is the entry's table key: formula, node path and concept.
func (e Entry) Key() string {
	return e.Formula + "/" + e.Node + "/" + e.Concept
}

// Ruled are the concepts the author ruled out by rejecting this entry: its own, and the one the model
// drafted when a correction was rejected too.
func (e Entry) Ruled() []string {
	if e.Status != StatusRejected {
		return nil
	}
	if e.DraftedConcept != "" {
		return []string{e.Concept, e.DraftedConcept}
	}
	return []string{e.Concept}
}
