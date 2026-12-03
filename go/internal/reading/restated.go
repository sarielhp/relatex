package reading

import "regexp"

// restatedNumber: the number of a restated statement, built from another label's (\newenvironment{assp}[1]
// with \begin{assp}{\ref*{ass:1}{$^*$}}, "Assumption 1*"), is recorded as the unexpanded text
// "\ref *{ass:1}{$^*$} ": the number of the label it names, then the rest.
var restatedNumber = regexp.MustCompile(`\A\\ref\s*\*\s*\{([^{}]+)\}(.*)\z`)

// expandRestatedNumber replaces the \ref* a label's number starts with by the number of the label it
// names (the last definition of that name); the label is returned as it was when it names none, a
// label with no number, or another restated one (no chain is followed).
func expandRestatedNumber(label *LabelRecord, numbers map[any]string) *LabelRecord {
	match := restatedNumber.FindStringSubmatch(label.Number)
	if match == nil {
		return label
	}
	base, known := numbers[match[1]]
	if !known || base == "" || restatedNumber.MatchString(base) {
		return label
	}
	cp := *label
	cp.Number = base + match[2]
	return &cp
}

// noteRestated records the printed number of a restated label (the exported label keeps the number
// as the auxiliary file recorded it).
func (e *Evidence) noteRestated(label *LabelRecord, numbers map[any]string) {
	expanded := expandRestatedNumber(label, numbers)
	if expanded.Number == label.Number {
		return
	}
	if e.restated == nil {
		e.restated = map[any]string{}
	}
	e.restated[label.Name] = expanded.Number
}

// printedLabelNumber is the number a use of the target label prints: the restated one when the
// label's number is built from another's, else the recorded one.
func (e *Evidence) printedLabelNumber(target *Target) string {
	if printed, ok := e.restated[target.Label]; ok {
		return printed
	}
	return target.Number
}

// labelPrints is the text a use of the target label prints: what the collector saw the number print
// (collector step 3), else the legacy reading of the restated or recorded number; nil when that
// reading cannot vouch for a text.
func (e *Evidence) labelPrints(target *Target) *string {
	if text, ok := target.Printed.Number(); ok {
		return &text
	}
	return referenceNumber(e.printedLabelNumber(target))
}

// labelNumbers: the recorded number of each label name, the last definition's.
func (e *Evidence) labelNumbers() map[any]string {
	numbers := map[any]string{}
	seqs := map[any]*LabelRecord{}
	for _, record := range e.input.Labels {
		name := record.Name
		if kept, seen := seqs[name]; !seen || less(kept.Seq, record.Seq) {
			seqs[name] = record
			numbers[name] = record.Number
		}
	}
	return numbers
}
