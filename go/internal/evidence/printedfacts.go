package evidence

// PrintedFact is one typed printed_fact diagnostic from the collector stream.
type PrintedFact struct {
	Entity    string
	EntityInt int64
	HasInt    bool
	Role      string
	Printed   RawPrinted
}

// ObservedFactsTyped returns the observed printed facts of role from typed facts.
func ObservedFactsTyped(printedEnabled bool, facts []PrintedFact, role string) map[string]Printed {
	result := map[string]Printed{}
	if !printedEnabled {
		return result
	}
	for _, fact := range facts {
		if fact.Role != role {
			continue
		}
		if _, seen := result[fact.Entity]; seen {
			continue
		}
		if printed, observed := observedFactTyped(fact.Printed); observed {
			result[fact.Entity] = printed
		}
	}
	return result
}

func observedFactTyped(raw RawPrinted) (Printed, bool) {
	if raw.Unobserved == "unnumbered" {
		return Printed{}, true
	}
	return ParsePrinted(raw)
}
