package reading

import "github.com/sarielhp/relatex/internal/mathml"

// multlineLine is a formula TeX set in a multline display (print tree: the display's context) and the last display
// row its lines print.
type multlineLine struct {
	display int64
	row     int64
}

// multlineJoins are the multline displays read from several formulas: each first occurrence with
// the occurrences that continue it, in reading order.
type multlineJoins struct {
	lines  map[string]multlineLine
	leads  []any
	follow map[any][]any
	// retired counts the block numbers the continuing formulas would have opened: each keeps its
	// number unused, so every later block keeps the id one block per formula gives it (the
	// acceptance checks read their source blocks by these ids).
	retired int
}

// multlineLines are the formulas the print tree sets as lines of a multline display, by formula id, read once.
// Without the tree none is known: each formula of a multline the collector finished in parts reads as a display of
// its own (declared, formula_membership_untreed).
func (e *Evidence) multlineLines() map[string]multlineLine {
	if e.multline.lines != nil {
		return e.multline.lines
	}
	e.multline.lines = map[string]multlineLine{}
	for _, formula := range e.formulas.Keys() {
		place, ok := e.formulaTree.Place(asInt(formula))
		if ok && (place.Environment == "multline" || place.Environment == "multline*") && len(place.Lines) > 0 {
			e.multline.lines[toS(formula)] = multlineLine{display: place.DisplayContext, row: place.LastRow()}
		}
	}
	return e.multline.lines
}

// multlineContinuation: a multline is one display TeX set (decision 196: what TeX printed decides).
// When the collector finished its lines as several formulas (a line ended a column, papers6/1110),
// a formula holding later lines of the same multline than the open display's formulas continues
// that display: it is read into the same block, one math span per formula, and the block's first
// occurrence holds the joined table (mathml.JoinMultline). Any other display opens a block of its own.
func (e *Evidence) multlineContinuation(item *FlowItem, owner *FlowCandidate, page, occurrence any) (*Block, error) {
	lines := e.multlineLines()
	current, known := lines[toS(item.Formula)]
	last := e.lastBlocks[e.readingPartition(owner)]
	if !known || last == nil || last.Type != "display_math" ||
		!equalValues(last.Entity, e.floatOf(owner.Entity)) {
		return nil, nil
	}
	spans := mathSpans(last)
	if len(spans) == 0 {
		return nil, nil
	}
	payloads := []string{}
	previous := int64(0)
	for _, span := range spans {
		line, ok := lines[toS(span.Formula)]
		if !ok || line.display != current.display {
			return nil, nil
		}
		previous = line.row
		payload, err := e.formulaMathMLFor(span.Formula)
		if err != nil {
			return nil, err
		}
		payloads = append(payloads, payload)
	}
	if previous >= current.row {
		return nil, nil
	}
	payload, err := e.formulaMathMLFor(item.Formula)
	if err != nil {
		return nil, err
	}
	if _, ok := mathml.JoinMultline(append(payloads, payload)); !ok {
		return nil, nil
	}
	e.multline.add(spans[0].Occurrence, occurrence)
	e.multline.retired++
	last.Pages = union(last.Pages, page)
	return last, nil
}

// mathSpans are a block's math spans.
func mathSpans(block *Block) []*Span {
	spans := []*Span{}
	for _, span := range block.Content {
		if span.Type == "math" {
			spans = append(spans, span)
		}
	}
	return spans
}

func (j *multlineJoins) add(lead, occurrence any) {
	if j.follow == nil {
		j.follow = map[any][]any{}
	}
	if _, seen := j.follow[lead]; !seen {
		j.leads = append(j.leads, lead)
	}
	j.follow[lead] = append(j.follow[lead], occurrence)
}

// report is the reading's math_continuations: each display's first occurrence and the ones that continue it.
func (j *multlineJoins) report() []MathContinuation {
	result := make([]MathContinuation, 0, len(j.leads))
	for _, lead := range j.leads {
		result = append(result, MathContinuation{Occurrence: lead, Rows: j.follow[lead]})
	}
	return result
}
