package mathdraft

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// Outcome is what a batch of author decisions did, by entry name.
type Outcome struct {
	Confirmed, Corrected, Rejected, Unchanged []string
	Refused                                   map[string]string // entry → why its decision was not applied
}

// Changed tells whether any decision changed an entry.
func (o *Outcome) Changed() bool {
	return len(o.Confirmed)+len(o.Corrected)+len(o.Rejected) > 0
}

// Decide applies the author's decisions and returns the new entries. Each is checked against the
// entries as given before any is applied, so one never spoils the next. A confirmed or corrected
// meaning must fit its formula in the document, or the export would drop it silently, and a part gets
// one meaning per batch.
func (f *Formulas) Decide(entries []meaningfile.Entry, decisions []meaningfile.Decision) ([]meaningfile.Entry, Outcome) {
	outcome := Outcome{Refused: map[string]string{}}
	reached := make([]bool, len(decisions))
	named := map[string]bool{}
	for index, decision := range decisions {
		var err error
		if reached[index], err = decision.Check(entries); err == nil && named[decision.ID] {
			err = errors.New("the same meaning is decided twice")
		}
		named[decision.ID] = true
		if err != nil {
			outcome.Refused[decision.ID] = err.Error()
		}
	}
	meant := map[string]string{} // part → the entry given as its meaning
	for index, decision := range decisions {
		if outcome.Refused[decision.ID] != "" {
			continue
		}
		if reached[index] {
			outcome.Unchanged = append(outcome.Unchanged, decision.ID)
			continue
		}
		decision.Shown = ""
		decided, changed, err := f.decideOne(entries, decision, meant)
		if err != nil {
			outcome.Refused[decision.ID] = err.Error()
			continue
		}
		entries = decided
		outcome.record(decision, changed)
	}
	return entries, outcome
}

// record lists an applied decision by what it did.
func (o *Outcome) record(decision meaningfile.Decision, changed bool) {
	list := &o.Rejected
	switch {
	case !changed:
		list = &o.Unchanged
	case decision.Verdict == meaningfile.VerdictConfirm:
		list = &o.Confirmed
	case decision.Verdict == meaningfile.VerdictCorrect:
		list = &o.Corrected
	}
	*list = append(*list, decision.ID)
}

// decideOne checks one decision against the document and applies it; meant names the parts this batch
// already gave a meaning.
func (f *Formulas) decideOne(entries []meaningfile.Entry, decision meaningfile.Decision,
	meant map[string]string,
) ([]meaningfile.Entry, bool, error) {
	index, err := meaningfile.Find(entries, decision.ID)
	if err != nil {
		return nil, false, err
	}
	entry := entries[index]
	switch decision.Verdict {
	case meaningfile.VerdictConfirm:
		err = f.fits(entry, entry.Concept, strings.Fields(entry.Args))
	case meaningfile.VerdictCorrect:
		decision.Args, err = f.correction(entry, decision)
	}
	if err != nil {
		return nil, false, err
	}
	part := entry.Formula + "/" + entry.Node
	if other := meant[part]; other != "" && (decision.Verdict != meaningfile.VerdictReject || entry.Settled()) {
		return nil, false, fmt.Errorf("%s was already taken as the meaning of this part. Choose one", other)
	}
	if decision.Verdict != meaningfile.VerdictReject {
		meant[part] = decision.ID
	}
	return meaningfile.Decide(entries, decision)
}

// correction is the argument list of a corrected concept, checked against the formula.
func (f *Formulas) correction(entry meaningfile.Entry, decision meaningfile.Decision) (string, error) {
	spec, ok := mathintent.Lookup(mathintent.Concept(decision.Concept))
	if !ok {
		return "", fmt.Errorf("%q is not a concept of the vocabulary", decision.Concept)
	}
	args := strings.Fields(decision.Args)
	if decision.Args == "" {
		_, node := f.node(entry)
		if node == nil {
			return "", errNoFormula
		}
		if args, ok = correctionArgs(node, spec, entry); !ok {
			return "", fmt.Errorf("the concept %s does not fit this part of the formula as it is written. "+
				"Name its arguments with relatex math correct --args, or choose another concept", decision.Concept)
		}
	}
	return strings.Join(args, " "), f.fits(entry, decision.Concept, args)
}

// errNoFormula refuses a decision on a formula the document no longer has.
var errNoFormula = errors.New("the last conversion has no such formula. Convert again and run relatex math review")

// fits refuses a concept the export could not put on the entry's part.
func (f *Formulas) fits(entry meaningfile.Entry, concept string, args []string) error {
	formula := f.formula(entry)
	if formula == nil {
		return errNoFormula
	}
	if !appliable(formula.root, entry.Formula, entry.Node, concept, args) {
		return fmt.Errorf("the concept %s with %d arguments does not fit this part of the formula", concept, len(args))
	}
	return nil
}
