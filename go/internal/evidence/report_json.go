package evidence

import "maps"

// choiceJSON preserves the parts of a collector choice record outside its typed fields.
type choiceJSON struct {
	preserveSeq bool
	seq         any
	hasSeq      bool
	other       map[string]any
	nilKept     bool
}

func decodeChoiceJSON(row map[string]any) choiceJSON {
	seq, hasSeq := row["seq"]
	var wire choiceJSON
	if _, native := seq.(int64); !native {
		wire = choiceJSON{preserveSeq: true, seq: seq, hasSeq: hasSeq}
	}
	if kept, ok := row["kept_fragments"].([]any); ok {
		wire.nilKept = kept == nil
	}
	for key, value := range row {
		switch key {
		case "seq", "kind", "source", "choice", "formula", "chosen_style", "discarded_fragments", "kept_fragments":
			continue
		case "type":
			if value == "choice_discard" {
				continue
			}
		}
		if wire.other == nil {
			wire.other = map[string]any{}
		}
		wire.other[key] = value
	}
	return wire
}

func (c MathChoiceDiscard) record() map[string]any {
	kept := intsToAny(c.KeptFragments)
	if c.wire.nilKept && len(kept) == 0 {
		kept = nil
	}
	row := map[string]any{
		"kind": "formula", "type": "choice_discard", "source": c.Source,
		"choice": c.Choice, "formula": c.Formula, "chosen_style": c.ChosenStyle,
		"discarded_fragments": intsToAny(c.DiscardedFragments), "kept_fragments": kept,
	}
	// Missing and non-native sequences decode to zero in Seq.
	if !c.wire.preserveSeq || c.Seq != 0 {
		row["seq"] = c.Seq
	} else if c.wire.hasSeq {
		row["seq"] = c.wire.seq
	}
	maps.Copy(row, c.wire.other)
	return row
}

// Map returns the math retention report in its published JSON shape.
func (res MathReportResult) Map() map[string]any {
	occs := make([]any, len(res.Occurrences))
	for index, occ := range res.Occurrences {
		occs[index] = occ.Map()
	}
	out := map[string]any{
		"status":               res.Status,
		"occurrences":          occs,
		"discarded_candidates": intsToAny(res.DiscardedCandidates),
		"trial_fragments":      intsToAny(res.TrialFragments),
		"diagnostics":          res.diagnosticRecords(),
	}
	if len(res.ChoiceDiscards) > 0 {
		choices := make([]any, len(res.ChoiceDiscards))
		for index, c := range res.ChoiceDiscards {
			choices[index] = c.record()
		}
		out["choice_discards"] = choices
	}
	return out
}

// Map returns the citation retention report in its published JSON shape.
func (res CitationReportResult) Map() map[string]any {
	if res.Unavailable {
		return map[string]any{"status": "unavailable"}
	}
	calls := make([]any, len(res.Calls))
	for index, c := range res.Calls {
		calls[index] = withSection(map[string]any{
			"id": c.ID, "keys": stringsToAny(c.Keys),
			"targets": intsToAny(c.Targets), "ranges": rangesToAny(c.Ranges),
		}, c.Section)
	}
	entries := make([]any, len(res.Entries))
	for index, e := range res.Entries {
		entries[index] = withSection(map[string]any{
			"id": e.ID, "key": e.Key, "number": e.Number, "ranges": rangesToAny(e.Ranges),
		}, e.Section)
	}
	links := make([]any, len(res.Links))
	for index, l := range res.Links {
		links[index] = map[string]any{
			"id": l.ID, "citation": l.Citation, "key": l.Key, "number": l.Number, "entry": l.Entry,
		}
	}
	diags := make([]any, len(res.Diagnostics))
	for index, d := range res.Diagnostics {
		diags[index] = map[string]any{"code": d.Code, "entry": d.Entry}
	}
	warnings := make([]any, len(res.Warnings))
	for index, w := range res.Warnings {
		warnings[index] = warningToMap(w)
	}
	return map[string]any{
		"status":                      res.Status,
		"qualified":                   res.Qualified,
		"scope":                       res.Scope,
		"executed_calls":              res.ExecutedCalls,
		"retained_calls":              res.RetainedCalls,
		"unretained_calls":            res.UnretainedCalls,
		"hyperlink_executions":        res.HyperlinkExecutions,
		"bibliography_entries":        res.BibliographyEntries,
		"retained_entries":            res.RetainedEntries,
		"retained_citation_slots":     res.RetainedCitationSlots,
		"retained_bibliography_slots": res.RetainedBibliographySlots,
		"calls":                       calls,
		"entries":                     entries,
		"links":                       links,
		"discarded_calls":             intsToAny(res.DiscardedCalls),
		"diagnostics":                 diags,
		"warnings":                    warnings,
	}
}

func withSection(row map[string]any, section int64) map[string]any {
	if section != 0 {
		row["section"] = section
	}
	return row
}

func warningToMap(w CitationWarning) map[string]any {
	switch w.Code {
	case "bibliography_key_repeated":
		return map[string]any{"code": w.Code, "key": w.Key, "entry": w.Entry, "shadowed": w.Shadowed}
	case "citation_link_number_differs":
		return map[string]any{"code": w.Code, "citation_link": w.CitationLink, "key": w.Key, "recorded": w.Recorded, "bibliography": w.Bibliography}
	case "citation_key_undefined", "citation_key_not_in_section", "citation_key_unclear":
		return map[string]any{"code": w.Code, "citation": w.Citation, "key": w.Key}
	}
	return map[string]any{"code": w.Code}
}

func rangesToAny(ranges []RetainedRange) []any {
	out := make([]any, len(ranges))
	for index, r := range ranges {
		m := map[string]any{"owner": r.Owner, "first": r.First, "last": r.Last, "page": r.Page}
		if r.HasCitationLink {
			m["citation_link"] = r.CitationLink
		}
		out[index] = m
	}
	return out
}

func intsToAny(values []int64) []any {
	out := make([]any, len(values))
	for index, v := range values {
		out[index] = v
	}
	return out
}

func stringsToAny(values []string) []any {
	out := make([]any, len(values))
	for index, v := range values {
		out[index] = v
	}
	return out
}

// Map returns the serialized fields of a completed math occurrence.
func (occ MathOccurrenceResult) Map() map[string]any {
	return map[string]any{
		"id": occ.ID, "formula": occ.Formula,
		"fragments": intsToAny(occ.Fragments), "pages": intsToAny(occ.Pages),
	}
}

func (res MathReportResult) diagnosticRecords() []any {
	diags := make([]any, len(res.Diagnostics))
	for index, d := range res.Diagnostics {
		entry := map[string]any{"code": d.Code}
		if len(d.Formulas) > 0 {
			entry["formulas"] = intsToAny(d.Formulas)
		}
		if d.HasFormula {
			entry["formula"] = d.Formula
		}
		if d.MissingNodes != nil {
			missing := map[string]any{}
			for k, v := range d.MissingNodes {
				missing[k] = v
			}
			entry["missing_nodes"] = missing
		}
		diags[index] = entry
	}
	return diags
}
